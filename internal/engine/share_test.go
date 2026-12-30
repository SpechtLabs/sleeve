package engine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/store"
)

// guest is a fake AcoustID.
type guest struct {
	got    []url.Values // submissions
	known  string       // a recording it's sure about, for every sound
	refuse string       // a recording it doesn't take
	status int
	base   string
}

// client is new, so it knows nothing about an outage.
func (g *guest) client(b *bench) *acoustid.Client {
	return acoustid.New(b.e.DB, "app", "me", acoustid.WithBase(g.base))
}

func (b *bench) sharing() *guest {
	b.Helper()
	g := &guest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if g.status > 0 {
			w.Header().Set("Retry-After", "60") // longer than sleeve waits
			w.WriteHeader(g.status)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/lookup") {
			results := []any{}
			if g.known != "" {
				results = append(results, map[string]any{"score": 0.99, "recordings": []any{map[string]any{"id": g.known, "title": "Known"}}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "results": results})
			return
		}
		for k := range r.Form {
			if g.refuse != "" && r.Form.Get(k) == g.refuse {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprint(w, `{"status":"error","error":{"code":3,"message":"invalid fingerprint"}}`)
				return
			}
		}
		if r.Header.Get("Acoustid-User-Key") != "me" {
			b.Error("a submission without the user key")
		}
		g.got = append(g.got, r.Form)
		_, _ = fmt.Fprint(w, `{"status":"ok","submissions":[{"id":1,"status":"pending"}]}`)
	}))
	b.Cleanup(srv.Close)
	b.e.cfg.Share = true
	g.base = srv.URL + "/"
	b.e.AcoustID = g.client(b)
	return g
}

// unnamed drops song n of the album without any names, and returns its question.
func (b *bench) unnamed(n int) *store.Question {
	b.Helper()
	b.drop(b.song(fmt.Sprintf("Take %d.mp3", n), n, seconds(n), "", "", ""))
	qs := b.questions()
	if len(qs) == 0 {
		b.Fatal("no question")
	}
	return qs[0]
}

func (b *bench) answerWith(q *store.Question, a *Answer) {
	b.Helper()
	if err := b.e.Answer(b.Context(), q.ID, a); err != nil {
		b.Fatal(err)
	}
}

// shares sends what's due at a time and returns the state of every match.
func (b *bench) shares(at time.Duration) string {
	b.Helper()
	xs, err := b.e.DB.SharesOf(b.Context(), []int64{1, 2, 3, 4})
	if err != nil {
		b.Fatal(err)
	}
	for id, x := range xs { // instead of waiting for a day
		if x.State == store.ShareWaiting {
			x.Due, x.FileID = x.Due-int64(at.Seconds()), id
			if err := b.e.DB.AddShare(b.Context(), x); err != nil {
				b.Fatal(err)
			}
		}
	}
	if err := b.e.sendShares(b.Context()); err != nil {
		b.Fatal(err)
	}
	if xs, err = b.e.DB.SharesOf(b.Context(), []int64{1, 2, 3, 4}); err != nil {
		b.Fatal(err)
	}
	var out []string
	for id := range int64(5) {
		if x := xs[id]; x != nil {
			out = append(out, x.State)
		}
	}
	return strings.Join(out, " ")
}

func TestSharesWhatAPersonChose(t *testing.T) {
	b := newBench(t)
	g := b.sharing()
	b.answerWith(b.unnamed(2), &Answer{Action: "recording", Recording: recordingID(2)})
	if s := b.shares(time.Hour); s != store.ShareWaiting || len(g.got) != 0 {
		t.Fatalf("too early: %s, %d submissions", s, len(g.got))
	}
	if s := b.shares(24 * time.Hour); s != store.ShareSent || len(g.got) != 1 {
		t.Fatalf("a day later: %s, %d submissions", s, len(g.got))
	}
	if f := g.got[0]; f.Get("mbid.0") != recordingID(2) || f.Get("duration.0") != "14" || f.Get("fingerprint.0") == "" || f.Get("fileformat.0") != "MP3" {
		t.Errorf("submitted %v", f)
	}
	if b.shares(48 * time.Hour); len(g.got) != 1 {
		t.Errorf("submitted again")
	}
}

