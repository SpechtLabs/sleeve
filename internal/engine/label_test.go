package engine

import (
	"slices"
	"testing"

	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
)

// fromLabel is what a downloader writes into a song that a label gave YouTube.
var fromLabel = []string{"-metadata", "comment=Provided to YouTube by Harbor Records", "-metadata", "date=20210507", "-metadata", "album_artist=Wren Okafor", "-metadata", "track="}

func TestTheLabelsNamesAreEnoughIfNobodyKnowsTheSong(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("rip", ".mp3", 1, 2, 3))
	before := b.library()

	// A folder with one song, credited to its producer as well, without a number.
	b.song("new/Rain Check/Wren Okafor, Bo Lind - Rain Check.mp3", 7, 20, "Rain Check", "Wren Okafor, Bo Lind", "Night Bus", fromLabel...)
	b.drop(b.src + "/new")
	one := "Wren Okafor/Night Bus (2021)/Rain Check.mp3"
	b.want("library", b.library(), append(slices.Clone(before), one)...)
	if set := b.tags(one); set.Artist != "Wren Okafor, Bo Lind" || set.AlbumArtist != "Wren Okafor" || set.Track != 0 || set.Identity() == "" {
		t.Errorf("%+v", set)
	}

	// More of the album, one with its number, and a release that's only a song.
	b.song("more/a.mp3", 8, 21, "Terminus", "Wren Okafor", "Night Bus", fromLabel...)
	b.song("more/b.mp3", 9, 22, "Depot", "Wren Okafor", "Night Bus", append(slices.Clone(fromLabel), "-metadata", "track=4")...)
	b.song("more/c.mp3", 10, 23, "Snow Day (Radio Edit)", "Wren Okafor", "Snow Day", fromLabel...)
	b.song("more/d.mp3", 11, 24, "Lone Oak", "Ada Fenn", "Lone Oak", append(slices.Clone(fromLabel), "-metadata", "album_artist=Ada Fenn")...)
	b.drop(b.src + "/more")
	b.want("library", b.library(), append([]string{"Ada Fenn/Singles/Lone Oak.mp3"}, append(slices.Clone(before),
		"Wren Okafor/Night Bus (2021)/04 - Depot.mp3", one, "Wren Okafor/Night Bus (2021)/Terminus.mp3", "Wren Okafor/Singles/Snow Day (Radio Edit).mp3")...)...)

	// What MusicBrainz knows still goes by MusicBrainz.
	b.song("known/x.mp3", 4, seconds(4), titles[3], "Odile Marrow", "Best Ferries", fromLabel...)
	b.drop(b.src + "/known")
	if !slices.Contains(b.library(), paths(".mp3", 4)[0]) {
		t.Errorf("library %q", b.library())
	}
	if n := len(b.questions()); n != 0 {
		t.Errorf("%d questions", n)
	}
}

func TestWithoutTheLabelsNoteAPersonDecides(t *testing.T) {
	b := newBench(t)
	b.song("new/Rain Check/Wren Okafor - Rain Check.mp3", 7, 20, "Rain Check", "Wren Okafor", "Night Bus", "-metadata", "comment=Not provided to YouTube by a label")
	b.drop(b.src + "/new")
	if n := len(b.questions()); n != 1 || len(b.library()) != 0 {
		t.Errorf("%d questions, library %q", n, b.library())
	}
}

func TestATitleTrackStaysWithItsAlbum(t *testing.T) {
	song := func(path, title string, track int) *music.File {
		return &music.File{Path: path, Tags: music.Tags{Title: title, Artist: "Wren Okafor", Album: "Night Bus", Track: track}}
	}
	title, other := song("a", "Night Bus", 0), song("b", "Depot", 0)
	for name, c := range map[string]struct {
		file  *music.File
		with  []*music.File
		alone bool
	}{
		"only itself":     {title, nil, true},
		"with the others": {title, []*music.File{other}, false},
		"another title":   {other, nil, false},
		"track 4":         {song("c", "Night Bus", 4), nil, false},
	} {
		g := &match.Group{Units: [][]*music.File{append([]*music.File{c.file}, c.with...)}}
		if got := aloneOn(&match.Decision{File: c.file, Group: g}); got != c.alone {
			t.Errorf("%s: %v", name, got)
		}
	}
}
