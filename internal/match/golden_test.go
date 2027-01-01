package match_test

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
	"github.com/spechtlabs/sleeve/internal/text"
)

type expected struct {
	Decided string `json:"decided"`
	Outcome string `json:"outcome"`
	SHA256  string `json:"sha256"`
	Source  string `json:"source"`
	Out     []struct {
		Path       string  `json:"path"`
		SamplesMD5 string  `json:"samples_md5"`
		Tags       keyTags `json:"tags"`
	} `json:"out"`
}

// keyTags are the tags in the answer key that decide whether it's the same
// track.
type keyTags struct {
	Title     string `json:"title"`
	Recording string `json:"recording"`
}

// TestArchive repeats a real, private import and compares every decision with
// the answer key. It needs
//
//	SLEEVE_ARCHIVE  the untouched files
//	SLEEVE_GOLDEN   a folder with expected.jsonl and answers.tar.gz
//	SLEEVE_STATE    a folder for the database, so a second run is quick
//	SLEEVE_ACOUSTID recorded lookups, one JSON object per line
func TestArchive(t *testing.T) {
	root, golden, state := os.Getenv("SLEEVE_ARCHIVE"), os.Getenv("SLEEVE_GOLDEN"), os.Getenv("SLEEVE_STATE")
	if root == "" || golden == "" || state == "" {
		t.Skip("the private archive isn't configured")
	}
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(state, "sleeve.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, ok, _ := db.Answer(ctx, "loaded"); !ok {
		loadAnswers(ctx, t, db, golden)
	}
	want := readExpected(t, filepath.Join(golden, "expected.jsonl"))
	start := time.Now()
	files := checkAll(ctx, t, db, root, want)
	t.Logf("checked %d files in %s", len(files), time.Since(start).Round(time.Second))

	start = time.Now()
	ac := acoustid.New(db, "", "")
	m := &match.Matcher{MB: musicbrainz.New(db, "sleeve-test", musicbrainz.Offline()), Hits: map[string][]acoustid.Hit{}}
	for _, f := range files {
		hits, err := ac.Lookup(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		m.Hits[f.SHA256] = hits
	}
	ds, err := m.Decide(ctx, files)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("decided in %s", time.Since(start).Round(time.Millisecond))
	compare(ctx, t, m, ds, want)
}

func loadAnswers(ctx context.Context, t *testing.T, db *store.Store, golden string) {
	t.Helper()
	fd, err := os.Open(filepath.Join(golden, "answers.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fd.Close() }()
	z, err := gzip.NewReader(fd)
	if err != nil {
		t.Fatal(err)
	}
	for r := tar.NewReader(z); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		name := path.Base(h.Name)
		if h.Typeflag != tar.TypeReg || strings.HasPrefix(name, "._") {
			continue
		}
		if strings.HasSuffix(h.Name, "acoustid.jsonl") {
			loadLookups(ctx, t, db, r)
			continue
		}
		body, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.SaveAnswer(ctx, strings.TrimSuffix(name, ".json"), body); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SaveAnswer(ctx, "loaded", []byte("yes")); err != nil {
		t.Fatal(err)
	}
}

func loadLookups(ctx context.Context, t *testing.T, db *store.Store, r io.Reader) {
	t.Helper()
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		var x struct {
			SHA string              `json:"sha"`
			Res [][]json.RawMessage `json:"res"`
		}
		if err := json.Unmarshal(sc.Bytes(), &x); err != nil {
			t.Fatal(err)
		}
		hits := []acoustid.Hit{}
		for _, r := range x.Res {
			var score float64
			var recs []struct {
				ID, Title, Artist string
				Dur               float64
			}
			if err := errors.Join(json.Unmarshal(r[0], &score), json.Unmarshal(r[1], &recs)); err != nil {
				t.Fatal(err)
			}
			for _, q := range recs {
				hits = append(hits, acoustid.Hit{ID: q.ID, Title: q.Title, Artists: strings.Split(q.Artist, "; "), Score: score, Duration: q.Dur})
			}
		}
		body, err := json.Marshal(hits)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.SaveAnswer(ctx, acoustid.CacheKey(x.SHA), body); err != nil {
			t.Fatal(err)
		}
	}
	if sc.Err() != nil {
		t.Fatal(sc.Err())
	}
}

func readExpected(t *testing.T, name string) []expected {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var out []expected
	for l := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		var e expected
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func checkAll(ctx context.Context, t *testing.T, db *store.Store, root string, want []expected) []*music.File {
	t.Helper()
	files, slots, wg := make([]*music.File, len(want)), make(chan struct{}, runtime.NumCPU()*2/3), sync.WaitGroup{}
	for i, e := range want {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			f, err := db.Checked(ctx, e.SHA256)
			if err != nil {
				t.Error(err)
				return
			}
			disk := filepath.Join(root, e.Source)
			if f == nil {
				if f, err = audio.Check(ctx, disk); err != nil {
					t.Errorf("%s: %v", e.Source, err)
					return
				}
				if err := audio.Fingerprint(ctx, f); err != nil {
					t.Logf("%s: %v", e.Source, err)
				}
				if f.Tags, err = tags.Read(disk); err != nil {
					t.Errorf("%s: %v", e.Source, err)
				}
				if err := db.SaveChecked(ctx, f); err != nil {
					t.Error(err)
				}
			}
			f.Path, f.Disk = e.Source, disk
			files[i] = f
		})
	}
	wg.Wait()
	if t.Failed() {
		t.FailNow()
	}
	return files
}

func compare(ctx context.Context, t *testing.T, m *match.Matcher, ds []*match.Decision, want []expected) {
	t.Helper()
	report, err := os.Create(filepath.Join(os.Getenv("SLEEVE_STATE"), "report.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = report.Close() }()
	count, auto := map[string]int{}, 0
	for i, d := range ds {
		e, verdict, note := &want[i], "", ""
		if e.Decided == "auto" {
			auto++
		}
		wantRec, wantPath := "", ""
		if len(e.Out) == 1 {
			wantRec, wantPath = e.Out[0].Tags.Recording, e.Out[0].Path
		}
		switch d.Kind {
		case match.Ask:
			verdict, note = "asked", d.Why
		case match.Duplicate:
			if verdict, note = "same", d.Kept.Path; e.Outcome != "duplicate" {
				verdict = "WRONG duplicate"
			}
		case match.Tagged:
			verdict, note = "filed by its tags", d.File.Tags.Album
		case match.Named:
			n := d.Said.Names
			switch verdict, note = "named alike", n.Artist+" - "+n.Title+" | want "+wantPath; {
			case len(e.Out) != 1:
				verdict = "named, and the answer key has nothing"
			case text.Similarity(n.Title, match.Clean(e.titleOr(""))) < 0.8:
				verdict = "named OTHERWISE"
			}
		case match.Album, match.Single:
			var set *tags.Set
			if d.Kind == match.Album {
				set = library.AlbumTags(d.Candidate.Release, d.Fit, "")
			} else {
				r, err := m.MB.Recording(ctx, d.Recording.ID)
				if err != nil {
					verdict, note = "no data", d.Recording.Title+" | want "+wantPath
					break
				}
				set = library.SingleTags(r, d.File.Tags.Year())
			}
			got := library.Path(set, path.Ext(e.Source))
			switch {
			case e.Outcome == "duplicate":
				verdict, note = "missed duplicate", got
			case got == wantPath && set.Recording == wantRec:
				verdict = "same"
			case set.Recording == wantRec:
				verdict, note = "other path", got+" | want "+wantPath
			case set.Title == e.titleOr(""):
				verdict, note = "other pressing", got+" | want "+wantPath
			default:
				verdict, note = "OTHER RECORDING", got+" | want "+wantPath
			}
		}
		key := e.Decided + ": " + verdict
		if verdict == "asked" {
			key += " (" + note + ")"
		}
		count[key]++
		if verdict != "same" {
			_, _ = fmt.Fprintf(report, "%s\t%s\t%s\n", key, e.Source, note)
		}
	}
	keys := make([]string, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		t.Logf("%5d  %s", count[k], k)
	}
	t.Logf("%5d  settled by the script in the manual run", auto)
	extra := 0
	for k, n := range count {
		switch {
		case strings.Contains(k, "WRONG"), strings.Contains(k, "OTHER"), strings.Contains(k, "missed"):
			t.Errorf("%d files are wrong: %s", n, k)
		case strings.HasPrefix(k, "auto: asked"):
			extra += n
		}
	}
	if extra*20 > auto {
		t.Errorf("%d needless questions are more than 5%%", extra)
	}
}

func (e *expected) titleOr(s string) string {
	if len(e.Out) == 1 {
		return e.Out[0].Tags.Title
	}
	return s
}
