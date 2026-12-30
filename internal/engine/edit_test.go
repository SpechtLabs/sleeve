package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

func picture(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 600, 600))
	for i := range img.Pix {
		img.Pix[i] = color.Gray{Y: shade}.Y
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func (b *bench) edit(steps ...Retag) *Effect {
	b.Helper()
	out, err := b.e.Edit(b.Context(), steps, false)
	if err != nil {
		b.Fatal(err)
	}
	return out
}

func (b *bench) tags(rel string) *tags.Set {
	b.Helper()
	s, err := tags.ReadSet(b.e.LibraryPath(rel))
	if err != nil {
		b.Fatal(err)
	}
	return s
}

// inStep checks that the database says the same as the files.
func (b *bench) inStep() {
	b.Helper()
	all, err := b.e.DB.AllTracks(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	for _, t := range all {
		if s := b.tags(t.Path); !sameTags(s, &t.Tags) {
			b.Errorf("%s:\nfile %+v\n  db %+v", t.Path, s, t.Tags)
		}
		if path.Dir(t.Path) != t.Dir || t.File.Fingerprint == "" || t.Album == t.Tags.Single() {
			b.Errorf("%s: %s, album %v, fingerprint %q", t.Path, t.Dir, t.Album, t.File.Fingerprint)
		}
	}
	music := slices.DeleteFunc(b.library(), func(p string) bool { return !audioFile[path.Ext(p)] })
	if len(music) != len(all) {
		b.Errorf("%d files, %d in the database", len(music), len(all))
	}
	if left := tree(b.e.work()); len(left) > 0 {
		b.Errorf("left over: %v", left)
	}
}

func (b *bench) single(name string, n int, title, artist string) string {
	b.Helper()
	b.drop(b.song(name, 0, 20+n, title, artist, ""))
	for _, q := range b.questions() {
		if err := b.e.Answer(b.Context(), q.ID, &Answer{Action: "tags", Title: title, Artist: artist}); err != nil {
			b.Fatal(err)
		}
	}
	return artist + "/Singles/" + title + ".flac"
}

func TestEditRenamesAnAlbumAndUndoBringsItBack(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2, 3, 4))
	before := b.library()
	if err := os.WriteFile(b.e.LibraryPath(folder+"cover.jpg"), picture(t, 90), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.e.LibraryPath(folder+"booklet.pdf"), []byte("pages"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := b.tags(before[0])

	step := Retag{Songs: paths(".flac", 1, 2, 3, 4), Set: Fields{Album: new(" Glasshouse  Weather: Live?"), Year: new("2020")}}
	try, err := b.e.Edit(t.Context(), []Retag{step}, true)
	if err != nil {
		t.Fatal(err)
	}
	const to = "Odile Marrow/Glasshouse Weather - Live (2020)"
	if want := []FolderMove{{From: strings.TrimSuffix(folder, "/"), To: to, Songs: 4}}; !reflect.DeepEqual(try.Folders, want) || try.Songs != 4 || try.Change != 0 {
		t.Errorf("preview: %+v", try)
	}
	if got := b.tags(before[0]); !sameTags(got, old) {
		t.Error("the preview changed a file")
	}

	did := b.edit(step)
	var want []string
	for _, p := range append(slices.Clone(before), folder+"booklet.pdf", folder+"cover.jpg") {
		want = append(want, to+"/"+path.Base(p))
	}
	b.want("library", b.library(), want...)
	b.inStep()
	got := b.tags(to + "/01 - Tidewrack.flac")
	if got.Album != "Glasshouse Weather: Live?" || got.Year != "2020" || got.OriginalDate != "2020" || got.Release != releaseID || got.Title != old.Title {
		t.Errorf("tags: %+v", got)
	}
	c, err := b.e.DB.Change(t.Context(), did.Change)
	if err != nil {
		t.Fatal(err)
	}
	b.want("evidence", c.Evidence, "Album: Glasshouse Weather → Glasshouse Weather: Live? on 4 songs", "Year: 2019 → 2020 on 4 songs")
	if c.Title != "Odile Marrow - Glasshouse Weather: Live?" {
		t.Errorf("title: %s", c.Title)
	}
	if f := b.found(&store.Drop{ID: 1}); len(f) != 1 || f[0].Dir != to {
		t.Errorf("the drop doesn't know where its songs are: %+v", f)
	}

	if err := b.e.Undo(t.Context(), 1); !errors.Is(err, errLater) {
		t.Errorf("undoing the import under an edit: %v", err)
	}
	if err := b.e.Undo(t.Context(), did.Change); err != nil {
		t.Fatal(err)
	}
	b.want("library after undo", b.library(), append(slices.Clone(before), folder+"booklet.pdf", folder+"cover.jpg")...)
	if got := b.tags(before[0]); !sameTags(got, old) {
		t.Errorf("tags after undo: %+v", got)
	}
	b.inStep()
	if err := b.e.Undo(t.Context(), 1); err != nil { // now it's free again
		t.Errorf("undoing the import: %v", err)
	}
}

func TestEditJoinsAndLeavesAnAlbum(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2, 3))
	lone := b.single("loose.flac", 1, "Pier Lights", "Odile Marrow")
	if err := os.WriteFile(b.e.LibraryPath(folder+"cover.jpg"), picture(t, 90), 0o600); err != nil {
		t.Fatal(err)
	}

	b.edit(Retag{Songs: []string{lone}, Set: Fields{Album: new("Glasshouse Weather"), Year: new("2019"), Track: new(4)}})
	joined := folder + "04 - Pier Lights.flac"
	got := b.tags(joined)
	if got.Release != releaseID || got.ReleaseGroup != groupID || got.TrackTotal != 4 || got.Disc != 1 || got.ReleaseTrack != "" || !slices.Equal(got.AlbumArtistIDs, []string{artistID}) {
		t.Errorf("joined: %+v", got)
	}
	b.inStep()

	b.edit(Retag{Songs: []string{joined, folder + "03 - Paper Lantern.flac"}, Set: Fields{Single: true}})
	left := b.tags("Odile Marrow/Singles/Paper Lantern.flac")
	if left.Release != "" || left.ReleaseGroup != "" || left.Track != 0 || left.TrackTotal != 0 || left.Album != tags.Singles || left.Recording != recordingID(3) {
		t.Errorf("left: %+v", left)
	}
	b.want("library", b.library(), append(paths(".flac", 1, 2), folder+"cover.jpg", "Odile Marrow/Singles/Paper Lantern.flac", lone)...)
	b.inStep()

	// A new album made of a single gets a folder without empty brackets.
	b.edit(Retag{Songs: []string{lone}, Set: Fields{Album: new("Demos"), AlbumArtist: new("Various"), Year: new(""), Track: new(1)}})
	if got := b.tags("Various/Demos/01 - Pier Lights.flac"); got.AlbumArtistIDs != nil || got.Artist != "Odile Marrow" {
		t.Errorf("new album: %+v", got)
	}
	b.inStep()
}

