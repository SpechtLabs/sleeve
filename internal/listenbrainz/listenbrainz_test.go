package listenbrainz

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/spechtlabs/sleeve/internal/music"
)

func TestGenres(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs []string `json:"recording_mbids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.IDs) != 2 || r.Header.Get("User-Agent") != "sleeve-test" || r.Header.Get("Authorization") != "" {
			t.Errorf("wrong request: %v %v %v", in, r.Header, err)
		}
		_, _ = fmt.Fprint(w, `{"a":{"tag":{
			"recording":[{"tag":"dream pop","genre_mbid":"g","count":2},{"tag":"seen live","count":9}],
			"release_group":[{"tag":"pop","genre_mbid":"g","count":4}],
			"artist":[{"tag":"rock","genre_mbid":"g","count":1,"artist_mbid":"x"}]}}}`)
	}))
	defer s.Close()
	got, err := New("sleeve-test", WithBase(s.URL+"/")).Genres(t.Context(), []string{"a", "b"})
	want := map[string]Genres{"a": {Song: []Genre{{"dream pop", 2}}, Album: []Genre{{"pop", 4}}, Artist: []Genre{{"rock", 1}}}, "b": {}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestGenresWhileTheServiceIsDown(t *testing.T) {
	status := http.StatusBadGateway
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer s.Close()
	c := New("sleeve-test", WithBase(s.URL+"/"))
	if _, err := c.Genres(t.Context(), []string{"a"}); !errors.Is(err, music.ErrUnreachable) {
		t.Errorf("a broken gateway: %v", err)
	}
	status = http.StatusBadRequest
	if _, err := c.Genres(t.Context(), []string{"a"}); err == nil || errors.Is(err, music.ErrUnreachable) {
		t.Errorf("a refusal: %v", err)
	}
}
