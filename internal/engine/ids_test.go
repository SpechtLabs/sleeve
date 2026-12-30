package engine

import (
	"errors"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/tags"
)

func (b *bench) identity(rel string) string {
	b.Helper()
	return b.tags(rel).Identity()
}

func TestASongKeepsItsIdentity(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2))
	was := b.tags(paths(".flac", 1)[0])
	if was.ReleaseTrack == "" || was.ID != "" {
		t.Fatalf("a song of a known release needs no ID: %+v", was)
	}

	out := b.edit(Retag{Songs: paths(".flac", 1), Set: Fields{Title: new("Tideline"), Single: true}})
	now := b.tags(out.Paths[0][1])
	if now.ReleaseTrack != "" || now.ID != was.ReleaseTrack {
		t.Errorf("off its album: %+v", now)
	}
	b.edit(Retag{Songs: []string{out.Paths[0][1]}, Set: Fields{Artist: new("Ines Vale"), AlbumArtist: new("Ines Vale")}})
	if got := b.identity("Ines Vale/Singles/Tideline.flac"); got != was.ReleaseTrack {
		t.Errorf("after another name: %q", got)
	}
	b.inStep()

	for _, change := range []int64{out.Change + 1, out.Change} {
		if err := b.e.Undo(t.Context(), change); err != nil {
			t.Fatal(err)
		}
	}
	if got := b.tags(paths(".flac", 1)[0]); !sameTags(got, was) {
		t.Errorf("after undo:\n got %+v\nwant %+v", got, was)
	}
	b.inStep()
}

func TestNewSinglesGetAnID(t *testing.T) {
	b := newBench(t)
	a, c := b.single("a.flac", 1, "Salt Road", "Ines Vale"), b.single("c.flac", 2, "Low Sun", "Tomas Reed")
	x, y := b.tags(a), b.tags(c)
	if x.ID == "" || y.ID == "" || x.ID == y.ID {
		t.Errorf("IDs: %q and %q", x.ID, y.ID)
	}
	b.inStep()
}

func TestABetterCopyTakesOverTheIdentity(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("lossy", ".mp3", 1, 2, 3, 4))
	const id = "MYOWNID"
	b.stamp(paths(".mp3", 1)[0], id)
	b.drop(b.rip("lossless", ".flac", 1, 2, 3, 4))
	if got := b.tags(paths(".flac", 1)[0]); got.ID != id {
		t.Errorf("ID: %q", got.ID)
	}
	if got := b.tags(paths(".flac", 2)[0]); got.ID != "" {
		t.Errorf("an ID that nobody needs: %q", got.ID)
	}
	b.inStep()
}

func TestABetterSingleTakesOverTheID(t *testing.T) {
	b := newBench(t)
	names := &Answer{Action: "tags", Title: "Salt Road", Artist: "Ines Vale"}
	add := func(name string, extra ...string) {
		b.drop(b.song(name, 0, 21, "Salt Road", "Ines Vale", "", extra...))
		for _, q := range b.questions() {
			if err := b.e.Answer(b.Context(), q.ID, names); err != nil {
				t.Fatal(err)
			}
		}
	}
	add("a.mp3", "-b:a", "128k")
	id := b.identity("Ines Vale/Singles/Salt Road.mp3")
	add("a.flac")
	b.want("library", b.library(), "Ines Vale/Singles/Salt Road.flac")
	if got := b.identity("Ines Vale/Singles/Salt Road.flac"); id == "" || got != id {
		t.Errorf("the ID was %q and is %q", id, got)
	}
	b.inStep()
}

// stamp gives a song an ID, or takes it away, as if another version of sleeve
// had written the file.
func (b *bench) stamp(rel, id string) {
	b.Helper()
	p, s := b.e.LibraryPath(rel), b.tags(rel)
	f, _, err := audio.Probe(b.Context(), p)
	if err != nil {
		b.Fatal(err)
	}
	s.ID = id
	if err := tags.Edit(p, f.Codec, s, tags.Picture{}); err != nil {
		b.Fatal(err)
	}
	if _, err := b.e.Scan(b.Context(), func(int, int) {}); err != nil {
		b.Fatal(err)
	}
}

func TestGiveIDs(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("one", ".flac", 1, 2))
	song := b.single("a.flac", 1, "Salt Road", "Ines Vale")
	b.stamp(song, "")
	out := b.edit(Retag{Songs: []string{song}, Set: Fields{Title: new("Salt Roads")}})
	b.stamp(out.Paths[0][1], "") // an edit from before there were IDs
	before := b.library()

	n, err := b.e.GiveIDs(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("%d songs, %v", n, err)
	}
	id := b.identity(out.Paths[0][1])
	if id == "" {
		t.Error("the song has no ID")
	}
	b.want("library", b.library(), before...)
	b.inStep()
	if n, err := b.e.GiveIDs(t.Context()); n != 0 || err != nil {
		t.Errorf("a second time: %d songs, %v", n, err)
	}

	all, err := b.e.DB.History(t.Context(), 0, 10)
	if err != nil || all[0].Kind != KindNumbered || CanUndo(all[0]) {
		t.Fatalf("history: %+v, %v", all, err)
	}
	if err := b.e.Undo(t.Context(), all[0].ID); !errors.Is(err, errNoUndo) {
		t.Errorf("undoing it: %v", err)
	}
	if err := b.e.Undo(t.Context(), out.Change); err != nil { // the ID that came later isn't in the way
		t.Fatal(err)
	}
	if got := b.tags(song); got.ID != id || got.Title != "Salt Road" {
		t.Errorf("after undo: %+v", got)
	}
	b.inStep()
}

func TestGiveIDsLeavesForeignFilesAlone(t *testing.T) {
	b := newBench(t)
	song := b.single("a.flac", 1, "Salt Road", "Ines Vale")
	b.stamp(song, "")
	s := b.tags(song)
	s.Title = "Something else"
	if err := tags.Edit(b.e.LibraryPath(song), "flac", s, tags.Picture{}); err != nil {
		t.Fatal(err)
	}
	was, err := os.ReadFile(b.e.LibraryPath(song))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.e.GiveIDs(t.Context()); !errors.Is(err, errOutside) || !strings.Contains(err.Error(), path.Base(song)) {
		t.Errorf("error: %v", err)
	}
	if now, err := os.ReadFile(b.e.LibraryPath(song)); err != nil || string(now) != string(was) {
		t.Errorf("the file changed, %v", err)
	}
}
