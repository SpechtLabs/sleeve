package acoustid

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spechtlabs/sleeve/internal/music"
)

type memory map[string][]byte

func (m memory) Answer(_ context.Context, k string) ([]byte, bool, error) {
	b, ok := m[k]
	return b, ok, nil
}

func (m memory) SaveAnswer(_ context.Context, k string, b []byte) error {
	m[k] = b
	return nil
}

func TestLookupSendsBothKeys(t *testing.T) {
	asked := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.Header.Get("Acoustid-App-Key") != "app" || r.FormValue("client") != "" || r.FormValue("fingerprint") != "AQ" {
			t.Errorf("wrong request: %v %v", r.Header, r.Form)
		}
		if r.Header.Get("Acoustid-User-Key") != "me" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"status":"error","error":{"code":21,"message":"user key required"}}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"status":"ok","results":[{"score":0.9,"recordings":[{"id":"r","title":"Zombie"}]}]}`)
	}))
	defer s.Close()
	file := func(n string) *music.File { return &music.File{SHA256: n, Fingerprint: "AQ", Duration: 3} }

	c := New(memory{}, "app", "me", WithBase(s.URL+"/"))
	for range 2 {
		if hits, err := c.Lookup(t.Context(), file("1")); err != nil || len(hits) != 1 || hits[0].Title != "Zombie" {
			t.Fatalf("%v: %v", hits, err)
		}
	}
	if asked != 1 {
		t.Errorf("asked %d times for one song", asked)
	}

	c, asked = New(memory{}, "app", "", WithBase(s.URL+"/")), 0
	for _, n := range []string{"1", "2", "3"} {
		if _, err := c.Lookup(t.Context(), file(n)); !errors.Is(err, ErrKey) {
			t.Errorf("without a user key: %v", err)
		}
	}
	if asked != 1 {
		t.Errorf("asked %d times with refused keys", asked)
	}
}
