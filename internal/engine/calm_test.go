package engine

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/store"
)

// top moves the files of a folder to the top of a drop, which is how the
// browser sends them: the folder's name is only the name of the drop.
func (b *bench) top(name string) {
	b.Helper()
	d := &store.Drop{Name: name, Origin: "browser", State: store.DropReceiving, Others: map[string]int{}}
	if err := b.e.DB.AddDrop(b.Context(), d); err != nil {
		b.Fatal(err)
	}
	if err := os.Rename(filepath.Join(b.src, name), b.e.DropDir(d.ID)); err != nil {
		b.Fatal(err)
	}
	if err := b.e.Process(b.Context(), d); err != nil || d.State != store.DropDone {
		b.Fatalf("the drop is %s: %s, %v", d.State, d.Message, err)
	}
}

func TestTheNameOfTheDropFindsTheAlbum(t *testing.T) {
	for _, name := range []string{"Glasshouse Weather-Odile Marrow", "Odile Marrow - Glasshouse Weather (2019)"} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			for n := 1; n <= songs4; n++ {
				b.song(name+"/0"+string(rune('0'+n))+" "+titles[n-1]+".mp3", n, seconds(n), "", "", "")
			}
			b.top(name)
			b.want("library", b.library(), paths(".mp3", 1, 2, 3, 4)...)
			if n := len(b.questions()); n != 0 {
				t.Errorf("%d questions", n)
			}
		})
	}
}

func TestANameThatIsNoAlbumChangesNothing(t *testing.T) {
	b := newBench(t)
	for n, title := range []string{"One Thing", "Another", "Third"} {
		b.song("lena-songs/0"+string(rune('1'+n))+" "+title+".mp3", n+1, 12+n, "", "", "")
	}
	b.top("lena-songs")
	if n := len(b.questions()); n != 3 || len(b.library()) != 0 {
		t.Errorf("%d questions, library %v", n, b.library())
	}
}

// asksAcoustID gives the engine an AcoustID that answers every lookup alike.
func (b *bench) asksAcoustID(results string) {
	b.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status": "ok", "results": [`+results+`]}`)
	}))
	b.Cleanup(srv.Close)
	b.e.AcoustID = acoustid.New(b.e.DB, "app", "", acoustid.WithBase(srv.URL+"/"))
}

func TestCompleteTagsAreEnough(t *testing.T) {
	for name, c := range map[string]struct {
		titles []string
		artist string
		heard  string // what AcoustID answers
		noKey  bool   // AcoustID can't be asked
		skip   int    // leaves out this track number
		want   int    // songs in the library
	}{
		"complete":       {titles: []string{"Low Tide", "Night Bus", "Rain Check"}, artist: "Wren Okafor", want: 3},
		"a gap":          {titles: []string{"Low Tide", "Night Bus", "Rain Check"}, artist: "Wren Okafor", skip: 2},
		"no real titles": {titles: []string{"Track 01", "Track 02", "Track 03"}, artist: "Wren Okafor"},
		"nobody":         {titles: []string{"Low Tide", "Night Bus", "Rain Check"}, artist: "<Unknown>"},
		"AcoustID knows the songs": {
			titles: []string{"Low Tide", "Night Bus", "Rain Check"}, artist: "Wren Okafor",
			heard: `{"score": 0.97, "recordings": [{"id": "r", "title": "Low Tide", "artists": [{"name": "Wren Okafor"}], "duration": 200}]}`,
		},
		"nobody to ask": {titles: []string{"Low Tide", "Night Bus", "Rain Check"}, artist: "Wren Okafor", noKey: true},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			if !c.noKey {
				b.asksAcoustID(c.heard)
			}
			for i, title := range c.titles {
				n := i + 1
				if c.skip > 0 && n >= c.skip {
					n++
				}
				b.song("demo/"+title+".mp3", n, 12+i, title, c.artist, "Kitchen Tapes")
			}
			b.drop(filepath.Join(b.src, "demo"))
			if got := len(b.library()); got != c.want {
				t.Errorf("library: %v", b.library())
			}
			if got := len(b.questions()) == 0; got != (c.want > 0) {
				t.Errorf("%d questions", len(b.questions()))
			}
			if c.want == 0 {
				return
			}
			b.want("library", b.library(), "Wren Okafor/Kitchen Tapes/01 - Low Tide.mp3", "Wren Okafor/Kitchen Tapes/02 - Night Bus.mp3", "Wren Okafor/Kitchen Tapes/03 - Rain Check.mp3")
			changes, err := b.e.DB.History(t.Context(), 0, 1)
			if err != nil {
				t.Fatal(err)
			}
			if err := b.e.Undo(t.Context(), changes[0].ID); err != nil || len(b.library()) != 0 {
				t.Errorf("undo: %v, library %v", err, b.library())
			}
		})
	}
}

