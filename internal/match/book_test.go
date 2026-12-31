package match

import (
	"slices"
	"testing"

	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
)

func TestLabeled(t *testing.T) {
	file := func(path, genre, album string, seconds float64) *music.File {
		return &music.File{Path: path, Duration: seconds, Tags: music.Tags{Genre: genre, Album: album}}
	}
	for name, c := range map[string]struct {
		files []*music.File
		want  bool
	}{
		"genre":                {[]*music.File{file("a/1.mp3", "Audiobook", "", 200), file("a/2.mp3", "Audiobook", "", 200)}, true},
		"genre in German":      {[]*music.File{file("a/1.mp3", "Hörbuch & gesprochene Inhalte", "", 900)}, true},
		"genre, decomposed":    {[]*music.File{file("a/1.mp3", "Ho\u0308rbuch", "", 900)}, true},
		"half without a genre": {[]*music.File{file("a/1.mp3", "Speech", "", 300), file("a/2.mp3", "Other", "", 300)}, true},
		"most without a genre": {[]*music.File{file("a/1.mp3", "Speech", "", 300), file("a/2.mp3", "", "", 300), file("a/3.mp3", "", "", 300)}, false},
		"one speech on a CD":   {[]*music.File{file("a/1.mp3", "Speech", "", 300), file("a/2.mp3", "Rock", "", 300)}, false},
		"a skit":               {[]*music.File{file("skit.mp3", "Speech", "", 40)}, false},
		"m4b":                  {[]*music.File{file("book.m4b", "Rock", "", 9000)}, true},
		"folder":               {[]*music.File{file("Hörbücher/Low Tide/1.mp3", "", "", 900)}, true},
		"album":                {[]*music.File{file("a/1.mp3", "", "Low Tide (Hörspiel)", 900)}, true},
		"one album of a pile":  {[]*music.File{file("1.mp3", "", "Low Tide (Hörspiel)", 900), file("2.mp3", "", "Slipway", 200)}, false},
		"part of a word":       {[]*music.File{file("a/1.mp3", "", "Audiobooklet", 900)}, false},
		"music":                {[]*music.File{file("a/1.mp3", "Rock", "Low Tide", 900)}, false},
		"spoken word":          {[]*music.File{file("a/1.mp3", "Spoken Word", "Low Tide", 900)}, false},
		"nothing":              {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := Labeled(&Group{Units: [][]*music.File{c.files}}, ""); (got != "") != c.want {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestTheDropsNameIsALabel(t *testing.T) {
	g := &Group{Units: [][]*music.File{{{Path: "1.mp3", Duration: 900}}}}
	if Labeled(g, "Low Tide, unabridged") == "" || Labeled(g, "Low Tide") != "" {
		t.Error("the name of the drop has to decide")
	}
}

func TestIsBook(t *testing.T) {
	r := &musicbrainz.Release{}
	if IsBook(nil) || IsBook(r) {
		t.Error("music is no book")
	}
	if r.ReleaseGroup.SecondaryTypes = []string{"Audio drama"}; !IsBook(r) {
		t.Error("a radio play is a book")
	}
}

func TestPilesWithoutAFolder(t *testing.T) {
	names := []string{"Night Ferry.mp3", "The Low Tide (Part 1 of 2).mp3", "The Low Tide (Part 2 of 2).mp3", "01 Dawn.mp3", "02 - Dusk.mp3", "1984.mp3", "20.000 Fathoms.mp3", "Slipway Teil 3.mp3", "Part 4.mp3", "Harbor/One.mp3", "Harbor/Two.mp3"}
	var files []*music.File
	for _, n := range names {
		files = append(files, &music.File{Path: n})
	}
	sizes := func(drop string) (out []int) {
		for _, g := range Piles(files, drop) {
			out = append(out, len(g.Units))
		}
		return out
	}
	if got := sizes("Pile of 11 files"); !slices.Equal(got, []int{1, 2, 2, 1, 1, 1, 1, 2}) {
		t.Errorf("a pile: %v", got)
	}
	if got := sizes("Night Ferry"); !slices.Equal(got, []int{9, 2}) {
		t.Errorf("a folder: %v", got)
	}
	for i, want := range map[int]string{0: "Night Ferry", 1: "The Low Tide", 7: "Slipway", 8: "Part 4"} {
		if got := FileTitle(files[i]); got != want {
			t.Errorf("%s: %q", names[i], got)
		}
	}
}
