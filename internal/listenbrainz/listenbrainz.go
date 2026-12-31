// Package listenbrainz asks ListenBrainz which genres people gave to songs. It
// sends ids of recordings and nothing else, above all not what anybody plays.
package listenbrainz

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/spechtlabs/sleeve/internal/polite"
)

const (
	defaultBase = "https://api.listenbrainz.org/"
	interval    = 1100 * time.Millisecond
	attempts    = 3
	timeout     = 30 * time.Second
	// Batch is how many songs go into one request.
	Batch = 50
)

// Genre is a genre and how many people chose it.
type Genre struct {
	Name  string `json:"name"`
	Votes int    `json:"votes"`
}

// Genres are the genres of a song, of its album and of its artist. All of them
// are empty for a song that ListenBrainz doesn't know.
type Genres struct {
	Song   []Genre `json:"song,omitempty"`
	Album  []Genre `json:"album,omitempty"`
	Artist []Genre `json:"artist,omitempty"`
}

// Client talks to ListenBrainz.
type Client struct {
	http      *http.Client
	line      *polite.Line
	base      string
	userAgent string
}

// Option changes a Client.
type Option func(*Client)

// WithBase points the client at another server, which may be asked as fast as
// it answers.
func WithBase(base string) Option {
	return func(c *Client) { c.base, c.line = base, polite.New("ListenBrainz", 0, 1) }
}

// New returns a client.
func New(userAgent string, opts ...Option) *Client {
	c := &Client{http: &http.Client{Timeout: timeout}, line: polite.New("ListenBrainz", interval, attempts), base: defaultBase, userAgent: userAgent}
	for _, o := range opts {
		o(c)
	}
	return c
}

type tag struct {
	Tag   string `json:"tag"`
	Genre string `json:"genre_mbid"` // missing for tags that aren't a genre
	Count int    `json:"count"`
}

type answer struct {
	Tag struct {
		Recording    []tag `json:"recording"`
		ReleaseGroup []tag `json:"release_group"`
		Artist       []tag `json:"artist"`
	} `json:"tag"`
}

// Genres looks up to Batch recordings up. Every id has an entry in the result.
func (c *Client) Genres(ctx context.Context, recordings []string) (map[string]Genres, error) {
	in, err := json.Marshal(map[string]any{"recording_mbids": recordings, "inc": "tag artist release"})
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	body, err := c.line.JSON(ctx, c.http, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"1/metadata/recording/", bytes.NewReader(in))
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	var got map[string]answer
	if err := json.Unmarshal(body, &got); err != nil {
		return nil, fmt.Errorf("read ListenBrainz answer: %w", err)
	}
	out := make(map[string]Genres, len(recordings))
	for _, id := range recordings {
		t := got[id].Tag
		out[id] = Genres{Song: genres(t.Recording), Album: genres(t.ReleaseGroup), Artist: genres(t.Artist)}
	}
	return out, nil
}

func genres(ts []tag) []Genre {
	var out []Genre
	for _, t := range ts {
		if t.Genre != "" && t.Tag != "" && t.Count > 0 {
			out = append(out, Genre{Name: t.Tag, Votes: t.Count})
		}
	}
	return out
}
