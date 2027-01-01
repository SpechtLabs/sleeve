package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/cover"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

// The invented album that the fake MusicBrainz knows.
const (
	releaseID = "11111111-1111-4111-8111-111111111111"
	groupID   = "22222222-2222-4222-8222-222222222222"
	artistID  = "33333333-3333-4333-8333-333333333333"
	songs4    = 4
)

var titles = []string{"Tidewrack", "Slow Water", "Paper Lantern", "Last Ferry"}

func recordingID(n int) string { return fmt.Sprintf("44444444-4444-4444-8444-%012d", n) }

func seconds(n int) int { return 12 + n } // every song has its own length

func album() musicbrainz.Release {
	credit := []musicbrainz.Credit{{Name: "Odile Marrow", Artist: musicbrainz.Artist{ID: artistID, Name: "Odile Marrow"}}}
	m := musicbrainz.Medium{Format: "CD", Position: 1, TrackCount: songs4}
	for i, t := range titles {
		m.Tracks = append(m.Tracks, musicbrainz.Track{
			ID: fmt.Sprintf("55555555-5555-4555-8555-%012d", i+1), Title: t, Position: i + 1, Length: seconds(i+1) * 1000, ArtistCredit: credit,
			Recording: musicbrainz.Recording{ID: recordingID(i + 1), Title: t, Length: seconds(i+1) * 1000, ArtistCredit: credit},
		})
	}
	return musicbrainz.Release{
		ID: releaseID, Title: "Glasshouse Weather", Status: "Official", Date: "2019-03-01", Country: "GB", ArtistCredit: credit, Media: []musicbrainz.Medium{m}, Score: 100,
		ReleaseGroup: musicbrainz.ReleaseGroup{ID: groupID, Title: "Glasshouse Weather", PrimaryType: "Album", FirstReleaseDate: "2019-03-01"},
	}
}

func fakeMusicBrainz(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := album()
		var out any
		switch {
		case r.URL.Path == "/release/"+releaseID:
			out = a
		case r.URL.Path == "/release" || strings.HasPrefix(r.URL.Path, "/discid/"):
			found := []musicbrainz.Release{}
			if q := r.URL.Query(); !q.Has("query") || strings.Contains(strings.ToLower(q.Get("query")), "glasshouse") {
				found = append(found, a)
			}
			if strings.HasPrefix(r.URL.Path, "/discid/") {
				found = nil
			}
			out = map[string]any{"releases": found, "release-count": len(found)}
		case r.URL.Path == "/recording": // a search by name
			found := []musicbrainz.Recording{}
			for _, x := range a.Media[0].Tracks {
				if rec := x.Recording; asksFor(r.URL.Query().Get("query"), rec.Title) {
					rec.Releases = []musicbrainz.Release{a}
					found = append(found, rec)
				}
			}
			out = map[string]any{"recordings": found}
		case strings.HasPrefix(r.URL.Path, "/recording/"):
			for i := range a.Media[0].Tracks {
				if rec := a.Media[0].Tracks[i].Recording; strings.HasSuffix(r.URL.Path, rec.ID) {
					rec.Releases = []musicbrainz.Release{a}
					out = rec
				}
			}
		}
		if out == nil {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/"
}

// asksFor plays a search that forgives a typo if it's told to.
func asksFor(query, title string) bool {
	words := strings.ReplaceAll(strings.ReplaceAll(query, "~1", ""), " AND ", " ")
	return strings.Contains(words, title) && (strings.Contains(query, "Marrow") || strings.Contains(query, "Marow~1"))
}

type bench struct {
	*testing.T
	e    *Engine
	src  string
	root string
}

func newBench(t *testing.T) *bench {
	t.Helper()
	t.Parallel()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg isn't installed")
		}
		t.Skip("ffmpeg isn't installed")
	}
	b := &bench{T: t, root: t.TempDir(), src: t.TempDir()}
	b.start(fakeMusicBrainz(t))
	return b
}