func TestEditSwapsTracksAndCountsDiscs(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".mp3", 1, 2, 3, 4))
	ps := paths(".mp3", 1, 2, 3, 4)
	did := b.edit(
		Retag{Songs: ps[:1], Set: Fields{Track: new(2), Title: new(titles[1])}},
		Retag{Songs: ps[1:2], Set: Fields{Track: new(1), Title: new(titles[0])}},
	)
	b.want("same names", b.library(), ps...)
	if got := b.tags(ps[0]).Recording; got != recordingID(2) {
		t.Errorf("the files didn't trade places: %s", got)
	}
	b.inStep()
	if err := b.e.Undo(t.Context(), did.Change); err != nil {
		t.Fatal(err)
	}
	if got := b.tags(ps[0]).Recording; got != recordingID(1) {
		t.Errorf("undo didn't trade them back: %s", got)
	}

	b.edit(Retag{Songs: ps[3:], Set: Fields{Disc: new(2), Track: new(1)}})
	b.want("two discs", b.library(), folder+"1-01 - Tidewrack.mp3", folder+"1-02 - Slow Water.mp3", folder+"1-03 - Paper Lantern.mp3", folder+"2-01 - Last Ferry.mp3")
	b.inStep()
}

func TestEditRefuses(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2))
	ps := paths(".flac", 1, 2)
	for what, step := range map[string]Retag{
		"no title":    {Songs: ps, Set: Fields{Title: new("  ")}},
		"bad year":    {Songs: ps, Set: Fields{Year: new("99")}},
		"bad track":   {Songs: ps, Set: Fields{Track: new(-1)}},
		"not there":   {Songs: []string{"No/Such.flac"}, Set: Fields{Year: new("2000")}},
		"same name":   {Songs: ps[1:], Set: Fields{Title: new(titles[0]), Track: new(1)}},
		"same thing":  {Songs: ps, Set: Fields{Year: new("2019")}},
		"no songs":    {Set: Fields{Year: new("2000")}},
		"up and away": {Songs: []string{"../../etc/passwd"}, Set: Fields{Title: new("x")}},
	} {
		if _, err := b.e.Edit(t.Context(), []Retag{step}, false); !errors.Is(err, ErrAnswer) {
			t.Errorf("%s: %v", what, err)
		}
	}
	try, err := b.e.Edit(t.Context(), []Retag{{Songs: ps[1:], Set: Fields{Track: new(1)}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	b.want("notes", try.Notes, "“Glasshouse Weather (2019)” would have more than one track 1.")
	b.want("library", b.library(), ps...)
}

func TestEditNoticesForeignChanges(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1))
	p := paths(".flac", 1)
	set := b.tags(p[0])
	set.Title = "Changed elsewhere"
	if err := tags.Edit(b.e.LibraryPath(p[0]), "flac", set, tags.Picture{}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.e.Edit(t.Context(), []Retag{{Songs: p, Set: Fields{Year: new("2000")}}}, false); !errors.Is(err, errOutside) {
		t.Errorf("got %v", err)
	}
	if got := b.tags(p[0]); got.Title != "Changed elsewhere" || got.Year != "2019" {
		t.Errorf("the file was touched: %+v", got)
	}
	if left := tree(b.e.work()); len(left) > 0 {
		t.Errorf("left over: %v", left)
	}
}

func TestEditSurvivesAPowerCut(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]Fields{"same names": {Genre: new("Folk")}, "new names": {Year: new("2020")}} {
		for stop := range 5 {
			t.Run(fmt.Sprint(name, " after ", stop), func(t *testing.T) {
				b := newBench(t)
				b.drop(b.rip("one", ".flac", 1, 2))
				b.e.beforeMove = func(n int) {
					if n == stop {
						panic("power cut")
					}
				}
				func() {
					defer func() {
						if recover() == nil {
							t.Error("the crash didn't happen")
						}
					}()
					_, _ = b.e.Edit(context.Background(), []Retag{{Songs: paths(".flac", 1, 2), Set: set}}, false)
				}()
				_ = b.e.DB.Close()
				b.start(fakeMusicBrainz(t))
				if err := b.e.Recover(t.Context()); err != nil {
					t.Fatal(err)
				}
				b.inStep()
				for _, p := range b.library() {
					if got := b.tags(p); set.Genre != nil && got.Genre != "Folk" || set.Year != nil && got.Year != "2020" {
						t.Errorf("%s: %+v", p, got)
					}
				}
				if n := len(b.library()); n != 2 {
					t.Errorf("%d files", n)
				}
			})
		}
	}
}