func TestSharesTheSongsOfAChosenRelease(t *testing.T) {
	b := newBench(t)
	g := b.sharing()
	b.drop(b.song("Take 2.mp3", 2, seconds(2), titles[1], "", ""))
	if len(b.questions()) != 1 {
		t.Fatalf("%d questions", len(b.questions()))
	}
	b.answerWith(b.questions()[0], &Answer{Action: "release", Release: releaseID})
	if s := b.shares(24 * time.Hour); s != store.ShareSent || len(g.got) != 1 || g.got[0].Get("mbid.0") != recordingID(2) {
		t.Errorf("%q, %v", s, g.got)
	}
}

func TestUndoStopsASubmission(t *testing.T) {
	b := newBench(t)
	g := b.sharing()
	b.answerWith(b.unnamed(2), &Answer{Action: "recording", Recording: recordingID(2)})
	cs, err := b.e.DB.History(t.Context(), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.e.Undo(t.Context(), cs[0].ID); err != nil {
		t.Fatal(err)
	}
	if s := b.shares(24 * time.Hour); s != store.ShareWithdrawn || len(g.got) != 0 {
		t.Errorf("after undo: %s, %d submissions", s, len(g.got))
	}
}

func TestKeepsDoubtfulMatchesToItself(t *testing.T) {
	for name, c := range map[string]struct {
		known  string
		answer Answer
		song   int
		off    bool
	}{
		"AcoustID knows it":       {known: recordingID(2), song: 2, answer: Answer{Action: "recording", Recording: recordingID(2)}},
		"only names, no id":       {song: 2, answer: Answer{Action: "tags", Artist: "Somebody", Title: "Something"}},
		"another length":          {song: 12, answer: Answer{Action: "recording", Recording: recordingID(2)}},
		"put aside":               {song: 2, answer: Answer{Action: "discard"}},
		"the setting is off":      {song: 2, answer: Answer{Action: "recording", Recording: recordingID(2)}, off: true},
		"only the length fits":    {song: 2, answer: Answer{Action: "release", Release: releaseID}},
		"a sure hit, on a disc":   {known: "99999999-9999-4999-8999-999999999999", song: 2, answer: Answer{Action: "release", Release: releaseID}},
		"sleeve did it by itself": {},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			g := b.sharing()
			g.known, b.e.cfg.Share = c.known, !c.off
			if c.song == 0 {
				b.drop(b.rip("album", ".flac", 1, 2, 3, 4))
			} else {
				b.answerWith(b.unnamed(c.song), &c.answer)
			}
			b.e.cfg.Share = true
			if s := b.shares(24 * time.Hour); s != "" || len(g.got) != 0 {
				t.Errorf("queued: %q, %d submissions", s, len(g.got))
			}
		})
	}
}

func TestSharingSurvivesProblems(t *testing.T) {
	b := newBench(t)
	g := b.sharing()
	b.answerWith(b.unnamed(1), &Answer{Action: "recording", Recording: recordingID(1)})
	b.answerWith(b.unnamed(3), &Answer{Action: "recording", Recording: recordingID(3)})
	g.status = http.StatusServiceUnavailable
	if s := b.shares(24 * time.Hour); s != "waiting waiting" {
		t.Fatalf("while AcoustID is down: %s", s)
	}
	g.status, g.refuse, b.e.nextShare = 0, recordingID(1), time.Time{}
	b.e.AcoustID = g.client(b)
	if s := b.shares(0); s != "refused sent" || len(g.got) != 1 {
		t.Errorf("one of two is refused: %s, %d submissions", s, len(g.got))
	}
}

func TestAWrongKeyLosesNothing(t *testing.T) {
	b := newBench(t)
	g := b.sharing()
	b.answerWith(b.unnamed(1), &Answer{Action: "recording", Recording: recordingID(1)})
	b.e.AcoustID = acoustid.New(b.e.DB, "app", "", acoustid.WithBase(g.base))
	if s := b.shares(24 * time.Hour); s != store.ShareWaiting || len(g.got) != 0 {
		t.Fatalf("without a user key: %s, %d submissions", s, len(g.got))
	}
	b.e.AcoustID = g.client(b)
	if b.shares(0); len(g.got) != 0 {
		t.Error("asked again without a break")
	}
	b.e.nextShare = time.Time{}
	if s := b.shares(0); s != store.ShareSent {
		t.Errorf("with the key: %s", s)
	}
}
