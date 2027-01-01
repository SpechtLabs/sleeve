package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spechtlabs/sleeve/internal/itunes"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
)

// The bench has no AcoustID, so these songs are only known by their names.
func TestASongGoesToItsAlbumAndTheNextOneJoinsIt(t *testing.T) {
	b := newBench(t)
	b.drop(b.song("video/Odile Marrow - "+titles[1]+" (Official Video).mp3", 2, seconds(2)+2, "", "Odile Marrow", ""))
	b.want("library", b.library(), paths(".mp3", 2)...)
	b.drop(b.song("more/"+titles[3]+" - Odile Marow.mp3", 4, seconds(4), "", "", ""))
	b.want("library", b.library(), paths(".mp3", 2, 4)...)
	if n := len(b.questions()); n != 0 {
		t.Errorf("%d questions", n)
	}
	if set := b.tags(paths(".mp3", 4)[0]); set.Track != 4 || set.Release != releaseID || set.Recording != recordingID(4) {
		t.Errorf("%+v", set)
	}
}

func TestNamesInTheTagsAreEnough(t *testing.T) {
	b := newBench(t)
	b.drop(b.song("new/Wren Okafor - Low Tide (Lyrics).mp3", 7, 20, "Low Tide", "Wren Okafor-", ""))
	b.want("library", b.library(), "Wren Okafor/Singles/Low Tide.mp3")
	// Nobody confirms these: an unknown order of names, and a long mix.
	b.drop(b.song("odd/Night Bus - Rain Check.mp3", 8, 20, "", "", ""))
	b.drop(b.song("mix/mix.mp3", 9, longMix, "Summer Mix", "Wren Okafor", ""))
	if n := len(b.questions()); n != 2 {
		t.Errorf("%d questions, library %q", n, b.library())
	}
}

const longMix = 16 * 60

func TestSinglesMoveToTheirAlbumAndKeepTheirID(t *testing.T) {
	b := newBench(t)
	b.drop(b.song("old/x.mp3", 3, seconds(3), titles[2], "Odile Marrow", ""))
	one := "Odile Marrow/Singles/" + titles[2] + ".mp3"
	if _, err := b.e.Edit(t.Context(), []Retag{{Songs: b.library(), Set: Fields{Single: true}}}, false); err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library(), one)
	id := b.tags(one).Identity()
	if id == "" {
		t.Fatal("the single has no identity")
	}
	if err := b.e.findHomes(t.Context()); err != nil {
		t.Fatal(err)
	}
	songs, err := b.e.Songs(t.Context())
	if err != nil || len(songs) != 1 || songs[0].Home == nil || songs[0].Home.Album != "Glasshouse Weather" || songs[0].Home.Track != 3 {
		t.Fatalf("%+v, %v", songs[0].Home, err)
	}
	if l := b.e.Searched(); l.Done != 1 || l.Total != 1 {
		t.Errorf("searched %+v", l)
	}
	out, err := b.e.MoveHome(t.Context(), []string{one}, true)
	if err != nil || len(out.Paths) != 1 || out.Paths[0][1] != paths(".mp3", 3)[0] {
		t.Fatalf("%+v, %v", out, err)
	}
	b.want("after a try", b.library(), one)
	if out, err = b.e.MoveHome(t.Context(), []string{one}, false); err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library(), paths(".mp3", 3)...)
	if now := b.tags(paths(".mp3", 3)[0]); now.Identity() != id || now.Track != 3 || now.Release != releaseID {
		t.Errorf("was %s, now %+v", id, now)
	}
	if err := b.e.Undo(t.Context(), out.Change); err != nil {
		t.Fatal(err)
	}
	b.want("after undo", b.library(), one)

	// A place on the album that's taken isn't offered.
	b.drop(b.rip("all", ".flac", 1, 2, 3, 4))
	if songs, err = b.e.Songs(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, s := range songs {
		if s.Home != nil {
			t.Errorf("%s is offered %+v", s.Path, s.Home)
		}
	}
}

// shop is a catalog with one album.
type shop []itunes.Song

func (s shop) Songs(context.Context, string, string) ([]itunes.Song, error) { return s, nil }

func (s shop) Released(context.Context, int64) (string, error) { return s[0].Released, nil }

func TestTheOtherCatalogueHelpsWhenMusicBrainzIsDown(t *testing.T) {
	b := newBench(t)
	busy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer busy.Close()
	b.e.MB = musicbrainz.New(b.e.DB, "sleeve-test", musicbrainz.WithBase(busy.URL+"/"), musicbrainz.WithInterval(0), musicbrainz.WithAttempts(1))
	sold := func(title, album, by string, track, secs int) itunes.Song {
		return itunes.Song{Artist: "Wren Okafor", Title: title, Album: album, AlbumArtist: by, Released: "2016-03-04", Length: secs * 1000, Disc: 1, Discs: 1, Track: track, Tracks: 9}
	}
	b.e.Store = shop{
		sold("Low Tide", "Summer Sampler", "Various Artists", 1, 20),
		sold("Low Tide", "Lantern Row (Deluxe Edition)", "", 3, 20),
		sold("Salt Road", "Lantern Row", "", 5, 24),
		sold("Salt Road (Live)", "Lantern Row Live", "", 5, 24),
	}
	b.drop(b.song("a/Wren Okafor - Low Tide.mp3", 7, 20, "", "", ""))
	b.drop(b.song("b/Wren Okafor - Salt Road.mp3", 8, 24, "", "", ""))
	b.want("library", b.library(), "Wren Okafor/Lantern Row (2016)/03 - Low Tide.mp3", "Wren Okafor/Lantern Row (2016)/05 - Salt Road.mp3")
	if n := len(b.questions()); n != 0 {
		t.Errorf("%d questions", n)
	}
}

func TestSongsOfOneAlbumAgreeOnItsRelease(t *testing.T) {
	b := newBench(t)
	// The library has the album without a release, because only the shop knew it.
	mb := b.e.MB
	b.e.MB = musicbrainz.New(b.e.DB, "sleeve-test", musicbrainz.Offline())
	b.e.Store = shop{{Artist: "Odile Marrow", Title: titles[1], Album: "Glasshouse Weather", Released: "2019-01-01", Length: seconds(2) * 1000, Disc: 1, Discs: 1, Track: 2, Tracks: 4}}
	b.drop(b.song("a/Odile Marrow - "+titles[1]+".mp3", 2, seconds(2), "", "", ""))
	b.want("library", b.library(), paths(".mp3", 2)...)
	b.e.MB, b.e.Store = mb, nil
	b.drop(b.song("b/Odile Marrow - "+titles[3]+".mp3", 4, seconds(4), "", "", ""))
	b.want("library", b.library(), paths(".mp3", 2, 4)...)
	for _, p := range b.library() {
		if set := b.tags(p); set.Release != "" {
			t.Errorf("%s has the release %s", p, set.Release)
		}
	}
}
