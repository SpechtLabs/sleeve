// Package musicbrainz asks MusicBrainz about releases and recordings. It
// remembers every answer and sends at most one request per second.
package musicbrainz

import (
	"context"
	"crypto/sha1" //nolint:gosec // only names cache entries
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/spechtlabs/sleeve/internal/polite"
)

const (
	defaultBase = "https://musicbrainz.org/ws/2/"
	interval    = 1100 * time.Millisecond
	attempts    = 6 // half a minute, then the drop pauses and says so
	timeout     = 30 * time.Second
	// PageSize is the most that one search returns.
	PageSize    = 100
	maxReleases = 300 // of one release group
	maxAnswer   = 64 << 20

	incRelease = "recordings+media+release-groups+labels+discids+artist-credits"
	incDisc    = "recordings+release-groups+artist-credits+labels"
	incRec     = "artist-credits+releases+release-groups"
)

// ErrNotFound means that MusicBrainz doesn't know the thing asked for.
var ErrNotFound = errors.New("not in MusicBrainz")

// Cache keeps answers between runs.
type Cache interface {
	Answer(ctx context.Context, key string) ([]byte, bool, error)
	SaveAnswer(ctx context.Context, key string, body []byte) error
}

// Client talks to one MusicBrainz server.
type Client struct {
	cache     Cache
	http      *http.Client
	base      string
	userAgent string
	line      *polite.Line
	interval  time.Duration
	attempts  int
	offline   bool
}

// Option changes a Client.
type Option func(*Client)

// WithBase points the client at another server.
func WithBase(base string) Option { return func(c *Client) { c.base = base } }

// WithAttempts sets how often to ask before giving up.
func WithAttempts(n int) Option { return func(c *Client) { c.attempts = n } }

// WithInterval changes the pause between requests. Only a server of your own
// may be asked faster than once a second.
func WithInterval(d time.Duration) Option { return func(c *Client) { c.interval = d } }

// Offline makes the client answer from the cache only.
func Offline() Option { return func(c *Client) { c.offline = true } }

// New returns a client. MusicBrainz asks for a user agent that names the
// application.
func New(cache Cache, userAgent string, opts ...Option) *Client {
	c := &Client{cache: cache, http: &http.Client{Timeout: timeout}, base: defaultBase, userAgent: userAgent, interval: interval, attempts: attempts}
	for _, o := range opts {
		o(c)
	}
	c.line = polite.New("MusicBrainz", c.interval, c.attempts)
	return c
}

// params are strings or ints.
type params map[string]any

// cacheKey is stable across versions: recorded answers depend on it.
func cacheKey(path string, p params) string {
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(p))
	for _, k := range keys {
		v := fmt.Sprint(p[k])
		if _, text := p[k].(string); text {
			v = quote(v)
		}
		parts = append(parts, quote(k)+": "+v)
	}
	sum := sha1.Sum([]byte(path + "{" + strings.Join(parts, ", ") + "}")) //nolint:gosec // see import
	return hex.EncodeToString(sum[:])
}

func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20:
			fmt.Fprintf(&b, `\u%04x`, r)
		case r > 0x7f:
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&b, `\u%04x`, u)
			}
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func (c *Client) get(ctx context.Context, path string, p params, out any) error {
	p["fmt"] = "json"
	key := cacheKey(path, p)
	body, ok, err := c.cache.Answer(ctx, key)
	if err != nil {
		return fmt.Errorf("read cached answer: %w", err)
	}
	if !ok {
		if c.offline {
			return fmt.Errorf("%w: %s isn't recorded", ErrNotFound, path)
		}
		if body, err = c.fetch(ctx, path, p); err != nil {
			return err
		}
		if err := c.cache.SaveAnswer(ctx, key, body); err != nil {
			return fmt.Errorf("save answer: %w", err)
		}
	}
	if len(body) == 0 {
		return ErrNotFound
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("read MusicBrainz answer: %w", err)
	}
	return nil
}

// fetch returns an empty body for things that don't exist.
func (c *Client) fetch(ctx context.Context, path string, p params) ([]byte, error) {
	q := url.Values{}
	for k, v := range p {
		q.Set(k, fmt.Sprint(v))
	}
	var body []byte
	err := c.line.Do(ctx, func() (err error) {
		body, err = c.once(ctx, c.base+path+"?"+q.Encode())
		return err
	})
	return body, err
}

func (c *Client) once(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &polite.BusyError{Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if busy := polite.Refused(resp); busy != nil {
		return nil, busy
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("MusicBrainz answered %s", resp.Status)
	case err != nil:
		return nil, &polite.BusyError{Err: fmt.Errorf("read answer: %w", err)}
	}
	return body, nil
}

// Answers counts the requests that were answered.
func (c *Client) Answers() int { return c.line.Answers() }

type releaseList struct {
	Releases     []Release `json:"releases"`
	ReleaseCount int       `json:"release-count"`
}

// ByTOC finds releases with the same disc layout. toc is "1 <tracks>
// <lead-out> <offsets...>".
func (c *Client) ByTOC(ctx context.Context, toc string) ([]Release, error) {
	var out releaseList
	err := c.get(ctx, "discid/-", params{"toc": toc, "inc": incDisc, "cdstubs": "no"}, &out)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return out.Releases, err
}

// Search runs a Lucene query over releases. The results have no tracks.
func (c *Client) Search(ctx context.Context, query string) ([]Release, error) {
	var out releaseList
	err := c.get(ctx, "release", params{"query": query, "limit": 50}, &out)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return out.Releases, err
}

// Pressings returns the releases of a release group, with tracks and discs.
func (c *Client) Pressings(ctx context.Context, group string) ([]Release, error) {
	var all []Release
	for {
		var page releaseList
		err := c.get(ctx, "release", params{"release-group": group, "inc": incRelease, "limit": PageSize, "offset": len(all)}, &page)
		if errors.Is(err, ErrNotFound) {
			return all, nil
		}
		if err != nil {
			return nil, err
		}
		all = append(all, page.Releases...)
		if len(page.Releases) == 0 || len(all) >= page.ReleaseCount || len(all) > maxReleases {
			return all, nil
		}
	}
}

// Albums returns the official albums and EPs a recording is on, without
// their tracks.
func (c *Client) Albums(ctx context.Context, recording string) ([]Release, error) {
	var out releaseList
	err := c.get(ctx, "release", params{"recording": recording, "inc": "release-groups+media+artist-credits", "status": "official", "type": "album|ep", "limit": PageSize}, &out)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return out.Releases, err
}

// SearchRecordings runs a Lucene query over recordings. The results name the
// releases that each one is on.
func (c *Client) SearchRecordings(ctx context.Context, query string) ([]Recording, error) {
	var out struct {
		Recordings []Recording `json:"recordings"`
	}
	err := c.get(ctx, "recording", params{"query": query, "limit": PageSize}, &out)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return out.Recordings, err
}

// Release returns one release with everything on it.
func (c *Client) Release(ctx context.Context, id string) (*Release, error) {
	var out Release
	if err := c.get(ctx, "release/"+id, params{"inc": incRelease}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Recording returns one recording and the releases it's on.
func (c *Client) Recording(ctx context.Context, id string) (*Recording, error) {
	var out Recording
	if err := c.get(ctx, "recording/"+id, params{"inc": incRec}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Escape makes a name safe for a search query.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`+-&|!(){}[]^"~*?:\/`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
