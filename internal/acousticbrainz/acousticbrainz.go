// Package acousticbrainz reads tempo and mood from AcousticBrainz, an archive of
// measured songs that stopped growing in 2022. It knows nothing newer, and it
// can take half a minute to answer.
package acousticbrainz

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spechtlabs/sleeve/internal/polite"
)

const (
	defaultBase = "https://acousticbrainz.org/api/v1/"
	interval    = 2 * time.Second // it allows ten requests in ten seconds, but it's slow and old
	attempts    = 2
	timeout     = 3 * time.Minute
	// Batch is how many songs one request may name.
	Batch = 25
	first = "0" // of several measurements of a song
)

// Sound is what was measured. It's empty for a song that isn't in the archive.
type Sound struct {
	Moods map[string]float64 `json:"moods,omitempty"` // how sure it is of each, from 0 to 1
	BPM   float64            `json:"bpm,omitempty"`
}

// models maps the names of its classifiers to the mood that they look for.
var models = map[string]string{
	"mood_aggressive": "aggressive", "mood_happy": "happy", "mood_party": "party", "mood_relaxed": "relaxed", "mood_sad": "sad", "danceability": "danceable",
}

// Client talks to AcousticBrainz.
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
	return func(c *Client) { c.base, c.line = base, polite.New("AcousticBrainz", 0, 1) }
}

// New returns a client.
func New(userAgent string, opts ...Option) *Client {
	c := &Client{http: &http.Client{Timeout: timeout}, line: polite.New("AcousticBrainz", interval, attempts), base: defaultBase, userAgent: userAgent}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Sounds looks up to Batch recordings up. Every id has an entry in the result.
func (c *Client) Sounds(ctx context.Context, recordings []string) (map[string]Sound, error) {
	var low map[string]map[string]struct {
		Rhythm struct {
			BPM float64 `json:"bpm"`
		} `json:"rhythm"`
	}
	if err := c.get(ctx, "low-level", url.Values{"features": {"rhythm.bpm"}}, recordings, &low); err != nil {
		return nil, err
	}
	var high map[string]map[string]struct {
		Models map[string]struct {
			All map[string]float64 `json:"all"`
		} `json:"highlevel"`
	}
	if err := c.get(ctx, "high-level", url.Values{}, recordings, &high); err != nil {
		return nil, err
	}
	out := make(map[string]Sound, len(recordings))
	for _, id := range recordings {
		s := Sound{BPM: low[id][first].Rhythm.BPM}
		for model, m := range high[id][first].Models {
			if mood := models[model]; mood != "" {
				if s.Moods == nil {
					s.Moods = map[string]float64{}
				}
				s.Moods[mood] = m.All[mood]
			}
		}
		out[id] = s
	}
	return out, nil
}

// get reads an answer. Next to the songs it holds a table of ids, which is empty
// for us and doesn't look like a song.
func (c *Client) get(ctx context.Context, path string, q url.Values, recordings []string, out any) error {
	q.Set("recording_ids", strings.Join(recordings, ";"))
	body, err := c.line.JSON(ctx, c.http, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path+"?"+q.Encode(), http.NoBody)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.userAgent)
		return req, nil
	})
	if err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(body, &all); err != nil {
		return fmt.Errorf("read AcousticBrainz answer: %w", err)
	}
	delete(all, "mbid_mapping")
	if body, err = json.Marshal(all); err != nil {
		return fmt.Errorf("read AcousticBrainz answer: %w", err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("read AcousticBrainz answer: %w", err)
	}
	return nil
}
