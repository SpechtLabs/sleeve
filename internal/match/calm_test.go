package match

import (
	"testing"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/music"
)

func TestSingleAllowsALittleMoreForVideos(t *testing.T) {
	for name, c := range map[string]struct {
		file, artist, title string
		score, off          float64
		want                Kind
	}{
		"exact":             {"Wren Okafor - Low Tide", "Wren Okafor", "Low Tide", 0.91, 1, Single},
		"a few seconds":     {"Wren Okafor - Low Tide", "Wren Okafor", "Low Tide", 0.95, 6, Single},
		"and less sure":     {"Wren Okafor - Low Tide", "Wren Okafor", "Low Tide", 0.91, 6, Ask},
		"a video":           {"Wren Okafor - Low Tide", "Wren Okafor", "Low Tide", 0.98, 30, Single},
		"too long":          {"Wren Okafor - Low Tide", "Wren Okafor", "Low Tide", 0.98, 60, Ask},
		"a typo":            {"Wren Okaffor - Low Tide", "Wren Okafor", "Low Tide", 0.98, 1, Single},
		"backwards":         {"Low Tide - Wren Okafor (Official Video)", "Wren Okafor", "Low Tide", 0.98, 1, Single},
		"acoustic":          {"Wren Okafor - Low Tide", "Wren Okafor", "Low Tide (Akustik)", 0.98, 1, Ask},
		"another artist":    {"Wren Okafor - Low Tide", "Odile Marrow", "Low Tide", 0.98, 1, Ask},
		"another version":   {"Wren Okafor - Low Tide", "Wren Okafor", "Low Tide (live)", 0.98, 5, Ask},
		"odd spelling":      {"Low Tide - Wrink", "Wr!nk", "Low Tide", 0.94, 2, Single},
		"without the band":  {"Wren Okafor- Low Tide", "Wren Okafor & The Harbor Lights", "Low Tide", 0.97, 1, Single},
		"a very short lead": {"Wren - Low Tide", "Wren & The Harbor Lights", "Low Tide", 0.97, 1, Ask},
	} {
		t.Run(name, func(t *testing.T) {
			f := &music.File{Path: c.file + ".mp3", SHA256: "x", Duration: 200}
			m := &Matcher{Hits: map[string][]acoustid.Hit{"x": {{ID: "r", Title: c.title, Artists: []string{c.artist}, Score: c.score, Duration: 200 + c.off}}}}
			if d := m.single(f); d.Kind != c.want {
				t.Errorf("got %s, want %s", d.Kind, c.want)
			}
		})
	}
}

func TestReadings(t *testing.T) {
	for in, want := range map[string]reading{
		"Zwei Worte in Zukunft-Wren":         {album: "Zwei Worte in Zukunft", artist: "Wren"},
		"Kitchen Tapes- Wren Okafor":         {album: "Kitchen Tapes", artist: "Wren Okafor"},
		"Wren Okafor - 2019 - Kitchen Tapes": {album: "Kitchen Tapes", artist: "Wren Okafor - 2019"},
	} {
		found := false
		for _, r := range readings(in) {
			found = found || r == want
		}
		if !found {
			t.Errorf("%q: %+v", in, readings(in))
		}
	}
	if r := readings("Pile of 97 files"); len(r) != 0 {
		t.Errorf("a pile: %+v", r)
	}
}

func TestComplete(t *testing.T) {
	song := func(disc, track int) *music.File {
		f := &music.File{Path: "a/b.mp3"}
		f.Tags.Album, f.Tags.Artist, f.Tags.Title, f.Tags.Disc, f.Tags.Track = "Kitchen Tapes", "Wren Okafor", "Low Tide", disc, track
		return f
	}
	other := song(0, 3)
	other.Tags.Album = "Another"
	for name, c := range map[string]struct {
		files []*music.File
		loose bool
		want  bool
	}{
		"one disc":          {files: []*music.File{song(0, 2), song(0, 1), song(0, 3)}, want: true},
		"two discs":         {files: []*music.File{song(1, 1), song(1, 2), song(2, 1)}, want: true},
		"a disc is missing": {files: []*music.File{song(1, 1), song(1, 2), song(3, 1)}},
		"twice the same":    {files: []*music.File{song(1, 1), song(1, 1), song(1, 2)}},
		"another album":     {files: []*music.File{song(0, 1), song(0, 2), other}},
		"no number":         {files: []*music.File{song(0, 1), song(0, 2), song(0, 0)}},
		"too few":           {files: []*music.File{song(0, 1), song(0, 2)}},
		"a loose pile":      {files: []*music.File{song(0, 1), song(0, 2), song(0, 3)}, loose: true},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGroup("Kitchen Tapes", map[string][]*music.File{"1": c.files}, c.loose)
			g.Album = "Kitchen Tapes"
			if got := g.complete(); got != c.want {
				t.Errorf("got %v", got)
			}
		})
	}
}
