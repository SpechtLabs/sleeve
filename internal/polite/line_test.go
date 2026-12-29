package polite

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spechtlabs/sleeve/internal/music"
)

func busy(after time.Duration) func() error {
	return func() error { return &BusyError{Err: errors.New("no"), After: after} }
}

func TestLineKeepsItsDistance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, start := New("x", time.Second, 3), time.Now()
		for range 4 {
			if err := l.Do(t.Context(), func() error { return nil }); err != nil {
				t.Fatal(err)
			}
		}
		if l.Answers() != 4 || time.Since(start) != 3*time.Second {
			t.Errorf("%d answers after %s", l.Answers(), time.Since(start))
		}
	})
}

func TestLineAsksLessOfABusyService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, asked := New("x", time.Second, 3), 0
		try := func(f func() error) (int, time.Duration, error) {
			asked = 0
			start := time.Now()
			err := l.Do(t.Context(), func() error { asked++; return f() })
			return asked, time.Since(start), err
		}
		if n, d, err := try(busy(0)); n != 3 || d != 3*time.Second || !errors.Is(err, music.ErrUnreachable) {
			t.Errorf("first: %d requests in %s: %v", n, d, err)
		}
		if n, _, _ := try(busy(0)); n != 1 {
			t.Errorf("while it's down: %d requests", n)
		}
		if n, _, err := try(func() error { return nil }); n != 1 || err != nil {
			t.Errorf("%d requests: %v", n, err)
		}
		if n, _, _ := try(busy(0)); n != 3 {
			t.Errorf("after it came back: %d requests", n)
		}
		if n, _, _ := try(busy(5 * time.Minute)); n != 1 {
			t.Errorf("asked for a break: %d requests", n)
		}
		time.Sleep(4 * time.Minute)
		if n, _, err := try(func() error { return nil }); n != 0 || !errors.Is(err, music.ErrUnreachable) {
			t.Errorf("during the break: %d requests: %v", n, err)
		}
		time.Sleep(time.Minute)
		if n, _, err := try(func() error { return nil }); n != 1 || err != nil {
			t.Errorf("after the break: %d requests: %v", n, err)
		}
	})
}

func TestLineDoesNotRepeatFinalAnswers(t *testing.T) {
	l, final, n := New("x", 0, 3), errors.New("wrong question"), 0
	if err := l.Do(t.Context(), func() error { n++; return final }); !errors.Is(err, final) || errors.Is(err, music.ErrUnreachable) || n != 1 {
		t.Errorf("%d requests: %v", n, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := l.Do(ctx, busy(0)); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

func TestRefused(t *testing.T) {
	for status, want := range map[int]bool{200: false, 404: false, 429: true, 503: true} {
		err := Refused(&http.Response{StatusCode: status, Header: http.Header{"Retry-After": {"120"}}})
		if (err != nil) != want {
			t.Errorf("%d: %v", status, err)
		}
		var b *BusyError
		if want && (!errors.As(err, &b) || b.After != 2*time.Minute) {
			t.Errorf("%d: %v", status, err)
		}
	}
}
