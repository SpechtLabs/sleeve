package itunes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spechtlabs/sleeve/internal/music"
)

type memory map[string][]byte

func (m memory) Answer(_ context.Context, key string) ([]byte, bool, error) {
	b, ok := m[key]
	return b, ok, nil
}

func (m memory) SaveAnswer(_ context.Context, key string, body []byte) error {
	m[key] = body
	return nil
}

func TestSongs(t *testing.T) {
	asked := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if q := r.URL.Query(); q.Get("term") != "Odile Marrow Slow Water" || q.Get("country") != "de" || strings.Contains(r.Header.Get("User-Agent"), "sleeve") {
			t.Errorf("wrong request: %v %v", q, r.Header)
		}
		_, _ = fmt.Fprint(w, `{"resultCount":1,"results":[{"artistName":"Odile Marrow","trackName":"Slow Water","collectionName":"Glasshouse Weather","trackTimeMillis":201000,"trackNumber":2,"discNumber":1,"artworkUrl100":"https://example.org/x.jpg"}]}`)
	}))
	defer s.Close()
	kept := memory{}
	c := New(kept, "DE", WithBase(s.URL+"/"))
	for range 2 {
		got, err := c.Songs(t.Context(), "Odile Marrow", "Slow Water")
		if err != nil || len(got) != 1 || got[0].Album != "Glasshouse Weather" || got[0].Track != 2 || got[0].Length != 201000 {
			t.Fatalf("%+v, %v", got, err)
		}
	}
	if asked != 1 {
		t.Errorf("asked %d times", asked)
	}
	for _, b := range kept {
		if strings.Contains(string(b), "example.org") {
			t.Errorf("keeps the picture: %s", b)
		}
	}
}

func TestSongsWhileTheStoreRefuses(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }))
	defer s.Close()
	if _, err := New(memory{}, "de", WithBase(s.URL+"/")).Songs(t.Context(), "a", "b"); !errors.Is(err, music.ErrUnreachable) {
		t.Error(err)
	}
}

func TestReleased(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/lookup" || r.URL.Query().Get("id") != "42" {
			t.Errorf("wrong request: %v", r.URL)
		}
		_, _ = fmt.Fprint(w, `{"results":[{"collectionId":42,"releaseDate":"2013-01-07T08:00:00Z"}]}`)
	}))
	defer s.Close()
	if day, err := New(memory{}, "de", WithBase(s.URL+"/")).Released(t.Context(), 42); err != nil || day != "2013-01-07T08:00:00Z" {
		t.Errorf("%q, %v", day, err)
	}
}