func TestCoverChangesAndComesBack(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2))
	lone := b.single("loose.flac", 1, "Pier Lights", "Odile Marrow")
	if err := b.e.lookForCovers(t.Context()); err != nil {
		t.Fatal(err)
	}
	covered := func(want bool) {
		t.Helper()
		all, err := b.e.Songs(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range all {
			if s.Cover == nil || *s.Cover != want {
				t.Errorf("%s: cover %v, want %v", s.Path, s.Cover, want)
			}
		}
	}
	covered(false)
	bare := b.library()

	songs := append(paths(".flac", 1), lone) // the rest of the album comes along
	first, err := b.e.SetCover(t.Context(), songs, picture(t, 40))
	if err != nil || first.Songs != 3 {
		t.Fatalf("%+v %v", first, err)
	}
	covered(true)
	b.want("no old cover, nothing in the attic", b.attic())
	one := tags.Cover(b.e.LibraryPath(lone))

	second, err := b.e.SetCover(t.Context(), songs, picture(t, 200))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(b.attic()); n != 1 { // all three are the same picture
		t.Errorf("attic: %v", b.attic())
	}
	if two := tags.Cover(b.e.LibraryPath(lone)); bytes.Equal(one, two) || len(two) == 0 {
		t.Error("the cover is still the old one")
	}
	b.inStep()
	old, err := b.e.DB.Attic(t.Context())
	if err != nil || len(old) != 1 {
		t.Fatalf("%v %v", old, err)
	}
	if _, err := b.e.Restore(t.Context(), []string{old[0].Path}); !errors.Is(err, ErrAnswer) {
		t.Errorf("a cover isn't a song: %v", err)
	}

	if err := b.e.Undo(t.Context(), first.Change); !errors.Is(err, errLater) {
		t.Errorf("undo out of order: %v", err)
	}
	if err := b.e.Undo(t.Context(), second.Change); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(b.e.LibraryPath(folder + "cover.jpg")); err != nil || !bytes.Equal(got, one) || !bytes.Equal(tags.Cover(b.e.LibraryPath(lone)), one) {
		t.Errorf("the first cover isn't back: %v", err)
	}
	if err := b.e.Undo(t.Context(), first.Change); err != nil {
		t.Fatal(err)
	}
	covered(false)
	b.want("library", b.library(), bare...)

	if _, err := b.e.SetCover(t.Context(), songs, []byte("not a picture")); !errors.Is(err, ErrAnswer) {
		t.Errorf("no picture: %v", err)
	}
}

