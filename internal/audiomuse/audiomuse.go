// Package audiomuse asks AudioMuse-AI to listen to new music, so that players
// can suggest similar songs.
package audiomuse

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const (
	// quiet is how long nothing may change before an analysis starts. One run
	// then covers a whole evening of drops, and the music server had the time
	// to find the songs: AudioMuse only knows what that one has.
	quiet = 15 * time.Minute
	// again is the pause after AudioMuse was busy or didn't answer.
	again = 15 * time.Minute
)

// errBusy means that an analysis is running. It may have begun before the
// newest songs arrived, so it doesn't count as theirs.
var errBusy = errors.New("AudioMuse is busy")

// Client talks to one AudioMuse server.
type Client struct {
	http    *http.Client
	log     *slog.Logger
	changed chan struct{}
	url     string
	token   string
}

// New returns a client. Nothing happens until Run.
func New(url, token string, log *slog.Logger) *Client {
	return &Client{http: &http.Client{Timeout: 30 * time.Second}, log: log, changed: make(chan struct{}, 1), url: strings.TrimSuffix(url, "/"), token: token}
}

// Changed remembers that there's new music. Folders outside the library have
// audiobooks, and those aren't music.
func (c *Client) Changed(ctx context.Context, dirs []string) {
	for _, d := range dirs {
		if d == ".." || strings.HasPrefix(d, "../") {
			continue
		}
		select {
		case c.changed <- struct{}{}:
			c.log.DebugContext(ctx, "new music for AudioMuse", slog.String("folder", d))
		default: // it's noted already
		}
		return
	}
}

// Run starts an analysis whenever new music has settled, until ctx ends. The
// start of sleeve counts as new music, because nobody knows what a restart
// interrupted. AudioMuse skips songs it has heard.
func (c *Client) Run(ctx context.Context) {
	t := time.NewTimer(quiet)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.changed:
			t.Reset(quiet)
		case <-t.C:
			switch err := c.start(ctx); {
			case err == nil:
				c.log.InfoContext(ctx, "AudioMuse listens to the new music")
			case ctx.Err() != nil:
				return
			case errors.Is(err, errBusy):
				c.log.InfoContext(ctx, "AudioMuse is busy, so the new music waits", slog.Duration("next_try", again))
				t.Reset(again)
			default:
				c.log.WarnContext(ctx, "can't start AudioMuse", slog.Any("error", err), slog.Duration("next_try", again))
				t.Reset(again)
			}
		}
	}
}

// start asks for all albums: "the newest ones" would miss songs that arrived
// while AudioMuse was down.
func (c *Client) start(ctx context.Context) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/api/analysis/start", strings.NewReader(`{"num_recent_albums":0}`))
	if err != nil {
		return fmt.Errorf("prepare the request: %w", err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(r)
	if err != nil {
		return fmt.Errorf("ask AudioMuse: %w", err)
	}
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusConflict:
		return errBusy
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("AudioMuse refused the token: %s", resp.Status)
	case resp.StatusCode < 200 || resp.StatusCode > 299: // a redirect to a sign-in page is no start either
		return fmt.Errorf("AudioMuse answered %s", resp.Status)
	}
	return nil
}
