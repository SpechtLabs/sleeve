package match

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/sleeve/internal/musicbrainz"
)

type memory map[string][]byte

func (m memory) Answer(_ context.Context, key string) ([]byte, bool, error) {
	body, ok := m[key]
	return body, ok, nil
}

func (m memory) SaveAnswer(_ context.Context, key string, body []byte) error {
	m[key] = body
	return nil
}

// concert answers that a recording is only on a live album, and that nobody
// knows another recording of the song.
func concert(t *testing.T, millis int) *Matcher {
	t.Helper()
	const release = `{"id":"rel","title":"Slow Water on Stage","status":"Official",
		"artist-credit":[{"name":"Odile Marrow","artist":{"id":"a","name":"Odile Marrow"}}],
		"release-group":{"id":"grp","title":"Slow Water on Stage","primary-type":"Album","secondary-types":["Live"]},
		"media":[{"position":1,"format":"CD","tracks":[{"position":1,"title":"Slow Water","length":%d,"recording":{"id":"rec","title":"Slow Water","length":%d}}]}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "recording/rec"):
			_, _ = fmt.Fprintf(w, `{"id":"rec","title":"Slow Water","length":%d}`, millis)
		case strings.Contains(r.URL.Path, "release/"):
			_, _ = fmt.Fprintf(w, release, millis, millis)
		case strings.Contains(r.URL.Path, "release"):
			_, _ = fmt.Fprintf(w, `{"releases":[`+release+`]}`, millis, millis)
		default:
			_, _ = fmt.Fprint(w, `{"recordings":[]}`)
		}
	}))
	t.Cleanup(srv.Close)
	return &Matcher{MB: musicbrainz.New(memory{}, "sleeve-test", musicbrainz.WithBase(srv.URL+"/"), musicbrainz.WithInterval(time.Millisecond), musicbrainz.WithAttempts(1))}
}

func TestAConcertOfAnotherLengthIsNoHome(t *testing.T) {
	s := &Song{Names: Names{"Odile Marrow", "Slow Water"}, Recording: "rec", Seconds: 200}
	if spot, err := concert(t, 211_000).Home(t.Context(), s, nil); err != nil || spot != nil {
		t.Errorf("the record went to a concert: %+v, %v", spot, err)
	}
	if spot, err := concert(t, 200_000).Home(t.Context(), s, nil); err != nil || spot == nil {
		t.Errorf("the concert itself isn't found: %+v, %v", spot, err)
	}
}

func TestASamplerIsNoHome(t *testing.T) {
	r := &musicbrainz.Release{ArtistCredit: []musicbrainz.Credit{{Name: "Various Artists"}}}
	r.ReleaseGroup.PrimaryType = "Album"
	r.ReleaseGroup.SecondaryTypes = []string{"Soundtrack"}
	if got := rankOf(r, &Song{Names: Names{"Odile Marrow", "Slow Water"}}, true); got != nowhere {
		t.Errorf("rank %d", got)
	}
}
