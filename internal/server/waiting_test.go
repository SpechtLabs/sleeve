package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/spechtlabs/sleeve/internal/server"
)

func TestWaitingShowsProgressAndThenThePage(t *testing.T) {
	w := &server.Waiting{}
	srv := httptest.NewServer(w)
	t.Cleanup(srv.Close)
	if code, body := ask(t, "GET", srv.URL+"/", ""); code != http.StatusServiceUnavailable || !strings.Contains(body, "Looking for songs") {
		t.Errorf("before counting: %d %s", code, body)
	}
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() { w.Progress(i+1, 200) })
	}
	wg.Wait()
	if code, body := ask(t, "GET", srv.URL+"/albums", ""); code != http.StatusServiceUnavailable || !strings.Contains(body, "40 of 200 songs") {
		t.Errorf("while reading: %d %s", code, body)
	}
	if code, body := ask(t, "GET", srv.URL+"/api/state", ""); code != http.StatusServiceUnavailable || !strings.Contains(body, `"error"`) {
		t.Errorf("the API while reading: %d %s", code, body)
	}
	if code, body := ask(t, "GET", srv.URL+"/healthz", ""); code != http.StatusOK || !strings.Contains(body, "40 of 200") {
		t.Errorf("health while reading: %d %s", code, body)
	}
	w.Ready(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("the page")) }))
	if code, body := ask(t, "GET", srv.URL+"/", ""); code != http.StatusOK || body != "the page" {
		t.Errorf("afterwards: %d %s", code, body)
	}
}
