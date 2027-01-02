package server_test

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/cover"
	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/login"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/server"
	"github.com/spechtlabs/sleeve/internal/store"
)

func start(t *testing.T, users ...string) string {
	t.Helper()
	return startIn(t, t.TempDir(), users...)
}

func startIn(t *testing.T, root string, users ...string) string {
	t.Helper()
	return startWith(t, root, server.Config{Users: users, Version: "test"}, nil)
}

// startWith also sets up a sign-in, if there's one.
func startWith(t *testing.T, root string, cfg server.Config, signIn *login.Config) string {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(root, "sleeve.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e, err := engine.New(engine.Config{Library: filepath.Join(root, "Music"), Work: filepath.Join(root, "work"), Workers: 1}, db,
		musicbrainz.New(db, "test", musicbrainz.Offline()), acoustid.New(db, "", ""), cover.New(db, "test", true), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if signIn != nil {
		if cfg.Login, err = login.New(*signIn, db, slog.New(slog.DiscardHandler)); err != nil {
			t.Fatal(err)
		}
		if err := db.SaveSession(t.Context(), hashOf("a-session"), "ines@example.com", time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	h, err := server.New(cfg, e, http.NotFoundHandler(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func ask(t *testing.T, method, url, body string, header ...string) (int, string) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func TestOnlyKnownUsers(t *testing.T) {
	url := start(t, "ines@example.com")
	if code, _ := ask(t, "GET", url+"/api/state", ""); code != http.StatusForbidden {
		t.Errorf("without a user: %d", code)
	}
	if code, _ := ask(t, "GET", url+"/api/state", "", "Tailscale-User-Login", "someone@example.com"); code != http.StatusForbidden {
		t.Errorf("a stranger: %d", code)
	}
	if code, _ := ask(t, "GET", url+"/api/state", "", "Tailscale-User-Login", "ines@example.com"); code != http.StatusOK {
		t.Errorf("the owner: %d", code)
	}
	if code, _ := ask(t, "GET", url+"/healthz", ""); code != http.StatusOK {
		t.Errorf("health: %d", code)
	}
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestSignIn(t *testing.T) {
	url := startWith(t, t.TempDir(), server.Config{Users: []string{"ines@example.com"}, Version: "test"}, &login.Config{
		Issuer: "https://idp.example", ClientID: "sleeve", ClientSecret: "secret", Origins: []string{"https://sleeve.example"}, Users: []string{"ines@example.com"},
	})
	if code, _ := ask(t, "GET", url+"/api/state", "", "Tailscale-User-Login", "ines@example.com"); code != http.StatusUnauthorized {
		t.Errorf("the header alone still opens it: %d", code)
	}
	if code, _ := ask(t, "GET", url+"/api/events", ""); code != http.StatusUnauthorized {
		t.Errorf("events without a session: %d", code)
	}
	if code, body := ask(t, "GET", url+"/api/state", "", "Cookie", "__Host-sleeve-session=a-session"); code != http.StatusOK || !strings.Contains(body, `"user":"ines@example.com"`) {
		t.Errorf("with a session: %d %s", code, body)
	}
	if code, _ := ask(t, "GET", url+"/healthz", ""); code != http.StatusOK {
		t.Errorf("health: %d", code)
	}
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url+"/inbox?x=1", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Accept", "text/html,*/*")
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/auth/login?to=%2Finbox%3Fx%3D1" {
		t.Errorf("the page without a session: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestOtherSitesCannotAct(t *testing.T) {
	url := start(t)
	if code, _ := ask(t, "POST", url+"/api/attic/delete", `{"paths":[]}`, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example"); code != http.StatusForbidden {
		t.Errorf("a request from another site: %d", code)
	}
	if code, body := ask(t, "POST", url+"/api/attic/delete", `{"paths":[]}`, "Sec-Fetch-Site", "same-origin"); code != http.StatusOK {
		t.Errorf("our own page: %d %s", code, body)
	}
}

func TestUpload(t *testing.T) {
	url := start(t)
	code, body := ask(t, "POST", url+"/api/drops", `{"name":"Rip","files":[{"path":"Rip/a.flac","size":3}]}`)
	var made struct {
		ID   int64    `json:"id"`
		Have []string `json:"have"`
	}
	if err := json.Unmarshal([]byte(body), &made); err != nil || code != http.StatusOK || made.ID == 0 || made.Have == nil {
		t.Fatalf("announce: %d %s", code, body)
	}
	if code, body := ask(t, "PUT", url+"/api/drops/1/file?path=Rip/a.flac", "abc"); code != http.StatusNoContent {
		t.Fatalf("send: %d %s", code, body)
	}
	if code, body := ask(t, "PUT", url+"/api/drops/1/file?path=../a.flac", "abc"); code != http.StatusConflict {
		t.Errorf("outside: %d %s", code, body)
	}
	if code, body := ask(t, "POST", url+"/api/drops/1/complete", ""); code != http.StatusNoContent {
		t.Fatalf("complete: %d %s", code, body)
	}
	if code, _ := ask(t, "PUT", url+"/api/drops/1/file?path=Rip/b.flac", "abc"); code != http.StatusConflict {
		t.Errorf("after the end: %d", code)
	}
	if code, body := ask(t, "GET", url+"/api/state", ""); code != http.StatusOK || !strings.Contains(body, `"state":"waiting"`) {
		t.Errorf("state: %d %s", code, body)
	}
}

func TestFilesOnTheServerStayPrivate(t *testing.T) {
	url := start(t)
	for _, q := range []string{"audio?track=../sleeve.db", "audio?attic=../../sleeve.db", "audio?file=1", "cover?dir=..", "cover?dir=/etc", "audio"} {
		if code, _ := ask(t, "GET", url+"/api/"+q, ""); code != http.StatusNotFound {
			t.Errorf("%s: %d", q, code)
		}
	}
}

func TestListsAreNeverNull(t *testing.T) {
	url := start(t)
	for _, p := range []string{"inbox", "rules", "history", "attic", "library", "rules/preview?pattern=abc", "history?q=a%25b"} {
		if code, body := ask(t, "GET", url+"/api/"+p, ""); code != http.StatusOK || strings.TrimSpace(body) != "[]" {
			t.Errorf("%s: %d %s", p, code, body)
		}
	}
}

func TestPictureInTheAttic(t *testing.T) {
	root := t.TempDir()
	url := startIn(t, root)
	dir := filepath.Join(root, "work", "attic", "000001")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "sleeve.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, name := range []string{"Booklet.JPG", "notes.txt"} {
		if _, err := db.ExecContext(t.Context(), "INSERT INTO attic (path, was, why, title, drop_id, size, created) VALUES (?, '', '', '', 1, 1, 1)", "000001/"+name); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("\xff\xd8\xffpicture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := ask(t, "GET", url+"/api/cover?attic=000001/Booklet.JPG", ""); code != http.StatusOK || !strings.HasSuffix(body, "picture") {
		t.Errorf("picture: %d", code)
	}
	if code, _ := ask(t, "GET", url+"/api/cover?attic=000001/notes.txt", ""); code != http.StatusNotFound {
		t.Errorf("text: %d", code)
	}
}

func TestLibraryAnswersInSentences(t *testing.T) {
	url := start(t)
	for _, c := range []struct{ name, path, body string }{
		{"a song that's gone", "edit", `{"steps":[{"songs":["No/Such/01 - Song.flac"],"set":{"year":"1999"}}],"try":true}`},
		{"no songs", "edit", `{"steps":[]}`},
		{"a way out of the library", "edit", `{"steps":[{"songs":["../../etc/passwd"],"set":{"year":"1999"}}]}`},
		{"a cover for nothing", "cover", `{"songs":["No/Such/01 - Song.flac"],"picture":"AAAA"}`},
		{"artists of nothing", "artists", `{"songs":["No/Such/01 - Song.flac"]}`},
		{"singles that are gone", "albums", `{"songs":["No/Such/01 - Song.flac"]}`},
		{"a link to somewhere else", "compare", `{"songs":["No/Such/01 - Song.flac"],"link":"https://example.com/release/1"}`},
		{"a link without songs", "link", `{"songs":[],"link":"https://musicbrainz.org/release/0f0f0f0f-0000-4000-8000-000000000000","only":[]}`},
	} {
		code, body := ask(t, "POST", url+"/api/library/"+c.path, c.body)
		if code < 400 || code >= 500 || !strings.Contains(body, `"error"`) {
			t.Errorf("%s: %d %s", c.name, code, body)
		}
		t.Log(c.name, code, strings.TrimSpace(body))
	}
	if code, _ := ask(t, "POST", url+"/api/library/edit", `{"steps":[]}`, "Sec-Fetch-Site", "cross-site"); code != http.StatusForbidden {
		t.Errorf("another site may edit: %d", code)
	}
}

func TestCheckTheInboxAgain(t *testing.T) {
	url := start(t)
	if code, body := ask(t, "POST", url+"/api/inbox/again", ""); code != http.StatusOK || strings.TrimSpace(body) != `{"files":0}` {
		t.Errorf("%d %s", code, body)
	}
}
