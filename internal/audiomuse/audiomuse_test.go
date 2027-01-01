package audiomuse

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// fake answers with one status after the other, and then with the last one.
type fake struct {
	t      *testing.T
	began  time.Time
	status []int // 0 stands for no answer
	asked  []time.Duration
}

func (f *fake) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		f.t.Error(err)
	}
	if got := r.Method + " " + r.URL.String(); got != "POST http://audiomuse.example/api/analysis/start" {
		f.t.Errorf("asked %s", got)
	}
	if r.Header.Get("Authorization") != "Bearer geheim" || string(body) != `{"num_recent_albums":0}` {
		f.t.Errorf("header %q, body %s", r.Header.Get("Authorization"), body)
	}
	s := f.status[min(len(f.asked), len(f.status)-1)]
	f.asked = append(f.asked, time.Since(f.began))
	if s == 0 {
		return nil, errors.New("nobody is there")
	}
	return &http.Response{StatusCode: s, Status: http.StatusText(s), Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}, Request: r}, nil
}

// run lets hours pass in no time. It returns when AudioMuse was asked, and the log.
func run(t *testing.T, status []int, during func(c *Client)) (asked []time.Duration, log string) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		var out strings.Builder
		f := &fake{t: t, began: time.Now(), status: status}
		c := New("http://audiomuse.example/", "geheim", slog.New(slog.NewTextHandler(&out, nil)))
		c.http.Transport = f
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { c.Run(ctx); close(done) }()
		during(c)
		cancel()
		<-done
		asked, log = f.asked, out.String()
	})
	if strings.Contains(log, "geheim") {
		t.Errorf("the log has the token:\n%s", log)
	}
	return asked, log
}

func wantTimes(t *testing.T, got []time.Duration, want ...time.Duration) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("asked at %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("asked at %v, want %v", got, want)
		}
	}
}

func TestNewMusicIsHeardOnceItHasSettled(t *testing.T) {
	asked, _ := run(t, []int{http.StatusAccepted}, func(c *Client) {
		time.Sleep(time.Hour) // the start of sleeve
		for range 5 {         // a long drop: an album every ten minutes
			c.Changed(t.Context(), []string{"Band/Album (2001)"})
			c.Changed(t.Context(), []string{"Band/Singles"})
			time.Sleep(10 * time.Minute)
		}
		time.Sleep(5 * time.Hour)
	})
	wantTimes(t, asked, quiet, time.Hour+40*time.Minute+quiet)
}

func TestAudiobooksAreNotMusic(t *testing.T) {
	asked, _ := run(t, []int{http.StatusAccepted}, func(c *Client) {
		time.Sleep(time.Hour)
		c.Changed(t.Context(), []string{"../Books/Author/Book"})
		c.Changed(t.Context(), nil)
		time.Sleep(time.Hour)
		c.Changed(t.Context(), []string{"../Books/Author/Book", "...And a Band/Album"})
		time.Sleep(time.Hour)
	})
	wantTimes(t, asked, quiet, 2*time.Hour+quiet)
}

// A run that is under way may have missed the newest songs, so sleeve asks
// until AudioMuse takes a new one.
func TestItAsksAgain(t *testing.T) {
	for name, c := range map[string]struct {
		log    string
		status int
	}{
		"busy":        {"AudioMuse is busy", http.StatusConflict},
		"wrong token": {"refused the token", http.StatusUnauthorized},
		"broken":      {"Internal Server Error", http.StatusInternalServerError},
		"sign-in":     {"Found", http.StatusFound},
		"no answer":   {"nobody is there", 0},
	} {
		t.Run(name, func(t *testing.T) {
			asked, log := run(t, []int{c.status, c.status, http.StatusAccepted}, func(*Client) { time.Sleep(10 * time.Hour) })
			wantTimes(t, asked, quiet, quiet+again, quiet+2*again)
			if !strings.Contains(log, c.log) || !strings.Contains(log, "listens to the new music") {
				t.Errorf("log:\n%s", log)
			}
		})
	}
}

func TestABadAddressIsReported(t *testing.T) {
	c := New("http://bad host", "geheim", slog.New(slog.DiscardHandler))
	if err := c.start(t.Context()); err == nil {
		t.Error("no error")
	}
}