func TestMergedAlbumsKeepBothCovers(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2))
	ps := paths(".flac", 1, 2)
	b.edit(Retag{Songs: ps[1:], Set: Fields{Album: new("Glasshouse")}})
	other := "Odile Marrow/Glasshouse (2019)/"
	for dir, shade := range map[string]uint8{folder: 20, other: 220} {
		if err := os.WriteFile(b.e.LibraryPath(dir+"cover.jpg"), picture(t, shade), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	did := b.edit(Retag{Songs: []string{other + "02 - Slow Water.flac"}, Set: Fields{Album: new("Glasshouse Weather")}})
	b.want("library", b.library(), append(slices.Clone(ps), folder+"cover.jpg")...)
	if len(b.attic()) != 1 {
		t.Errorf("attic: %v", b.attic())
	}
	if err := b.e.Undo(t.Context(), did.Change); err != nil {
		t.Fatal(err)
	}
	b.want("undone", b.library(), other+"02 - Slow Water.flac", other+"cover.jpg", ps[0], folder+"cover.jpg")
	if got, _ := os.ReadFile(b.e.LibraryPath(other + "cover.jpg")); !bytes.Equal(got, picture(t, 220)) {
		t.Error("the wrong cover came back")
	}
	b.want("attic", b.attic())
}

func TestLink(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2, 3))
	ps := paths(".flac", 1, 2, 3)
	b.edit(Retag{Songs: ps, Set: Fields{Album: new("Wrong"), Title: new("Wrong"), Genre: new("Folk")}})
	var songs []string
	for n := range 3 {
		songs = append(songs, fmt.Sprintf("Odile Marrow/Wrong (2019)/%02d - Wrong.flac", n+1))
	}
	link := "https://musicbrainz.org/release/" + releaseID
	l, err := b.e.Link(t.Context(), songs, link)
	if err != nil {
		t.Fatal(err)
	}
	b.want("missing", l.Missing, "Last Ferry")
	if len(l.Songs) != 3 || l.Songs[1].Tags == nil || l.Songs[1].Tags.Title != titles[1] || l.Title != "Glasshouse Weather" || l.Year != "2019" {
		t.Fatalf("%+v", l)
	}
	if _, err := b.e.UseLink(t.Context(), songs, link, songs[:2]); err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library(), append(paths(".flac", 1, 2), songs[2])...)
	if got := b.tags(ps[0]); got.Genre != "Folk" || got.ReleaseTrack == "" {
		t.Errorf("tags: %+v", got)
	}
	b.inStep()

	recording := "https://musicbrainz.org/recording/" + recordingID(3)
	if _, err := b.e.UseLink(t.Context(), songs[2:], recording, songs[2:]); err != nil {
		t.Fatal(err)
	}
	if got := b.tags("Odile Marrow/Wrong (2019)/03 - Paper Lantern.flac"); got.Album != "Wrong" || got.Track != 3 || got.Recording != recordingID(3) {
		t.Errorf("a recording took the song off its album: %+v", got)
	}
	for what, try := range map[string]func() error{
		"no link":   func() error { _, err := b.e.Link(t.Context(), ps[:1], "https://example.com"); return err },
		"two songs": func() error { _, err := b.e.Link(t.Context(), ps[:2], recording); return err },
		"no songs":  func() error { _, err := b.e.Link(t.Context(), nil, link); return err },
		"gone":      func() error { _, err := b.e.Link(t.Context(), songs[:1], link); return err },
	} {
		if err := try(); !errors.Is(err, ErrAnswer) {
			t.Errorf("%s: %v", what, err)
		}
	}
	b.inStep()
}
