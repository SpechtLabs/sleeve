package engine

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

const (
	guestID = "66666666-6666-4666-8666-666666666666"
	madeID  = "77777777-7777-4777-8777-777777777777"
	duetID  = "88888888-8888-4888-8888-888888888888"
)

// duet is a song by two artists, with its producer in the credit.
func duet() musicbrainz.Recording {
	who := func(id, name, join string) musicbrainz.Credit {
		return musicbrainz.Credit{Name: name, JoinPhrase: join, Artist: musicbrainz.Artist{ID: id, Name: name}}
	}
	return musicbrainz.Recording{ID: duetID, Title: "Night Bus", Length: 100_000, ArtistCredit: []musicbrainz.Credit{
		who(artistID, "ODILE MARROW", " & "), who(guestID, "Bo Lind", " prod. "), who(madeID, "Ada & Co", ""),
	}}
}

// knowsDuet is a MusicBrainz with only that song.
func (b *bench) knowsDuet() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var out any = map[string]any{}
		switch {
		case r.URL.Path == "/recording/"+duetID:
			out = duet()
		case r.URL.Path == "/recording" && strings.Contains(r.URL.Query().Get("query"), "Night Bus"):
			out = map[string]any{"recordings": []musicbrainz.Recording{duet()}}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	b.Cleanup(srv.Close)
	b.e.MB = musicbrainz.New(b.e.DB, "sleeve-test", musicbrainz.WithBase(srv.URL+"/"), musicbrainz.WithInterval(0))
}

// retag writes tags the way an older sleeve did.
func (b *bench) retag(rel string, change func(*tags.Set)) {
	b.Helper()
	t, err := b.e.DB.Track(b.Context(), rel)
	if err != nil || t == nil {
		b.Fatalf("%s: %v", rel, err)
	}
	set := t.Tags
	change(&set)
	if err := b.e.rewrite(b.Context(), &store.Change{Kind: KindEdited}, []*rewrite{{track: t, set: &set, to: rel}}); err != nil {
		b.Fatal(err)
	}
}

func TestArtistsGetNamesOfTheirOwn(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("rip", ".mp3", 1, 2, 3, 4)) // the library spells Odile Marrow like this
	one := b.single("x/a.flac", 3, "Night Bus", "Odile Marrow & Bo Lind prod. Ada & Co")
	b.retag(one, func(s *tags.Set) {
		s.Recording, s.ArtistIDs, s.AlbumArtistIDs = duetID, []string{artistID, guestID, madeID}, []string{artistID, guestID}
		s.AlbumArtist = "Odile Marrow & Bo Lind"
	})
	id := b.tags(one).Identity()
	b.knowsDuet()
	all := append(paths(".mp3", 1, 2, 3, 4), one)

	try, err := b.e.NameArtists(t.Context(), all, true)
	if err != nil || try.Songs != 1 || len(try.Names) != 1 || try.Names[0].Path != one || len(try.Paths) != 0 {
		t.Fatalf("%+v, %v", try, err)
	}
	if b.tags(one).Artists != nil {
		t.Error("a try changed the file")
	}
	out, err := b.e.NameArtists(t.Context(), all, false)
	if err != nil {
		t.Fatal(err)
	}
	now := b.tags(one)
	two := []string{"Odile Marrow", "Bo Lind"}
	if now.Artist != "ODILE MARROW & Bo Lind" || !slices.Equal(now.Artists, two) || !slices.Equal(now.AlbumArtists, two) || !slices.Equal(now.Producers, []string{"Ada & Co"}) {
		t.Errorf("%+v", now)
	}
	if now.AlbumArtist != "Odile Marrow & Bo Lind" || now.Identity() != id || !slices.Equal(now.ArtistIDs, []string{artistID, guestID}) {
		t.Errorf("%+v", now)
	}
	b.inStep()
	if _, err := b.e.NameArtists(t.Context(), all, false); err == nil {
		t.Error("there was something left to do")
	}
	// Undo brings the old credit back, and it can be done again.
	if err := b.e.Undo(t.Context(), out.Change); err != nil {
		t.Fatal(err)
	}
	if s := b.tags(one); s.Artist != "Odile Marrow & Bo Lind prod. Ada & Co" || len(s.Artists)+len(s.AlbumArtists)+len(s.Producers) != 0 || len(s.ArtistIDs) != 3 {
		t.Errorf("after undo: %+v", s)
	}
	b.inStep()
	if out, err = b.e.NameArtists(t.Context(), all, false); err != nil {
		t.Fatal(err)
	}
	// Another artist has other names.
	b.edit(Retag{Songs: []string{one}, Set: Fields{Artist: new("Wren Okafor")}})
	if s := b.tags(one); s.Artists != nil {
		t.Errorf("%+v", s)
	}
	if err := b.e.Undo(t.Context(), out.Change); err == nil {
		t.Error("the later change is on top")
	}
}

