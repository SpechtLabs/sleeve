// Package itunes asks Apple's catalog about songs. It's a second opinion for
// when MusicBrainz is overloaded or doesn't know a song. Apple's pictures and
// previews may only promote its store, so sleeve takes names and numbers only. It doesn't say who is asking, because
// Apple doesn't want to know.
package itunes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spechtlabs/sleeve/internal/polite"
)

const (
	defaultBase = "https://itunes.apple.com/"
	interval    = 3200 * time.Millisecond // Apple allows about twenty requests a minute
	attempts    = 2
	timeout     = 30 * time.Second
	most        = "50"
)

// Cache remembers answers.
type Cache interface {
	Answer(ctx context.Context, key string) ([]byte, bool, error)
	SaveAnswer(ctx context.Context, key string, body []byte) error
}

// Song is a song on an album, as the store lists it.
type Song struct {
	Artist      string `json:"artistName"`
	Title       string `json:"trackName"`
	Album       string `json:"collectionName"`
	AlbumArtist string `json:"collectionArtistName"` // only if it's another one
	Released    string `json:"releaseDate"`
	AlbumID     int64  `json:"collectionId"`
	Length      int    `json:"trackTimeMillis"`
	Disc        int    `json:"discNumber"`
	Discs       int    `json:"discCount"`
	Track       int    `json:"trackNumber"`
	Tracks      int    `json:"trackCount"`
}

// Client asks the store of one country.
type Client struct {
	cache   Cache
	http    *http.Client
	line    *polite.Line
	base    string
	country string
}

// Option changes a client.
type Option func(*Client)

// WithBase points the client at another server, which may be asked faster.
func WithBase(base string) Option {
	return func(c *Client) { c.base, c.line = base, polite.New("iTunes", 0, 1) }
}

// New returns a client for the store of a country, such as "de".
func New(cache Cache, country string, opts ...Option) *Client {
	c := &Client{cache: cache, http: &http.Client{Timeout: timeout}, line: polite.New("iTunes", interval, attempts), base: defaultBase, country: strings.ToLower(country)}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Songs searches for a song by its names. Most of what comes back is something
// else, so the caller has to compare it.
func (c *Client) Songs(ctx context.Context, artist, title string) ([]Song, error) {
	return c.ask(ctx, "search", url.Values{"term": {artist + " " + title}, "country": {c.country}, "media": {"music"}, "entity": {"song"}, "limit": {most}})
}

// Released returns the day an album came out. What a song says about that is
// often another day, or plain wrong.
func (c *Client) Released(ctx context.Context, album int64) (string, error) {
	out, err := c.ask(ctx, "lookup", url.Values{"id": {strconv.FormatInt(album, 10)}, "country": {c.country}})
	if err != nil || len(out) == 0 {
		return "", err
	}
	return out[0].Released, nil
}

func (c *Client) ask(ctx context.Context, what string, query url.Values) ([]Song, error) {
	q := what + "?" + query.Encode()
	sum := sha256.Sum256([]byte(q))
	key := "itunes/" + hex.EncodeToString(sum[:])
	body, ok, err := c.cache.Answer(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("read cached answer: %w", err)
	}
	if !ok {
		body, err = c.line.JSON(ctx, c.http, func() (*http.Request, error) {
			return http.NewRequestWithContext(ctx, http.MethodGet, c.base+q, http.NoBody)
		})
		if err != nil {
			return nil, err
		}
	}
	var out struct {
		Results []Song `json:"results"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("read the answer of iTunes: %w", err)
	}
	if ok {
		return out.Results, nil
	}
	if body, err = json.Marshal(out); err != nil { // without the prices and links
		return nil, fmt.Errorf("keep the answer of iTunes: %w", err)
	}
	return out.Results, c.cache.SaveAnswer(ctx, key, body)
}
