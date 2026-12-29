// Package polite keeps sleeve a good guest of the free services it asks.
package polite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/spechtlabs/sleeve/internal/music"
)

const longestWait = 30 * time.Second

// Line sends requests to one service: one at a time, never faster than the
// interval, and with longer and longer waits when the service refuses.
type Line struct {
	last     time.Time
	until    time.Time // the service asked not to be bothered before this
	name     string
	mu       sync.Mutex
	interval time.Duration
	attempts int
	answers  int
	down     bool
}

// New returns a line to the service with this name. The interval counts from
// the start of one request to the start of the next.
func New(name string, interval time.Duration, attempts int) *Line {
	return &Line{name: name, interval: interval, attempts: attempts}
}

// BusyError means that a service can't be reached or refused a request for
// now. Every other error is final.
type BusyError struct {
	Err   error
	After time.Duration // how long the service wants to be left alone, if it said so
}

func (b *BusyError) Error() string { return b.Err.Error() }

// Unwrap returns the reason.
func (b *BusyError) Unwrap() error { return b.Err }

// Refused returns a BusyError for an answer that says "not now", and nil for
// every other answer.
func Refused(resp *http.Response) error {
	if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < http.StatusInternalServerError {
		return nil
	}
	secs, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || secs < 0 {
		secs = 0
	}
	return &BusyError{Err: fmt.Errorf("it answered %s", resp.Status), After: time.Duration(secs) * time.Second}
}

// Do sends a request. If the service is busy it tries again, and then gives up
// with music.ErrUnreachable. A service that was busy last time is asked only
// once until it answers again.
func (l *Line) Do(ctx context.Context, once func() error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if left := time.Until(l.until); left > 0 {
		return fmt.Errorf("%s: %w (it asked for a break of %s)", l.name, music.ErrUnreachable, left.Round(time.Second))
	}
	attempts := l.attempts
	if l.down {
		attempts = 1
	}
	for try := 0; ; try++ {
		if err := sleep(ctx, time.Until(l.last.Add(l.interval))); err != nil {
			return err
		}
		l.last = time.Now()
		err := once()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var busy *BusyError
		if !errors.As(err, &busy) {
			if err == nil {
				l.down = false
				l.answers++
			}
			return err
		}
		if busy.After > longestWait {
			l.until = time.Now().Add(busy.After)
		}
		if try+1 >= attempts || busy.After > longestWait {
			l.down = true
			return fmt.Errorf("%s: %w (%w)", l.name, music.ErrUnreachable, busy)
		}
		if err := sleep(ctx, min(longestWait, max(time.Second, busy.After)<<min(try, 5))); err != nil {
			return err
		}
	}
}

// Answers counts the requests that were answered.
func (l *Line) Answers() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.answers
}

// sleep returns early when the context ends.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
