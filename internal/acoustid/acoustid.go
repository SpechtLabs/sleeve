// Package acoustid finds out which recording a fingerprint belongs to.
package acoustid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/polite"
)

const (
	defaultURL = "https://api.acoustid.org/v2/"
	interval   = 360 * time.Millisecond // the service allows three per second
	attempts   = 6                      // then the drop pauses and says so
	maxAnswer  = 8 << 20
	codeBusy   = 14
	keyBreak   = 10 * time.Minute
)

// codesKey are the answers to a wrong application key, a wrong user key, and
// a missing user key.
var codesKey = []int{4, 6, 21}

// ErrKey means that AcoustID wants another key.
var ErrKey = errors.New("AcoustID doesn't accept the keys")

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
	refused atomic.Int64 // when the keys were refused last
	line    *polite.Line
	user    string
	offline bool
}

// Option changes a Client.
type Option func(*Client)

// WithBase points the client at another server.
func WithBase(base string) Option { return func(c *Client) { c.url = base } }

// New returns a client. key belongs to the application and user to the person
// who runs it; from 2027 on, AcoustID wants both. Without an application key
// the client answers from the cache only.
func New(cache Cache, key, user string, opts ...Option) *Client {
	c := &Client{
		cache: cache, http: &http.Client{Timeout: 20 * time.Second}, key: key, user: user, url: defaultURL, offline: key == "",
		line: polite.New("AcoustID", interval, attempts),
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Asks says whether the client can ask AcoustID, or only knows old answers.
func (c *Client) Asks() bool { return !c.offline }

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
	if time.Since(time.Unix(c.refused.Load(), 0)) < keyBreak {
		return nil, ErrKey // the same keys would only be refused again
	}
	form := url.Values{
		"format": {"json"}, "meta": {"recordings"},
		"fingerprint": {f.Fingerprint}, "duration": {strconv.Itoa(int(f.Duration))},
	}.Encode()
	var a *answer
	err := c.line.Do(ctx, func() (err error) {
		a, err = c.once(ctx, "lookup", form)
		return err
	})
	if errors.Is(err, ErrKey) {
		c.refused.Store(time.Now().Unix())
	}
	if err != nil {
		return nil, err
	}
	return a.hits(), nil
}

// Match is a recording that a person recognized.
type Match struct {
	Fingerprint string
	Codec       string
	Recording   string
	Duration    float64
	Bitrate     int // kbit/s
}

// Submit adds matches to AcoustID's public database, in the name of whoever
// the user key belongs to. There's no way to take them back.
func (c *Client) Submit(ctx context.Context, ms []Match) error {
	if c.offline || c.user == "" || time.Since(time.Unix(c.refused.Load(), 0)) < keyBreak {
		return ErrKey
	}
	form := url.Values{"format": {"json"}}
	for i, m := range ms {
		n := "." + strconv.Itoa(i)
		form.Set("fingerprint"+n, m.Fingerprint)
		form.Set("duration"+n, strconv.Itoa(int(m.Duration)))
		form.Set("mbid"+n, m.Recording)
		form.Set("fileformat"+n, strings.ToUpper(m.Codec))
		if m.Bitrate > 0 {
			form.Set("bitrate"+n, strconv.Itoa(m.Bitrate))
		}
	}
	err := c.line.Do(ctx, func() error {
		_, err := c.once(ctx, "submit", form.Encode())
		return err
	})
	if errors.Is(err, ErrKey) {
		c.refused.Store(time.Now().Unix())
	}
	return err
}

// Answers counts the requests that were answered.
func (c *Client) Answers() int { return c.line.Answers() }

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

func (c *Client) once(ctx context.Context, method, form string) (*answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+method, strings.NewReader(form))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// In headers, because addresses and forms end up in logs.
	req.Header.Set("Acoustid-App-Key", c.key)
	if c.user != "" {
		req.Header.Set("Acoustid-User-Key", c.user)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &polite.BusyError{Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	var a answer
	err = json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&a)
	switch {
	case err == nil && a.Status == "ok":
		return &a, nil
	case err == nil && slices.Contains(codesKey, a.Error.Code):
		return nil, fmt.Errorf("%w (%s)", ErrKey, a.Error.Message)
	}
	if busy := polite.Refused(resp); busy != nil {
		return nil, busy
	}
	if err != nil {
		return nil, &polite.BusyError{Err: fmt.Errorf("it answered %s: %w", resp.Status, err)}
	}
	if err = fmt.Errorf("AcoustID: %s", a.Error.Message); a.Error.Code == codeBusy {
		return nil, &polite.BusyError{Err: err}
	}
	return nil, err
}
