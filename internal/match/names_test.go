package match

import (
	"context"
	"testing"

	"github.com/spechtlabs/sleeve/internal/itunes"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
)

func TestRead(t *testing.T) {
	for path, want := range map[string]Names{
		"Odile Marrow - Slow Water (Official Video).mp3":         {"Odile Marrow", "Slow Water"},
		"Odile Marrow- Slow Water [Lyrics] HQ.mp3":               {"Odile Marrow", "Slow Water"},
		"03 - Odile Marrow - Slow Water.mp3":                     {"Odile Marrow", "Slow Water"},
		"Slow Water.mp3":                                         {"", "Slow Water"},
		"Odile Marrow - Slow Water (Performance Musikvideo).mp3": {"Odile Marrow", "Slow Water"},
		"Odile Marrow - Slow Water (Live Music Video).mp3":       {"Odile Marrow", "Slow Water (Live)"},
		"Odile Marrow - Slow Water (The HD Cut).mp3":             {"Odile Marrow", "Slow Water (The HD Cut)"},
		"Odile Marrow feat. Wren Okafor - Slow Water.mp3":        {"Odile Marrow feat. Wren Okafor", "Slow Water"},
	} {
		if got := Read(&music.File{Path: path}); got.Names != want {
			t.Errorf("%s: %+v", path, got)
		}
	}
	sampler := &music.File{Path: "Odile Marrow - 04 - Slow Water.mp3"}
	sampler.Tags.Artist = "Various Artists"
	if got := Read(sampler); got.Names != (Names{"Odile Marrow", "Slow Water"}) {
		t.Errorf("from a sampler: %+v", got)
	}
	if !Read(&music.File{Path: "Odile Marrow - Slow Water (Guitar Playthrough) _ Wren Okafor.mp3"}).Cover {
		t.Error("misses who really plays")
	}
	if !Read(&music.File{Path: "Slow Water (Odile Marrow cover) - Wren Okafor.mp3"}).Cover {
		t.Error("misses a cover")
	}
}

func TestGuestsMatter(t *testing.T) {
	n := Names{"Odile Marrow feat. Wren Okafor", "Slow Water"}
	for credit, want := range map[string]bool{"Odile Marrow Slow Water": false, "Odile Marrow Slow Water (feat. Wren Okafor)": true, "Odile Marrow & Wren Okafor Slow Water": true} {
		if withGuests(n, credit) != want {
			t.Errorf("%s: %v", credit, !want)
		}
	}
	if !withGuests(Names{"Odile Marrow", "Slow Water"}, "Odile Marrow feat. Wren Okafor Slow Water") {
		t.Error("a file may leave the guest out")
	}
}

type shop []itunes.Song

func (s shop) Songs(context.Context, string, string) ([]itunes.Song, error) { return s, nil }
func (s shop) Released(context.Context, int64) (string, error)              { return "2013-01-07", nil }

func TestListedPrefersTheArtistsOwnAlbum(t *testing.T) {
	sold := func(title, album, by string, tracks, secs int) itunes.Song {
		return itunes.Song{Artist: "Odile Marrow", Title: title, Album: album, AlbumArtist: by, Released: "2002-01-01", Length: secs * 1000, Track: 1, Tracks: tracks}
	}
	m := &Matcher{Store: shop{
		sold("Slow Water", "Slow Water - Single", "", 1, 200),
		sold("Slow Water", "The Best of Odile Marrow", "", 20, 200),
		sold("Slow Water", "Summer Hits", "Various Artists", 40, 200),
		sold("Slow Water (Club Edit)", "Night Shift", "", 9, 180),
		sold("Slow Water", "Glasshouse Weather (Deluxe Edition)", "", 14, 203),
	}}
	got, err := m.Listed(t.Context(), &Song{Artist: "Odile Marrow", Title: "Slow Water", Seconds: 201})
	if err != nil || got == nil || StoreAlbum(got.Album) != "Glasshouse Weather" || got.Released != "2013-01-07" {
		t.Errorf("%+v, %v", got, err)
	}
	m.Store = m.Store.(shop)[:3]
	if got, _ = m.Listed(t.Context(), &Song{Artist: "Odile Marrow", Title: "Slow Water", Seconds: 201}); got != nil {
		t.Errorf("a best-of or a sampler isn't the album: %+v", got)
	}
}

func TestTheRecordBeatsALiveAlbum(t *testing.T) {
	f := &music.File{Duration: 212}
	rec := func(secs int, kinds ...string) *musicbrainz.Recording {
		r := musicbrainz.Release{}
		r.ReleaseGroup.SecondaryTypes = kinds
		return &musicbrainz.Recording{Length: secs * 1000, Releases: []musicbrainz.Release{r}}
	}
	n := Names{"Odile Marrow", "Slow Water"}
	if distance(f, &n, rec(216, "Live")) < distance(f, &n, rec(202)) {
		t.Error("a video with an intro became a concert")
	}
	n.Title = "Slow Water (live)"
	if distance(f, &n, rec(216, "Live")) > distance(f, &n, rec(202)) {
		t.Error("a concert became the record")
	}
}

func TestASingleInTheShopIsNoAlbum(t *testing.T) {
	if r := storeRank(&itunes.Song{Artist: "Odile Marrow", Title: "Slow Water", Album: "Slow Water", Tracks: 4}); r != nowhere {
		t.Errorf("rank %d", r)
	}
}

func TestSameTake(t *testing.T) {
	if !sameTake("Slow Water", "Slow Water") || sameTake("Slow Water (live)", "Slow Water (live)") || sameTake("Slow Water", "Slow Water (Club Edit)") {
		t.Error("another length is fine for a video of the record, and for nothing else")
	}
}