func (b *bench) start(mb string) {
	b.Helper()
	db, err := store.Open(b.Context(), filepath.Join(b.root, "sleeve.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = db.Close() })
	b.e, err = New(Config{Library: filepath.Join(b.root, "Music"), Work: filepath.Join(b.root, ".sleeve"), Workers: 4}, db,
		musicbrainz.New(db, "sleeve-test", musicbrainz.WithBase(mb), musicbrainz.WithInterval(0)), acoustid.New(db, "", ""), cover.New(db, "sleeve-test", true),
		slog.New(slog.DiscardHandler))
	if err != nil {
		b.Fatal(err)
	}
}

// song renders a melody, so every song has its own fingerprint.
func (b *bench) song(name string, n, length int, title, artist, album string, extra ...string) string {
	b.Helper()
	p := filepath.Join(b.src, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		b.Fatal(err)
	}
	melody := fmt.Sprintf("aevalsrc='0.4*sin(2*PI*t*(220+%d*37+110*mod(floor(t*%d)*%d\\,7)))+0.2*sin(2*PI*t*(330+55*mod(floor(t*3)*%d\\,5)))':s=44100:d=%d", n, n%3+2, n+2, n+1, length)
	args := []string{"-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", melody, "-ac", "2", "-metadata", "title=" + title, "-metadata", "artist=" + artist, "-metadata", "album=" + album}
	if n > 0 && album != "" {
		args = append(args, "-metadata", fmt.Sprint("track=", n))
	}
	if strings.HasSuffix(name, ".flac") {
		args = append(args, "-sample_fmt", "s16")
	}
	if out, err := exec.Command("ffmpeg", append(append(args, extra...), p)...).CombinedOutput(); err != nil {
		b.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	return p
}

func (b *bench) rip(folder, extension string, which ...int) string {
	b.Helper()
	for _, n := range which {
		var extra []string
		if extension == ".mp3" {
			extra = []string{"-b:a", "128k"}
		}
		b.song(fmt.Sprintf("%s/%02d %s%s", folder, n, titles[n-1], extension), n, seconds(n), titles[n-1], "Odile Marrow", "Glasshouse Weather", extra...)
	}
	return filepath.Join(b.src, folder)
}

func (b *bench) drop(p string) *store.Drop {
	b.Helper()
	d, err := b.e.Import(b.Context(), p)
	if err != nil {
		b.Fatal(err)
	}
	if err := b.e.Process(b.Context(), d); err != nil {
		b.Fatal(err)
	}
	if d.State != store.DropDone {
		b.Fatalf("the drop is %s: %s", d.State, d.Message)
	}
	return d
}

// tree lists the files below a folder.
func tree(root string) []string {
	out := []string{}
	_ = filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err == nil && de.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

func (b *bench) library() []string { return tree(filepath.Join(b.root, "Music")) }
func (b *bench) attic() []string   { return tree(filepath.Join(b.root, ".sleeve", "attic")) }

func (b *bench) want(what string, got []string, want ...string) {
	b.Helper()
	if !slices.Equal(got, want) {
		b.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func (b *bench) count(d *store.Drop) map[string]int {
	b.Helper()
	n, err := b.e.DB.CountFiles(b.Context(), d.ID)
	if err != nil {
		b.Fatal(err)
	}
	return n
}

func (b *bench) found(d *store.Drop) []store.Found {
	b.Helper()
	f, _, err := b.e.DB.FoundIn(b.Context(), d.ID, 10)
	if err != nil {
		b.Fatal(err)
	}
	return f
}

func (b *bench) questions() []*store.Question {
	b.Helper()
	qs, err := b.e.DB.OpenQuestions(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	return qs
}

const folder = "Odile Marrow/Glasshouse Weather (2019)/"

func paths(extension string, which ...int) []string {
	var out []string
	for _, n := range which {
		out = append(out, fmt.Sprintf("%s%02d - %s%s", folder, n, titles[n-1], extension))
	}
	return out
}

func TestAlbumThenTheSameAgain(t *testing.T) {
	b := newBench(t)
	rip := b.rip("rip", ".flac", 1, 2, 3, 4)
	if err := os.WriteFile(filepath.Join(rip, "info.nfo"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := tree(b.src)
	d := b.drop(rip)
	b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
	b.want("source", tree(b.src), before...)
	if d.Others[".nfo"] != 1 {
		t.Errorf("other files: %v", d.Others)
	}
	set, err := tags.ReadSet(b.e.LibraryPath(paths(".flac", 2)[0]))
	if err != nil {
		t.Fatal(err)
	}
	if set.Title != "Slow Water" || set.Release != releaseID || set.Track != 2 || set.TrackTotal != songs4 || set.AlbumArtist != "Odile Marrow" || set.Year != "2019" {
		t.Errorf("wrong tags: %+v", set)
	}

	again := b.drop(rip)
	if n := b.count(again); n[store.FileKnown] != songs4 {
		t.Errorf("the second drop: %v", n)
	}
	b.want("library after the second drop", b.library(), paths(".flac", 1, 2, 3, 4)...)
	if f := b.found(again); len(f) != 1 || f[0].State != store.FileKnown || f[0].Files != songs4 || f[0].Artist != "Odile Marrow" || f[0].Path != "" {
		t.Errorf("the second drop became %+v", f)
	}
	// One song under a name that says nothing.
	nameless := filepath.Join(b.src, "untitled.flac")
	if err := os.Rename(b.song("one/2.flac", 2, seconds(2), "Slow Water", "Odile Marrow", ""), nameless); err != nil {
		t.Fatal(err)
	}
	if f := b.found(b.drop(nameless)); len(f) != 1 || f[0].Title != "Slow Water" || f[0].Album == "" || f[0].Path != paths(".flac", 2)[0] || f[0].File == nil {
		t.Errorf("a nameless file became %+v", f)
	}
	if left := tree(b.e.incoming()); len(left) > 0 {
		t.Errorf("incoming isn't empty: %v", left)
	}
}

func TestSongsRemovedByHandComeBack(t *testing.T) {
	b := newBench(t)
	rip := b.rip("rip", ".flac", 1, 2, 3, 4)
	b.drop(rip)
	if err := os.Remove(b.e.LibraryPath(paths(".flac", 2)[0])); err != nil {
		t.Fatal(err)
	}
	if n := b.count(b.drop(rip)); n[store.FileShelved] != 1 || n[store.FileKnown] != 3 {
		t.Errorf("one song was gone: %v", n)
	}
	if err := os.RemoveAll(filepath.Dir(b.e.LibraryPath(paths(".flac", 1)[0]))); err != nil {
		t.Fatal(err)
	}
	if n := b.count(b.drop(rip)); n[store.FileShelved] != songs4 {
		t.Errorf("the whole album was gone: %v", n)
	}
	b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
}

func TestBetterCopyWinsAndUndoBringsTheOldOneBack(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("mp3", ".mp3", 1, 2, 3, 4))
	b.want("library", b.library(), paths(".mp3", 1, 2, 3, 4)...)
	b.drop(b.rip("flac", ".flac", 1, 2, 3, 4))
	b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
	if n := len(b.attic()); n != songs4 {
		t.Errorf("%d files in the attic", n)
	}
	h, err := b.e.DB.History(t.Context(), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if h[0].Kind != KindReplaced {
		t.Fatalf("the last change is %q", h[0].Kind)
	}
	if err := b.e.Undo(t.Context(), h[0].ID); err != nil {
		t.Fatal(err)
	}
	b.want("library after undo", b.library(), paths(".mp3", 1, 2, 3, 4)...)
	if err := b.e.Undo(t.Context(), h[0].ID); err == nil {
		t.Error("the same change was undone twice")
	}

	// A worse copy never replaces a better one.
	b.drop(b.rip("flac", ".flac", 1, 2, 3, 4))
	b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
	d := b.drop(filepath.Join(b.src, "mp3"))
	b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
	if n := b.count(d); n[store.FileAttic] != songs4 {
		t.Errorf("the worse copy: %v", n)
	}
	if f := b.found(d); len(f) != 1 || f[0].State != store.FileAttic || f[0].Files != songs4 || f[0].Title == "" {
		t.Errorf("the worse copy became %+v", f)
	}
}

func TestMissingSongFillsTheGap(t *testing.T) {
	b := newBench(t)
	b.drop(b.rip("three", ".flac", 1, 2, 4))
	b.want("library", b.library(), paths(".flac", 1, 2, 4)...)
	gaps, _, err := b.e.Gaps(t.Context())
	if err != nil || len(gaps) != 1 || !slices.Equal(gaps[0].Missing, []string{"Paper Lantern"}) {
		t.Fatalf("gaps: %+v, %v", gaps, err)
	}
	b.drop(b.rip("all", ".flac", 1, 2, 3, 4))
	b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
	if gaps, _, err = b.e.Gaps(t.Context()); err != nil || len(gaps) != 0 {
		t.Errorf("gaps after filling: %+v, %v", gaps, err)
	}
}

func TestUnknownCoverAsksOnceAndARuleAnswersTheRest(t *testing.T) {
	b := newBench(t)
	p := b.song("covers/Some Band - Night Bus (WREN Vocal Cover).mp3", 9, 15, "", "", "")
	b.song("covers/Other Band - Rain Check (WREN Vocal Cover).mp3", 8, 16, "", "", "")
	b.drop(filepath.Dir(p))
	qs := b.questions()
	if len(qs) != 2 {
		t.Fatalf("%d questions", len(qs))
	}
	twice := b.drop(filepath.Dir(p))
	if f := b.found(twice); len(f) != 2 || f[0].State != store.FileAsked || f[0].Question == 0 || f[0].Title == "" {
		t.Errorf("files that wait already became %+v", f)
	}
	if f, more, err := b.e.DB.FoundIn(t.Context(), twice.ID, 1); err != nil || len(f) != 1 || more != 1 {
		t.Errorf("with a limit: %+v, %d more, %v", f, more, err)
	}
	var body question
	if err := json.Unmarshal(qs[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Suggestion.Artist != "WREN" || body.Suggestion.Title != "Rain Check" && body.Suggestion.Title != "Night Bus" || body.Suggestion.Pattern != "(WREN Vocal Cover)" {
		t.Fatalf("suggestion: %+v", body.Suggestion)
	}
	err := b.e.Answer(t.Context(), qs[0].ID, &Answer{Action: "tags", Artist: "Wren Okafor", Title: body.Suggestion.Title, Pattern: body.Suggestion.Pattern})
	if err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library(), "Wren Okafor/Singles/Night Bus.mp3", "Wren Okafor/Singles/Rain Check.mp3")
	if n := len(b.questions()); n != 0 {
		t.Errorf("%d questions left", n)
	}
	b.song("next/Third Band - Low Tide (WREN Vocal Cover).mp3", 6, 17, "", "", "")
	b.drop(filepath.Join(b.src, "next"))
	if len(b.questions()) != 0 || len(b.library()) != 3 {
		t.Errorf("the rule didn't answer: %v", b.library())
	}
}

func TestDiscardAndRestore(t *testing.T) {
	b := newBench(t)
	p := b.song("What Is This.mp3", 7, 14, "", "", "")
	b.drop(p)
	again := b.drop(p)
	if n := b.count(again); n[store.FileKnown] != 1 {
		t.Errorf("the same file while it's waiting: %v", n)
	}
	qs := b.questions()
	if len(qs) != 1 {
		t.Fatalf("%d questions", len(qs))
	}
	if err := b.e.Answer(t.Context(), qs[0].ID, &Answer{Action: "discard"}); err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library())
	as, err := b.e.DB.Attic(t.Context())
	if err != nil || len(as) != 1 {
		t.Fatalf("attic: %+v, %v", as, err)
	}
	changes, err := b.e.DB.History(t.Context(), 0, 1)
	if err != nil || !CanUndo(changes[0]) {
		t.Fatalf("history: %+v, %v", changes, err)
	}
	if err := b.e.Undo(t.Context(), changes[0].ID); err != nil || len(b.questions()) != 1 || len(b.attic()) != 0 {
		t.Fatalf("undo: %v, %d questions, attic %v", err, len(b.questions()), b.attic())
	}
	if back := b.questions()[0]; back.ID != qs[0].ID || back.Why != qs[0].Why || string(back.Body) != string(qs[0].Body) {
		t.Errorf("undo asked something else: %+v, before %+v", back, qs[0])
	}
	if err := b.e.Undo(t.Context(), changes[0].ID); !errors.Is(err, errNoUndo) {
		t.Errorf("undone twice: %v", err)
	}
	if err := b.e.Answer(t.Context(), b.questions()[0].ID, &Answer{Action: "discard"}); err != nil {
		t.Fatal(err)
	}
	if as, err = b.e.DB.Attic(t.Context()); err != nil || len(as) != 1 {
		t.Fatalf("attic: %+v, %v", as, err)
	}
	where, err := b.e.Restore(t.Context(), []string{as[0].Path})
	if err != nil || where[0].Where != "inbox" || len(b.questions()) != 1 || len(b.attic()) != 0 {
		t.Fatalf("restore: %+v, %v", where, err)
	}
	if err := b.e.Answer(t.Context(), b.questions()[0].ID, &Answer{Action: "tags", Artist: "Nobody", Title: "Known Now"}); err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library(), "Nobody/Singles/Known Now.mp3")
}

// TestCrash stops a replacement after every single rename, starts again, and
// expects the same end each time.
func TestCrash(t *testing.T) {
	t.Parallel()
	for stop := range 2*songs4 + 1 {
		t.Run(fmt.Sprint("after ", stop), func(t *testing.T) {
			b := newBench(t)
			b.drop(b.rip("mp3", ".mp3", 1, 2, 3, 4))
			d, err := b.e.Import(t.Context(), b.rip("flac", ".flac", 1, 2, 3, 4))
			if err != nil {
				t.Fatal(err)
			}
			crash := func(n int) {
				if n == stop {
					panic("power cut")
				}
			}
			b.e.beforeMove = crash
			func() {
				defer func() {
					if recover() == nil {
						t.Error("the crash didn't happen")
					}
				}()
				_ = b.e.Process(context.Background(), d)
			}()
			_ = b.e.DB.Close()

			b.start(fakeMusicBrainz(t))
			if err := b.e.Recover(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := b.e.Pending(t.Context()); err != nil {
				t.Fatal(err)
			}
			b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
			if n := len(b.attic()); n != songs4 {
				t.Errorf("%d files in the attic: %v", n, b.attic())
			}
			if left := append(tree(b.e.incoming()), tree(b.e.work())...); len(left) > 0 {
				t.Errorf("left over: %v", left)
			}
			if n := b.count(d); n[store.FileShelved] != songs4 {
				t.Errorf("count: %v", n)
			}
		})
	}
}

func TestUploadStaysInsideItsFolder(t *testing.T) {
	b := newBench(t)
	d, _, err := b.e.Announce(t.Context(), "evil", []Announced{{Path: "a.mp3", Size: 1}})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../../x.mp3", "/../x.mp3", "a/../../../x", "..\\..\\x", "", "a\x00b"} {
		if err := b.e.Receive(t.Context(), d.ID, p, 1, strings.NewReader("x")); err == nil {
			t.Errorf("%q was accepted", p)
		}
	}
	if err := b.e.Receive(t.Context(), d.ID, "ok/a.mp3", 5, strings.NewReader("abc")); err == nil {
		t.Error("a short file was accepted")
	}
	if left := tree(b.e.incoming()); len(left) > 0 {
		t.Errorf("left over: %v", left)
	}
	if err := b.e.Receive(t.Context(), d.ID, "a.mp3", 1, strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	if _, have, err := b.e.Announce(t.Context(), "evil", []Announced{{Path: "a.mp3", Size: 1}, {Path: "b.mp3", Size: 1}}); err != nil || !slices.Equal(have, []string{"a.mp3"}) {
		t.Errorf("resume: %v, %v", have, err)
	}
}

func TestWholeCDWithCueSheet(t *testing.T) {
	b := newBench(t)
	rip := b.rip("songs", ".flac", 1, 2, 3, 4)
	cd := filepath.Join(b.src, "cd")
	if err := os.MkdirAll(cd, 0o750); err != nil {
		t.Fatal(err)
	}
	args, at, sheet := []string{"-nostdin", "-v", "error"}, 0, "\ufeffREM GENRE Rock\r\nPERFORMER \"Odile Marrow\"\r\nTITLE \"Glasshouse Weather\"\r\nFILE \"CD.wav\" WAVE\r\n"
	for i, name := range titles {
		args = append(args, "-i", filepath.Join(rip, fmt.Sprintf("%02d %s.flac", i+1, name)))
		sheet += fmt.Sprintf("  TRACK %02d AUDIO\r\n    TITLE \"%s\"\r\n    INDEX 01 %02d:%02d:00\r\n", i+1, name, at/60, at%60)
		at += seconds(i + 1)
	}
	args = append(args, "-filter_complex", "concat=n=4:v=0:a=1", "-c:a", "wavpack", filepath.Join(cd, "CD.wv"))
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(cd, "CD.cue"), []byte(sheet), 0o600); err != nil {
		t.Fatal(err)
	}
	b.drop(cd)
	b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
	b.want("attic", b.attic(), "000001/CD.cue", "000001/CD.wv")
	for i := range titles { // every song is the one that went into the CD
		a, err := audio.JoinedMD5(t.Context(), filepath.Join(rip, fmt.Sprintf("%02d %s.flac", i+1, titles[i])))
		if err != nil {
			t.Fatal(err)
		}
		if c, err := audio.JoinedMD5(t.Context(), b.e.LibraryPath(paths(".flac", i+1)[0])); err != nil || a != c {
			t.Errorf("song %d isn't the same: %v", i+1, err)
		}
	}
}

func TestReadCue(t *testing.T) {
	for name, s := range map[string]string{
		"songs are files already": "FILE \"a.wav\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nFILE \"b.wav\" WAVE\nTRACK 02 AUDIO\nINDEX 01 00:00:00\n",
		"data track":              "FILE \"a.bin\" BINARY\nTRACK 01 MODE1/2352\nINDEX 01 00:00:00\nTRACK 02 AUDIO\nINDEX 01 10:00:00\n",
		"going backwards":         "FILE \"a.wav\" WAVE\nTRACK 01 AUDIO\nINDEX 01 05:00:00\nTRACK 02 AUDIO\nINDEX 01 03:00:00\nTRACK 03 AUDIO\nINDEX 01 02:00:00\n",
		"no start":                "FILE \"a.wav\" WAVE\nTRACK 01 AUDIO\nTRACK 02 AUDIO\n",
		"bad time":                "FILE \"a.wav\" WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nTRACK 02 AUDIO\nINDEX 01 00:61:00\n",
		"empty":                   "",
	} {
		if readCue([]byte(s)) != nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c := readCue([]byte("TITLE \"\xdcber\"\nFILE \"a.wav\" WAVE\nTRACK 01 AUDIO\nINDEX 00 00:00:00\nINDEX 01 00:02:00\nTRACK 02 AUDIO\nINDEX 01 01:00:37\n"))
	if c == nil || c.title != "Über" || c.tracks[0].start != 0 || c.tracks[1].start != 60*75+37 {
		t.Errorf("wrong: %+v", c)
	}
}

func TestPausesWhileMusicBrainzIsDown(t *testing.T) {
	b := newBench(t)
	busy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	t.Cleanup(busy.Close)
	works := b.e.MB
	b.e.MB = musicbrainz.New(b.e.DB, "sleeve-test", musicbrainz.WithBase(busy.URL+"/"), musicbrainz.WithInterval(0), musicbrainz.WithAttempts(1))
	d, err := b.e.Import(t.Context(), b.rip("album", ".flac", 1, 2, 3, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.e.Process(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if d.State != store.DropWaiting || !strings.HasPrefix(d.Message, "MusicBrainz is overloaded") {
		t.Fatalf("the drop is %s: %q", d.State, d.Message)
	}
	b.want("library", b.library())
	if len(b.questions()) != 0 {
		t.Error("asked because of an outage")
	}
	b.e.MB = works
	if err := b.e.Pending(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.want("library before the break is over", b.library())
	b.e.paused[d.ID] = pause{}
	if err := b.e.Pending(t.Context()); err != nil {
		t.Fatal(err)
	}
	b.want("library", b.library(), paths(".flac", 1, 2, 3, 4)...)
	b.e.MB = musicbrainz.New(emptyCache{}, "sleeve-test", musicbrainz.WithBase(busy.URL+"/"), musicbrainz.WithInterval(0), musicbrainz.WithAttempts(1))
	if _, _, err := b.e.Gaps(t.Context()); !errors.Is(err, music.ErrUnreachable) {
		t.Errorf("an outage looks like a complete library: %v", err)
	}
	b.e.MB = musicbrainz.New(emptyCache{}, "sleeve-test", musicbrainz.Offline())
	if gaps, unchecked, err := b.e.Gaps(t.Context()); err != nil || len(gaps) != 0 || unchecked != 1 {
		t.Errorf("gaps without a track list: %v, %d unchecked, %v", gaps, unchecked, err)
	}
}

func TestPausesGrowWithoutProgress(t *testing.T) {
	e, d := &Engine{paused: map[int64]pause{}}, &store.Drop{ID: 7}
	for i, c := range []struct {
		progress bool
		want     time.Duration
	}{
		{false, time.Minute}, {false, 2 * time.Minute}, {false, 5 * time.Minute}, {false, 15 * time.Minute}, {false, 15 * time.Minute},
		{true, time.Minute}, {false, 2 * time.Minute},
	} {
		if got := e.pause(d, c.progress); got != c.want {
			t.Errorf("pause %d: %s instead of %s", i+1, got, c.want)
		}
	}
}

type emptyCache struct{}

func (emptyCache) Answer(context.Context, string) ([]byte, bool, error) { return nil, false, nil }
func (emptyCache) SaveAnswer(context.Context, string, []byte) error     { return nil }