func TestOthersOnMusicBrainzAreLeftAlone(t *testing.T) {
	b := newBench(t)
	one := b.single("x/a.flac", 3, "Night Bus", "Odile Marrow & Kit")
	b.retag(one, func(s *tags.Set) { s.Recording, s.ArtistIDs = duetID, []string{artistID, releaseID} })
	b.knowsDuet()
	out, err := b.e.NameArtists(t.Context(), []string{one}, true)
	if err != nil || out.Songs != 0 || len(out.Notes) != 1 {
		t.Errorf("%+v, %v", out, err)
	}
}

func TestAClipIsAQuestion(t *testing.T) {
	b := newBench(t)
	b.knowsDuet()
	// MusicBrainz knows 100 seconds of it.
	b.drop(b.song("new/a/Odile Marrow - Night Bus.mp3", 7, 30, "Night Bus", "Odile Marrow", "Night Bus", fromLabel...))
	qs := b.questions()
	if len(qs) != 1 || qs[0].Why != "clip" || len(b.library()) != 0 {
		t.Fatalf("%+v, library %q", qs, b.library())
	}
	if err := b.e.Answer(t.Context(), qs[0].ID, &Answer{Action: "discard"}); err != nil {
		t.Fatal(err)
	}
	// 80 seconds may be another version. The credit says who it is.
	b.drop(b.song("new/b/Odile Marrow - Night Bus.mp3", 8, 80, "Night Bus", "Odile Marrow", "Night Bus", fromLabel...))
	lib := b.library()
	if len(lib) != 1 || len(b.questions()) != 0 {
		t.Fatalf("library %q", lib)
	}
	if s := b.tags(lib[0]); !slices.Equal(s.Artists, []string{"ODILE MARROW", "Bo Lind"}) || len(s.Producers) != 1 || s.Recording != "" {
		t.Errorf("%+v", s)
	}
	// Nobody knows this one, but the library has all of it.
	b.drop(b.song("new/c/Wren Okafor - Depot.mp3", 9, 60, "Depot", "Wren Okafor", "Depot", fromLabel...))
	b.drop(b.song("new/d/Wren Okafor - Depot.mp3", 10, 20, "Depot", "Wren Okafor", "Depot", fromLabel...))
	if qs = b.questions(); len(qs) != 1 || qs[0].Why != "clip" {
		t.Errorf("%+v, library %q", qs, b.library())
	}
}

// An album whose second song has a guest: the job asks for the release, and
// waits while nobody answers.
func TestTheJobNamesArtistsOnAnAlbum(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("rip", ".mp3", 1, 2, 3, 4))
	songs := paths(".mp3", 1, 2, 3, 4)
	for _, song := range songs[:3] {
		b.retag(song, func(s *tags.Set) {
			s.Artist, s.ArtistIDs = "Odile Marrow feat. Bo Lind", []string{artistID, guestID}
		})
	}
	b.retag(songs[3], func(s *tags.Set) { // MusicBrainz has nothing about this one
		s.ArtistIDs, s.Recording, s.ReleaseTrack, s.Release = []string{artistID, guestID}, "", "", ""
	})

	up := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		a := album()
		guest := duet().ArtistCredit[:2]
		guest[1].JoinPhrase = ""
		a.Media[0].Tracks[0].ArtistCredit = guest
		a.Media[0].Tracks[1].ArtistCredit = nil // then it's the album's, and that's only one artist
		a.Media[0].Tracks[2].ID = "moved"       // the recording is the next one to ask
		if strings.HasPrefix(r.URL.Path, "/release/") {
			_ = json.NewEncoder(w).Encode(a)
			return
		}
		_ = json.NewEncoder(w).Encode(musicbrainz.Recording{ID: recordingID(3), ArtistCredit: guest})
	}))
	t.Cleanup(srv.Close)
	db, err := store.Open(t.Context(), t.TempDir()+"/answers.db") // the other one remembers the real album
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	b.e.MB = musicbrainz.New(db, "sleeve-test", musicbrainz.WithBase(srv.URL+"/"), musicbrainz.WithInterval(0), musicbrainz.WithAttempts(1))

	if err := b.e.StartJob(t.Context(), JobArtists, songs); err != nil {
		t.Fatal(err)
	}
	if wait := b.e.workOnJob(t.Context()); wait != jobPause || !b.e.Job().Waiting {
		t.Errorf("wait %s, %+v", wait, b.e.Job())
	}
	up = true
	b.e.workOnJob(t.Context())
	if j := b.e.Job(); !j.Finished || j.Changed != 2 || j.Done != 4 || j.Failed != 0 {
		t.Errorf("%+v", j)
	}
	for i, want := range [][]string{{"Odile Marrow", "Bo Lind"}, nil, {"Odile Marrow", "Bo Lind"}, nil} {
		if s := b.tags(songs[i]); !slices.Equal(s.Artists, want) || s.AlbumArtists != nil || s.Producers != nil {
			t.Errorf("song %d: %+v", i+1, s)
		}
	}
	b.inStep()
}
