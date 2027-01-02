package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
)

// told remembers what the media server hears.
type told []string

func (t *told) Changed(_ context.Context, dirs []string) { *t = append(*t, dirs...) }

// withBooks gives audiobooks their own folder.
func (b *bench) withBooks() *told {
	b.Helper()
	b.e.cfg.Books = filepath.Join(b.root, "Books")
	if err := b.e.prepareBooks(); err != nil {
		b.Fatal(err)
	}
	t := &told{}
	b.e.Notify = t
	return t
}

func (b *bench) books() []string { return tree(filepath.Join(b.root, "Books")) }

// chapter renders something like speech: hums and hisses with pauses. The
// number makes it differ from the others.
func (b *bench) chapter(name string, n, length int, tags ...string) string {
	b.Helper()
	p := filepath.Join(b.src, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		b.Fatal(err)
	}
	voice := fmt.Sprintf("aevalsrc='if(lt(mod(t\\,0.6)\\,0.3)\\,if(lt(mod(t\\,0.3)\\,0.17)\\,0.5*sin(2*PI*t*%d)\\,0.3*(random(0)-0.5))\\,0)':s=16000:d=%d", 120+10*n, length)
	args := []string{"-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", voice, "-b:a", "32k"}
	for _, t := range tags {
		args = append(args, "-metadata", t)
	}
	if out, err := exec.Command("ffmpeg", append(args, p)...).CombinedOutput(); err != nil {
		b.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	return p
}

func (b *bench) bytes(p string) string {
	b.Helper()
	x, err := os.ReadFile(p)
	if err != nil {
		b.Fatal(err)
	}
	return string(x)
}

func (b *bench) last() *store.Change {
	b.Helper()
	cs, err := b.e.DB.History(b.Context(), 0, 1)
	if err != nil || len(cs) == 0 {
		b.Fatalf("no history: %v", err)
	}
	return cs[0]
}

func (b *bench) labeledBook() string {
	b.Helper()
	for n := 1; n <= 2; n++ {
		b.chapter(fmt.Sprintf("tide/%d Chapter.mp3", n), n, 260, "genre=Audiobook", "album=The Low Tide: A Novel", "artist=Wren Okafor", fmt.Sprintf("title=Chapter %d", n))
	}
	if err := os.WriteFile(filepath.Join(b.src, "tide", "Folder.jpg"), []byte("a picture"), 0o600); err != nil {
		b.Fatal(err)
	}
	return filepath.Join(b.src, "tide")
}

func TestALabeledAudiobookGoesToTheBooks(t *testing.T) {
	b := newBench(t)
	heard := b.withBooks()
	src := b.labeledBook()
	d := b.drop(src)
	const dir = "Wren Okafor/The Low Tide - A Novel/"
	all := []string{dir + "1 Chapter.mp3", dir + "2 Chapter.mp3", dir + "Folder.jpg"}
	b.want("books", b.books(), all...)
	b.want("library", b.library())
	b.want("attic", b.attic())
	if b.bytes(filepath.Join(src, "1 Chapter.mp3")) != b.bytes(b.e.BookPath(all[0])) {
		t.Error("the file isn't the same any more")
	}
	if n := b.count(d); n[store.FileBook] != 2 || len(b.questions()) != 0 {
		t.Errorf("files %v, %d questions", n, len(b.questions()))
	}
	c := b.last()
	if c.Kind != KindBook || c.Books != 2 || c.Title != "Wren Okafor - The Low Tide: A Novel" || !strings.Contains(c.Evidence[0], "Audiobook") || !CanUndo(c) {
		t.Errorf("%+v", c)
	}
	b.want("the media server hears of", *heard, "../Books/"+strings.TrimSuffix(dir, "/"))

	// Undo asks about it, and "Check all again" doesn't move it a second time.
	if err := b.e.Undo(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	b.want("books after undo", b.books())
	if es, err := os.ReadDir(b.e.cfg.Books); err != nil || len(es) != 0 {
		t.Errorf("empty folders stayed: %v, %v", es, err)
	}
	if qs := b.questions(); len(qs) != 1 || !strings.Contains(string(qs[0].Body), `"book":`) {
		t.Fatalf("%d questions", len(qs))
	}
	if err := b.e.Undo(t.Context(), c.ID); !errors.Is(err, errNoUndo) {
		t.Errorf("undone twice: %v", err)
	}
	if _, err := b.e.Again(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := b.e.Pending(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.want("books after another check", b.books())
	qs := b.questions()
	if len(qs) != 1 {
		t.Fatalf("%d questions", len(qs))
	}
	if err := b.e.Answer(t.Context(), qs[0].ID, &Answer{Action: "book"}); err != nil {
		t.Fatal(err)
	}
	b.want("books after the answer", b.books(), all...)
	b.want("attic after the answer", b.attic())
}

func TestTheSameAudiobookTwice(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	src := b.labeledBook()
	b.drop(src)
	before := b.books()
	// The folder may have another name by now.
	if err := os.Rename(b.e.BookPath("Wren Okafor"), b.e.BookPath("Okafor")); err != nil {
		t.Fatal(err)
	}
	d := b.drop(src)
	if n := b.count(d); n[store.FileKnown] != 2 || len(b.books()) != len(before) || len(b.questions()) != 0 {
		t.Errorf("files %v, books %v", n, b.books())
	}
	if c := b.last(); !slices.Contains(c.Evidence, "Files of the drop that aren't music") {
		t.Errorf("the picture went to %q", c.Evidence)
	}

	// The same names with other recordings get a folder of their own.
	b.chapter("tide/1 Chapter.mp3", 7, 160, "genre=Audiobook", "album=The Low Tide: A Novel", "artist=okafor")
	b.chapter("tide/2 Chapter.mp3", 8, 160, "genre=Audiobook", "album=The Low Tide: A Novel", "artist=okafor")
	b.drop(src)
	if got := b.books(); !slices.Contains(got, "Okafor/The Low Tide - A Novel (2)/1 Chapter.mp3") || len(got) != 6 {
		t.Errorf("books %v", got)
	}
}

func TestAnAudiobookWithoutALabelIsHeard(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	for n := 1; n <= 4; n++ {
		b.chapter(fmt.Sprintf("night/Night Ferry/CD %d/0%d Track.mp3", (n+1)/2, n), n, 310)
	}
	b.drop(filepath.Join(b.src, "night"))
	b.want("books", b.books(), "Night Ferry/CD 1/01 Track.mp3", "Night Ferry/CD 1/02 Track.mp3", "Night Ferry/CD 2/03 Track.mp3", "Night Ferry/CD 2/04 Track.mp3")
	if c := b.last(); c.Kind != KindBook || !strings.HasSuffix(c.Evidence[0], "sounds like talking") {
		t.Errorf("%s: %q", c.Kind, c.Evidence)
	}
}

func TestOneLongFileIsHeardToo(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	b.drop(b.chapter("Night Ferry.mp3", 1, 1250))
	b.want("books", b.books(), "Night Ferry/Night Ferry.mp3")
}

func TestLooseChaptersAreOneBook(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	for n, name := range []string{"In the Pond", "The Goldfish", "What Now"} {
		b.chapter("Night Ferry/"+name+".mp3", n+1, 420)
	}
	b.chapter("Slipway/CD 2/Some Chapter.mp3", 4, 1250)
	b.top("Night Ferry")
	b.top("Slipway")
	b.want("books", b.books(), "Night Ferry/In the Pond.mp3", "Night Ferry/The Goldfish.mp3", "Night Ferry/What Now.mp3", "Slipway/CD 2/Some Chapter.mp3")

	// A song among them, and it's a pile like any other.
	for n, name := range []string{"Low", "Tide"} {
		b.chapter("pile/"+name+".mp3", n+5, 700)
	}
	b.song("pile/Greenhouse.mp3", 1, 200, "", "", "")
	b.top("pile")
	if qs := b.questions(); len(b.books()) != 4 || len(qs) != 3 {
		t.Errorf("books %v, %d questions", b.books(), len(qs))
	}
}

func TestBooksWithoutAFolderAreApart(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	b.chapter("Pile of 5 files/Night Ferry - Wren Okafor.mp3", 1, 1250)
	b.chapter("Pile of 5 files/The Low Tide.mp3", 2, 1250)
	b.chapter("Pile of 5 files/Slipway Part 1.mp3", 3, 700)
	b.chapter("Pile of 5 files/Slipway Part 2.mp3", 4, 700)
	b.chapter("Pile of 5 files/A Hoax.mp3", 5, 60)
	b.drop(filepath.Join(b.src, "Pile of 5 files")) // as the browser calls it
	b.want("books", b.books(), "Night Ferry - Wren Okafor/Night Ferry - Wren Okafor.mp3", "Slipway/Slipway Part 1.mp3", "Slipway/Slipway Part 2.mp3", "The Low Tide/The Low Tide.mp3")

	// The answer names the folder the same way.
	qs := b.questions()
	if len(qs) != 1 {
		t.Fatalf("%d questions", len(qs))
	}
	if err := b.e.Answer(t.Context(), qs[0].ID, &Answer{Action: "book"}); err != nil {
		t.Fatal(err)
	}
	if got := b.books(); !slices.Contains(got, "A Hoax/A Hoax.mp3") {
		t.Errorf("books %v", got)
	}
}

func TestABookThatsGoneCantBeTakenBack(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	b.drop(b.labeledBook())
	c := b.last()
	if err := os.Remove(b.e.BookPath(c.Dir + "/2 Chapter.mp3")); err != nil {
		t.Fatal(err)
	}
	if err := b.e.Undo(t.Context(), c.ID); !errors.Is(err, errGone) {
		t.Errorf("undone: %v", err)
	}
	if n := len(b.books()); n != 2 {
		t.Errorf("%d files", n)
	}
}

func TestTheFolderIsSpelledAsBefore(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	// What a Synology puts next to files isn't a copy of them.
	for _, dir := range []string{"wren okafor", "wren okafor/@eaDir"} {
		if err := os.MkdirAll(b.e.BookPath(dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	src := b.labeledBook()
	if err := os.WriteFile(b.e.BookPath("wren okafor/@eaDir/1 Chapter.mp3"), []byte(b.bytes(filepath.Join(src, "1 Chapter.mp3"))), 0o600); err != nil {
		t.Fatal(err)
	}
	b.drop(src)
	if c := b.last(); c.Dir != "wren okafor/The Low Tide - A Novel" || c.Books != 2 {
		t.Errorf("%d files in %s", c.Books, c.Dir)
	}
}

func TestPicturesStayWithTheirMusic(t *testing.T) {
	b := newBench(t)
	src := b.labeledBook()
	own := &music.File{Path: "1 Chapter.mp3", Disk: filepath.Join(src, "1 Chapter.mp3")}
	if got := bookPictures(src, []*music.File{own}); len(got) != 0 {
		t.Errorf("chapter 2 is no part of it, but it took %v", got)
	}
	two := &music.File{Path: "2 Chapter.mp3", Disk: filepath.Join(src, "2 Chapter.mp3")}
	if got := bookPictures(src, []*music.File{own, two}); len(got) != 1 {
		t.Errorf("pictures %v", got)
	}
	if got := bookPictures(filepath.Join(src, "other"), []*music.File{own, two}); len(got) != 0 {
		t.Errorf("it took %v from outside the drop", got)
	}
	if got := picturesIn(filepath.Join(src, "nowhere"), nil); got != nil {
		t.Errorf("pictures %v", got)
	}
}

func TestADamagedBookIsAQuestion(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	src := b.labeledBook()
	p := filepath.Join(src, "2 Chapter.mp3")
	x := []byte(b.bytes(p))
	copy(x[len(x)/2:], make([]byte, 200_000)) // a hole
	if err := os.WriteFile(p, x, 0o600); err != nil {
		t.Fatal(err)
	}
	b.drop(src)
	qs := b.questions()
	if len(b.books()) != 0 || len(qs) != 1 || !strings.Contains(string(qs[0].Body), `"book":`) {
		t.Errorf("books %v, %d questions", b.books(), len(qs))
	}
}

func TestMusicStaysMusic(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	b.drop(b.rip("album", ".mp3", 1, 2, 3, 4))
	for n := 1; n <= 3; n++ {
		b.song(fmt.Sprintf("unknown/0%d Long.mp3", n), n, 410, "", "", "")
	}
	b.drop(filepath.Join(b.src, "unknown"))
	b.want("library", b.library(), paths(".mp3", 1, 2, 3, 4)...)
	b.want("books", b.books())
	for _, q := range b.questions() {
		if strings.Contains(string(q.Body), `"book":`) {
			t.Errorf("%s: %s", q.Title, q.Body)
		}
	}
}

func TestWithoutAFolderForBooksNothingChanges(t *testing.T) {
	b := newBench(t)
	d := b.drop(b.labeledBook())
	qs := b.questions()
	if len(qs) != 1 || b.count(d)[store.FileAsked] != 2 {
		t.Fatalf("%d questions, files %v", len(qs), b.count(d))
	}
	if err := b.e.Answer(t.Context(), qs[0].ID, &Answer{Action: "book"}); !errors.Is(err, ErrAnswer) {
		t.Errorf("answered: %v", err)
	}
	if n := b.count(d)[store.FileAsked]; n != 2 {
		t.Errorf("%d files still wait", n)
	}
}

func TestACrashWhileABookMoves(t *testing.T) {
	for stop := range 3 {
		t.Run(fmt.Sprint("after ", stop), func(t *testing.T) {
			b := newBench(t)
			b.withBooks()
			src := b.labeledBook()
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
				b.drop(src)
			}()
			_ = b.e.DB.Close()
			b.start(fakeMusicBrainz(t))
			b.withBooks()
			if err := b.e.Recover(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := b.e.Pending(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := b.books(); len(got) != 3 {
				t.Errorf("books %v", got)
			}
			if n := len(b.questions()); n != 0 {
				t.Errorf("%d questions", n)
			}
		})
	}
}

func TestBooksMayNotBeInsideTheLibrary(t *testing.T) {
	b := newBench(t)
	for _, dir := range []string{"Music", "Music/Books", ".", ".sleeve/books"} {
		b.e.cfg.Books = filepath.Join(b.root, dir)
		if err := b.e.prepareBooks(); err == nil {
			t.Errorf("%s was accepted", dir)
		}
	}
}

func TestWhatSpeaksForABook(t *testing.T) {
	b := newBench(t)
	b.withBooks()
	f, err := b.e.checkOne(t.Context(), &store.File{Path: "talk.mp3", Disk: b.chapter("talk.mp3", 1, 1300)})
	if err != nil {
		t.Fatal(err)
	}
	drama := &musicbrainz.Release{ReleaseGroup: musicbrainz.ReleaseGroup{SecondaryTypes: []string{"Audio drama"}}}
	g := &match.Group{Units: [][]*music.File{{f}}}
	delivered := *f
	delivered.Tags.Delivered = true
	for name, c := range map[string]struct {
		x         match.Decision
		sure, why bool
	}{
		"MusicBrainz calls it a book":  {match.Decision{Kind: match.Album, Candidate: &match.Candidate{Release: drama}}, true, true},
		"MusicBrainz calls it music":   {match.Decision{Kind: match.Album, Candidate: &match.Candidate{Release: &musicbrainz.Release{}}}, false, false},
		"a book is close":              {match.Decision{Kind: match.Ask, Why: match.WhyUncertain, Candidates: []*match.Candidate{{Release: drama}}}, true, true},
		"music is close":               {match.Decision{Kind: match.Ask, Why: match.WhyUncertain, Candidates: []*match.Candidate{{Release: &musicbrainz.Release{}}}}, false, true},
		"nobody knows it":              {match.Decision{Kind: match.Ask, Why: match.WhyNoCandidate}, true, true},
		"complete tags, nobody knows":  {match.Decision{Kind: match.Tagged}, true, true},
		"AcoustID knows the recording": {match.Decision{Kind: match.Single}, false, false},
		"only its label knows it":      {match.Decision{Kind: match.Named, File: &delivered}, true, true},
	} {
		if c.x.File == nil {
			c.x.File = f
		}
		sure, why, err := b.e.soundsLikeBook(t.Context(), g, []*match.Decision{&c.x}, []*music.File{f}, false)
		if err != nil || sure != c.sure || (why != "") != c.why {
			t.Errorf("%s: %v, %q, %v", name, sure, why, err)
		}
	}
}