func TestWMAKeepsItsSound(t *testing.T) {
	b := newBench(t)
	b.drop(b.song("Wren Okafor - Low Tide.wma", 5, 14, "", "", ""))
	qs := b.questions()
	if len(qs) != 1 {
		t.Fatalf("%d questions", len(qs))
	}
	if err := b.e.Answer(t.Context(), qs[0].ID, &Answer{Action: "tags", Artist: "Wren Okafor", Title: "Low Tide"}); err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library(), "Wren Okafor/Singles/Low Tide.wma")
	if n, err := b.e.GiveIDs(t.Context()); n != 0 || err != nil {
		t.Errorf("WMA has no place for an ID, but %d got one, %v", n, err)
	}
}

func TestCheckTheInboxAgain(t *testing.T) {
	b := newBench(t)
	b.song("pile/Some Band - Night Bus.mp3", 9, 15, "", "", "")
	b.song("pile/Other Band - Rain Check.mp3", 8, 16, "", "", "")
	d := b.drop(filepath.Join(b.src, "pile"))
	before := b.questions()
	if len(before) != 2 {
		t.Fatalf("%d questions", len(before))
	}
	if err := b.e.Answer(t.Context(), before[0].ID, &Answer{Action: "discard"}); err != nil {
		t.Fatal(err)
	}
	if n, err := b.e.Again(t.Context()); n != 1 || err != nil {
		t.Fatalf("again: %d files, %v", n, err)
	}
	if n := len(b.questions()); n != 0 {
		t.Errorf("%d questions while it checks", n)
	}
	if err := b.e.Pending(t.Context()); err != nil {
		t.Fatal(err)
	}
	after := b.questions()
	if len(after) != 1 || after[0].Title != before[1].Title || after[0].ID == before[1].ID {
		t.Fatalf("questions: %+v", after)
	}
	if n := b.count(d); n[store.FileAttic] != 1 || n[store.FileAsked] != 1 {
		t.Errorf("files: %v", n)
	}
	if n, err := b.e.Again(t.Context()); n != 1 || err != nil {
		t.Errorf("a second time: %d files, %v", n, err)
	}
}

func TestCheckAgainKeepsWhatIsDone(t *testing.T) {
	b := newBench(t)
	b.rip("mixed/album", ".mp3", 1, 2, 3, 4)
	b.song("mixed/Some Band - Night Bus.mp3", 0, 25, "", "", "")
	d := b.drop(filepath.Join(b.src, "mixed"))
	want := b.library()
	if len(want) != songs4 || len(b.questions()) != 1 {
		t.Fatalf("library %v, %d questions", want, len(b.questions()))
	}
	if n, err := b.e.Again(t.Context()); n != 1 || err != nil {
		t.Fatalf("again: %d files, %v", n, err)
	}
	if err := b.e.Pending(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library(), want...)
	if n := b.count(d); n[store.FileShelved] != songs4 || n[store.FileAsked] != 1 {
		t.Errorf("files: %v", n)
	}
}

func TestCheckAgainLeavesARunningDropAlone(t *testing.T) {
	b := newBench(t)
	d := b.drop(b.song("Some Band - Night Bus.mp3", 9, 15, "", "", ""))
	d.State = store.DropWorking
	if err := b.e.DB.SetDrop(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if n, err := b.e.Again(t.Context()); n != 0 || err != nil || len(b.questions()) != 1 {
		t.Errorf("again: %d files, %v, %d questions", n, err, len(b.questions()))
	}
}

func TestATakenAlbumNameAsks(t *testing.T) {
	b := newBench(t)
	b.asksAcoustID("")
	for i, title := range []string{"Low Tide", "Night Bus", "Rain Check"} {
		b.song("one/"+title+".mp3", i+1, 12+i, title, "Wren Okafor", "Kitchen Tapes")
	}
	for i, title := range []string{"Slow Water", "Paper Boat", "Last Train"} {
		b.song("two/"+title+".mp3", i+1, 22+i, title, "Wren Okafor", "Kitchen Tapes")
	}
	b.drop(filepath.Join(b.src, "one"))
	want := b.library()
	b.drop(filepath.Join(b.src, "two"))
	b.want("library", b.library(), want...)
	qs := b.questions()
	if len(want) != 3 || len(qs) != 1 || qs[0].Why != "no-candidate" {
		t.Fatalf("library %v, questions %+v", want, qs)
	}
	if err := b.e.Answer(t.Context(), qs[0].ID, &Answer{Action: "tags", Artist: "Wren Okafor", Album: "Kitchen Tapes II"}); err != nil {
		t.Fatal(err)
	}
	if n := len(b.library()); n != 6 {
		t.Errorf("library: %v", b.library())
	}
}

func TestUntouched(t *testing.T) {
	dir := t.TempDir()
	a, c := filepath.Join(dir, "a.mp3"), filepath.Join(dir, "b.mp3")
	for p, s := range map[string]string{a: "ID3\x03\x00\x00\x00\x00\x00\x02xxmusic", c: "music"} {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !untouched("mp3", a, c) || untouched("flac", a, c) || untouched("mp3", a, filepath.Join(dir, "missing")) {
		t.Error("only MP3 files with the same music count")
	}
}
