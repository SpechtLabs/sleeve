package acousticbrainz

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/spechtlabs/sleeve/internal/music"
)

func TestSounds(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Get("recording_ids") != "a;b" || r.Header.Get("User-Agent") != "sleeve-test" {
			t.Errorf("wrong request: %v %v", q, r.Header)
		}
		switch r.URL.Path {
		case "/low-level":
			_, _ = fmt.Fprint(w, `{"a":{"0":{"rhythm":{"bpm":96.4}}},"mbid_mapping":{}}`)
		case "/high-level":
			_, _ = fmt.Fprint(w, `{"a":{"0":{"highlevel":{
				"mood_sad":{"all":{"sad":0.9,"not_sad":0.1},"value":"sad"},
				"danceability":{"all":{"danceable":0.2,"not_danceable":0.8}},
				"timbre":{"all":{"bright":1}}}}},"mbid_mapping":{"x":"a"}}`)
		}
	}))
	defer s.Close()
	got, err := New("sleeve-test", WithBase(s.URL+"/")).Sounds(t.Context(), []string{"a", "b"})
	want := map[string]Sound{"a": {BPM: 96.4, Moods: map[string]float64{"sad": 0.9, "danceable": 0.2}}, "b": {}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestSoundsWhileTheArchiveIsDown(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	c := New("sleeve-test", WithBase(s.URL+"/"))
	if _, err := c.Sounds(t.Context(), []string{"a"}); err == nil || errors.Is(err, music.ErrUnreachable) {
		t.Errorf("a page that's gone: %v", err)
	}
	s.Close()
	if _, err := c.Sounds(t.Context(), []string{"a"}); !errors.Is(err, music.ErrUnreachable) {
		t.Errorf("a server that's gone: %v", err)
	}
}
