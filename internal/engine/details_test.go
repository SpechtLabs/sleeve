package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.senan.xyz/taglib"

	"github.com/spechtlabs/sleeve/internal/acousticbrainz"
	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/listenbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

// archive plays ListenBrainz and AcousticBrainz. It knows the songs 1 to 3 of
// the invented album.
type archive struct {
	genres, sounds atomic.Int64 // requests
	down           atomic.Bool
}

func (a *archive) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.down.Load() {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	out := map[string]any{}
	if strings.Contains(r.URL.Path, "metadata") {
		a.genres.Add(1)
		for n := range 3 {
			out[recordingID(n+1)] = map[string]any{"tag": map[string]any{
				"recording":     []map[string]any{{"tag": "synthwave", "genre_mbid": "g", "count": 1}},
				"release_group": []map[string]any{{"tag": "pop", "genre_mbid": "g", "count": 4}, {"tag": "dream pop", "genre_mbid": "g", "count": 4}},
			}}
		}
	} else if a.sounds.Add(1); strings.HasPrefix(r.URL.Path, "/low-level") {
		for n, bpm := range []float64{96.4, 179.5, 12} { // the third is nonsense
			out[recordingID(n+1)] = map[string]any{"0": map[string]any{"rhythm": map[string]any{"bpm": bpm}}}
		}
	} else {
		for n, sad := range []float64{0.95, 0.5, 0.95} {
			mood := func(name string, p float64) map[string]any { return map[string]any{"all": map[string]any{name: p}} }
			out[recordingID(n+1)] = map[string]any{"0": map[string]any{"highlevel": map[string]any{
				"mood_sad": mood("sad", sad), "mood_relaxed": mood("relaxed", 0.9), "mood_happy": mood("happy", float64(n)*0.45),
			}}}
		}
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (b *bench) archive() *archive {
	b.Helper()
	a := &archive{}
	srv := httptest.NewServer(a)
	b.Cleanup(srv.Close)
	b.e.Genres = listenbrainz.New("sleeve-test", listenbrainz.WithBase(srv.URL+"/"))
	b.e.Sounds = acousticbrainz.New("sleeve-test", acousticbrainz.WithBase(srv.URL+"/"))
	return a
}

func (b *bench) offers() map[string]*Details {
	b.Helper()
	all, err := b.e.Songs(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	out := map[string]*Details{}
	for _, s := range all {
		if s.Found != nil {
			out[s.Path] = s.Found
		}
	}
	return out
}

func TestDetailsAreOfferedAndWrittenOnRequest(t *testing.T) {
	b := newBench(t)
	a := b.archive()
	b.drop(b.rip("one", ".flac", 1, 2, 3, 4))
	before := b.tags(paths(".flac", 1)[0])
	if a.genres.Load() != 0 || len(b.offers()) != 0 {
		t.Fatal("it asked without being told to")
	}

	b.e.cfg.Details = true
	for range 2 { // the second time there's nothing left to ask
		if err := b.e.lookUp(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if g, s := a.genres.Load(), a.sounds.Load(); g != 1 || s != 2 {
		t.Errorf("asked %d and %d times", g, s)
	}
	if l := b.e.Lookup(); l == nil || l.Done != songs4 || l.Total != songs4 {
		t.Errorf("progress: %+v", l)
	}
	if got := b.tags(paths(".flac", 1)[0]); !sameTags(got, before) {
		t.Error("a lookup changed a file")
	}
	got := b.offers()
	want := map[string]Details{
		paths(".flac", 1)[0]: {Genre: "Dream Pop", BPM: 96, Moods: []string{"relaxed", "sad"}},
		paths(".flac", 2)[0]: {Genre: "Dream Pop", BPM: 180, Moods: []string{"relaxed"}},
		paths(".flac", 3)[0]: {Genre: "Dream Pop", Moods: []string{"relaxed"}}, // happy and sad at once
	}
	for p, w := range want {
		if d := got[p]; d == nil || d.Genre != w.Genre || d.BPM != w.BPM || !slices.Equal(d.Moods, w.Moods) {
			t.Errorf("%s: %+v", p, d)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d offers", len(got))
	}

	out, err := b.e.WriteDetails(t.Context(), paths(".flac", 1, 2, 4))
	if err != nil || out.Songs != 2 || len(out.Paths) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	now := b.tags(paths(".flac", 1)[0])
	if now.Genre != "Dream Pop" || now.BPM != 96 || !slices.Equal(now.Moods, []string{"relaxed", "sad"}) || now.Identity() != before.Identity() {
		t.Errorf("written: %+v", now)
	}
	b.inStep()
	// The rest of the album decides now.
	if d := b.offers()[paths(".flac", 4)[0]]; d == nil || d.Genre != "Dream Pop" {
		t.Errorf("a song that nobody knows: %+v", d)
	}
	if err := b.e.Undo(t.Context(), out.Change); err != nil {
		t.Fatal(err)
	}
	if now := b.tags(paths(".flac", 1)[0]); !sameTags(now, before) {
		t.Errorf("after undo: %+v", now)
	}
	b.inStep()
}

func TestNewSongsComeWithTheirDetails(t *testing.T) {
	b := newBench(t)
	a := b.archive()
	b.e.cfg.Details = true
	b.drop(b.rip("one", ".flac", 1))
	if got := b.tags(paths(".flac", 1)[0]); got.Genre != "Dream Pop" || got.BPM != 0 || a.sounds.Load() != 0 {
		t.Errorf("a drop waits for the slow archive: %+v", got)
	}
	if err := b.e.lookUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.drop(b.rip("two", ".flac", 1, 2))
	if d := b.offers()[paths(".flac", 1)[0]]; d == nil || d.BPM != 96 {
		t.Errorf("offer: %+v", d)
	}
	a.down.Store(true)
	b.drop(b.rip("three", ".flac", 3))
	if got := b.tags(paths(".flac", 3)[0]); got.Title != titles[2] {
		t.Errorf("a drop needs the services: %+v", got)
	}
	b.inStep()
}

func TestWatchDetailsStopsWithSleeve(t *testing.T) {
	b := newBench(t)
	a := b.archive()
	b.drop(b.rip("one", ".flac", 1))
	if err := b.e.WatchDetails(t.Context()); err != nil || a.genres.Load() != 0 {
		t.Fatalf("it's off: %v", err)
	}
	b.e.cfg.Details = true
	a.down.Store(true)
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	go func() { done <- b.e.WatchDetails(ctx) }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("it goes on")
	}
}

// Files keep the tempo and moods that another program gave them before sleeve
// knew these tags.
func TestForeignTempoStays(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1))
	rel := paths(".flac", 1)[0]
	p := b.e.LibraryPath(rel)
	if err := taglib.WriteTags(p, map[string][]string{taglib.BPM: {"111"}, "MOOD": {"Blue"}}, 0); err != nil {
		t.Fatal(err)
	}
	sum, err := audio.Hash(p)
	if err != nil {
		t.Fatal(err)
	}
	all, err := b.e.DB.AllTracks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	all[0].File.SHA256 = sum // the database of an older sleeve: the file is right, and the tempo unknown
	if err := b.e.DB.ReplaceTracks(t.Context(), []store.Track{*all[0]}); err != nil {
		t.Fatal(err)
	}
	out := b.edit(Retag{Songs: []string{rel}, Set: Fields{Genre: new("Folk")}})
	check := func(genre string) {
		t.Helper()
		if got := b.tags(rel); got.Genre != genre || got.BPM != 111 || !slices.Equal(got.Moods, []string{"Blue"}) {
			t.Errorf("tags: %+v", got)
		}
	}
	check("Folk")
	b.inStep()
	if err := b.e.Undo(t.Context(), out.Change); err != nil {
		t.Fatal(err)
	}
	check("")
	b.inStep()
}

func TestGenres(t *testing.T) {
	g := func(name string, votes int) listenbrainz.Genre { return listenbrainz.Genre{Name: name, Votes: votes} }
	for want, in := range map[string]listenbrainz.Genres{
		"":                 {},
		"alternative rock": {Album: []listenbrainz.Genre{g("rock", 3), g("alternative rock", 3)}},
		"punk":             {Album: []listenbrainz.Genre{g("rock", 1)}, Song: []listenbrainz.Genre{g("punk", 2)}},
		"rock":             {Album: []listenbrainz.Genre{g("non-music", 5), g("rock", 1)}, Artist: []listenbrainz.Genre{g("jazz", 1)}},
	} {
		if got := genreOf(in); got != want {
			t.Errorf("%+v: %q", in, got)
		}
	}
	known := spellings([]*store.Track{{Tags: tags.Set{Genre: "Hip-Hop"}}, {Tags: tags.Set{Genre: "Hip-Hop"}}, {Tags: tags.Set{Genre: "Hip Hop"}}})
	for in, want := range map[string]string{"hip hop": "Hip-Hop", "edm": "EDM", "drum and bass": "Drum And Bass", "élan": "Élan", "": ""} {
		if got := writeGenre(in, known); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestMoodsOf(t *testing.T) {
	for _, c := range []struct {
		name string
		sure map[string]float64
		want []string
	}{
		{"unsure", map[string]float64{"relaxed": 0.85, "party": 0.89}, nil},
		{"sad needs less", map[string]float64{"sad": 0.82, "relaxed": 0.95}, []string{"relaxed", "sad"}},
		{"both can't be", map[string]float64{"aggressive": 0.95, "relaxed": 0.95}, nil},
		{"metal isn't party music", map[string]float64{"aggressive": 0.95, "danceable": 0.99, "party": 0.95}, []string{"aggressive"}},
		{"happy is never trusted", map[string]float64{"happy": 0.99, "danceable": 0.95}, []string{"danceable"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := moodsOf(c.sure); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestWMATakesTwoMoods(t *testing.T) {
	b := newBench(t)
	b.archive()
	b.drop(b.rip("one", ".wma", 1, 2, 3, 4))
	b.e.cfg.Details = true
	if err := b.e.lookUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	song := paths(".wma", 1)[0]
	out, err := b.e.WriteDetails(t.Context(), []string{song})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.tags(song); len(got.Moods) != 2 || got.BPM != 96 {
		t.Errorf("%+v", got)
	}
	if err := b.e.Undo(t.Context(), out.Change); err != nil {
		t.Error(err)
	}
}
