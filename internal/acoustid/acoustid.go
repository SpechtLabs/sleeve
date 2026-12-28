// Package acoustid finds out which recording a fingerprint belongs to.
package acoustid

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spechtlabs/sleeve/internal/music"
)

const (
	defaultURL = "https://api.acoustid.org/v2/lookup"
	interval   = 360 * time.Millisecond // the service allows three per second
	attempts   = 6                      // then the drop pauses and says so
	maxAnswer  = 8 << 20
	codeBusy   = 14
)

// Hit is a recording that sounds like the file.
type Hit struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Artists  []string `json:"artists"`
	Score    float64  `json:"score"`
	Duration float64  `json:"duration"`
}

// Cache keeps answers between runs.
type Cache interface {
	Answer(ctx context.Context, key string) ([]byte, bool, error)
	SaveAnswer(ctx context.Context, key string, body []byte) error
}

// Client talks to AcoustID.
type Client struct {
	cache   Cache
	http    *http.Client
	key     string
	url     string
	last    time.Time
	mu      sync.Mutex
	offline bool
}

// New returns a client. Without a key it answers from the cache only.
func New(cache Cache, key string) *Client {
	return &Client{cache: cache, http: &http.Client{Timeout: 20 * time.Second}, key: key, url: defaultURL, offline: key == ""}
}

// CacheKey names the stored answer for a file.
func CacheKey(sha string) string { return "acoustid/" + sha }

// Lookup returns the recordings for a file, best score first. A file without
// a fingerprint has none.
func (c *Client) Lookup(ctx context.Context, f *music.File) ([]Hit, error) {
	if f.Fingerprint == "" {
		return nil, nil
	}
	body, ok, err := c.cache.Answer(ctx, CacheKey(f.SHA256))
	if err != nil {
		return nil, fmt.Errorf("read cached answer: %w", err)
	}
	if ok {
		var hits []Hit
		if err := json.Unmarshal(body, &hits); err != nil {
			return nil, fmt.Errorf("read cached answer: %w", err)
		}
		return hits, nil
	}
	if c.offline {
		return nil, nil
	}
	hits, err := c.fetch(ctx, f)
	if err != nil {
		return nil, err
	}
	if body, err = json.Marshal(hits); err != nil {
		return nil, fmt.Errorf("keep answer: %w", err)
	}
	if err := c.cache.SaveAnswer(ctx, CacheKey(f.SHA256), body); err != nil {
		return nil, fmt.Errorf("save answer: %w", err)
	}
	return hits, nil
}

type answer struct {
	Status string `json:"status"`
	Error  struct {
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"error"`
	Results []struct {
		Recordings []struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Artists []struct {
				Name string `json:"name"`
			} `json:"artists"`
			Duration float64 `json:"duration"`
		} `json:"recordings"`
		Score float64 `json:"score"`
	} `json:"results"`
}

func (c *Client) fetch(ctx context.Context, f *music.File) ([]Hit, error) {
	form := url.Values{
		"client": {c.key}, "format": {"json"}, "meta": {"recordings"},
		"fingerprint": {f.Fingerprint}, "duration": {strconv.Itoa(int(f.Duration))},
	}.Encode()
	var last error
	for try := range attempts {
		if err := c.turn(ctx); err != nil {
			return nil, err
		}
		a, err := c.once(ctx, form)
		if err == nil && a.Status == "ok" {
			return a.hits(), nil
		}
		if err == nil {
			err = fmt.Errorf("AcoustID: %s", a.Error.Message)
			if a.Error.Code != codeBusy {
				return nil, err
			}
		}
		if last = err; try == attempts-1 {
			break
		}
		if err := wait(ctx, min(20*time.Second, 1500*time.Millisecond<<try)); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("AcoustID: %w (%w)", music.ErrUnreachable, last)
}

func (a *answer) hits() []Hit {
	hits := []Hit{}
	for _, r := range a.Results {
		for _, q := range r.Recordings {
			h := Hit{ID: q.ID, Title: q.Title, Duration: q.Duration, Score: r.Score}
			for _, x := range q.Artists {
				h.Artists = append(h.Artists, x.Name)
			}
			hits = append(hits, h)
		}
	}
	return hits
}

// turn waits until the next request is allowed.
func (c *Client) turn(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := wait(ctx, time.Until(c.last.Add(interval))); err != nil {
		return err
	}
	c.last = time.Now()
	return nil
}

func (c *Client) once(ctx context.Context, form string) (*answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, strings.NewReader(form))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ask AcoustID: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var a answer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&a); err != nil {
		return nil, fmt.Errorf("AcoustID answered %s: %w", resp.Status, err)
	}
	return &a, nil
}

func wait(ctx context.Context, d time.Duration) error {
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
