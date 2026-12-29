package login

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/sleeve/internal/store"
)

// provider is an OpenID Connect provider that signs everybody in at once, as
// tsidp does.
type provider struct {
	*httptest.Server
	claims    map[string]any // what the next token says; may replace the defaults
	key       *rsa.PrivateKey
	challenge string
	nonce     string
	refuse    bool
}

func enc(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newProvider(t *testing.T) *provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &provider{key: key}
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token", "jwks_uri": p.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1", "n": enc(key.N.Bytes()), "e": enc(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		p.nonce, p.challenge = q.Get("nonce"), q.Get("code_challenge")
		back := url.Values{"state": {q.Get("state")}, "code": {"the-code"}}
		if p.refuse {
			back = url.Values{"state": {q.Get("state")}, "error": {"access_denied"}}
		}
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+back.Encode(), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		id, secret, _ := r.BasicAuth()
		if r.FormValue("code") != "the-code" || enc(sum[:]) != p.challenge || id != "sleeve" || secret != "secret" {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		claims := map[string]any{"iss": p.URL, "aud": "sleeve", "sub": "42", "nonce": p.nonce, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix()}
		maps.Copy(claims, p.claims)
		body, err := json.Marshal(claims)
		if err != nil {
			t.Error(err)
		}
		signed := enc([]byte(`{"alg":"RS256","kid":"1"}`)) + "." + enc(body)
		digest := sha256.Sum256([]byte(signed))
		sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		if err != nil {
			t.Error(err)
		}
		answer(w, map[string]any{"access_token": "x", "token_type": "Bearer", "id_token": signed + "." + enc(sig)})
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

// site is a page behind the sign-in.
type site struct {
	*httptest.Server
	db *store.Store
}

func newSite(t *testing.T, p *provider, groups, users []string) *site {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "sleeve.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var l *Login
	s := &site{db: db, Server: httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/auth/") {
			l.ServeHTTP(w, r)
			return
		}
		who, err := l.Who(r)
		if err != nil {
			t.Error(err)
		}
		if who == "" {
			l.Ask(w, r)
			return
		}
		_, _ = io.WriteString(w, "hello "+who+" at "+r.URL.RequestURI())
	}))}
	t.Cleanup(s.Close)
	l, err = New(Config{Issuer: p.URL, ClientID: "sleeve", ClientSecret: "secret", Origins: []string{s.URL}, Groups: groups, Users: users}, db, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newBrowser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

func do(t *testing.T, c *http.Client, method, address string, header ...string) (int, string) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, address, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	resp, err := c.Do(r)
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

func TestWhoGetsIn(t *testing.T) {
	groups, users := []string{"sleeve-users"}, []string{"ines@example.com", "otto"}
	for name, tt := range map[string]struct {
		claims map[string]any
		want   int
	}{
		"a member of the group":          {map[string]any{"email": "a@example.com", "groups": []string{"x", "sleeve-users"}}, 200},
		"a member of another group":      {map[string]any{"email": "a@example.com", "groups": []string{"sleeve"}}, 403},
		"a listed address":               {map[string]any{"email": "Ines@example.com"}, 200},
		"a listed user name":             {map[string]any{"preferred_username": "otto"}, 200},
		"a listed address, not verified": {map[string]any{"email": "ines@example.com", "email_verified": false}, 403},
		"nobody we know":                 {map[string]any{"email": "eve@example.com"}, 403},
		"a token for another program":    {map[string]any{"email": "ines@example.com", "aud": "jellyfin"}, 502},
		"a token of another provider":    {map[string]any{"email": "ines@example.com", "iss": "https://evil.example"}, 502},
		"a token that ran out":           {map[string]any{"email": "ines@example.com", "exp": time.Now().Add(-time.Hour).Unix()}, 502},
		"a token of another sign-in":     {map[string]any{"email": "ines@example.com", "nonce": "old"}, 502},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProvider(t)
			p.claims = tt.claims
			s, b := newSite(t, p, groups, users), newBrowser(t)
			code, body := do(t, b, http.MethodGet, s.URL+"/history?q=a%20b")
			if code != tt.want {
				t.Fatalf("got %d: %s", code, body)
			}
			if tt.want == http.StatusOK && !strings.HasSuffix(body, " at /history?q=a%20b") {
				t.Errorf("came back to the wrong place: %s", body)
			}
			if tt.want != http.StatusOK {
				p.claims = map[string]any{"email": "eve@example.com"}
				if code, _ := do(t, b, http.MethodGet, s.URL+"/"); code == http.StatusOK {
					t.Error("got in afterwards")
				}
			}
		})
	}
}

func TestSignedOutStaysOut(t *testing.T) {
	p := newProvider(t)
	p.claims = map[string]any{"email": "ines@example.com"}
	s, b := newSite(t, p, nil, []string{"ines@example.com"}), newBrowser(t)
	if code, body := do(t, b, http.MethodGet, s.URL+"/"); code != http.StatusOK {
		t.Fatalf("sign in: %d %s", code, body)
	}
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	stolen := b.Jar.Cookies(u)
	if code, _ := do(t, b, http.MethodPost, s.URL+EndPath, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example"); code != http.StatusForbidden {
		t.Errorf("another site could sign you out: %d", code)
	}
	if code, _ := do(t, b, http.MethodPost, s.URL+EndPath); code != http.StatusNoContent {
		t.Errorf("sign out: %d", code)
	}
	p.refuse = true
	b.Jar.SetCookies(u, stolen)
	if code, _ := do(t, b, http.MethodGet, s.URL+"/"); code != http.StatusForbidden {
		t.Errorf("the old cookie still works: %d", code)
	}
}

func TestCallbackNeedsItsOwnBrowser(t *testing.T) {
	p := newProvider(t)
	p.claims = map[string]any{"email": "ines@example.com"}
	s := newSite(t, p, nil, []string{"ines@example.com"})
	attacker := newBrowser(t)
	var link string
	attacker.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		if r.URL.Path == CallbackPath {
			link = r.URL.String()
			return http.ErrUseLastResponse
		}
		return nil
	}
	do(t, attacker, http.MethodGet, s.URL+"/")
	if link == "" {
		t.Fatal("no callback")
	}
	if code, _ := do(t, newBrowser(t), http.MethodGet, link); code != http.StatusBadRequest {
		t.Errorf("somebody else's link: %d", code)
	}
	if code, _ := do(t, attacker, http.MethodGet, link); code != http.StatusBadRequest {
		t.Errorf("a link that was used: %d", code)
	}
	if code, _ := do(t, newBrowser(t), http.MethodGet, s.URL+CallbackPath); code != http.StatusBadRequest {
		t.Errorf("no attempt at all: %d", code)
	}
}

func TestStartsWithoutProvider(t *testing.T) {
	p := newProvider(t)
	s := newSite(t, p, nil, []string{"ines@example.com"})
	p.Close()
	if code, body := do(t, newBrowser(t), http.MethodGet, s.URL+"/"); code != http.StatusBadGateway || !strings.Contains(body, "Try again") {
		t.Errorf("got %d: %s", code, body)
	}
}

func TestSessionsEnd(t *testing.T) {
	s := newSite(t, newProvider(t), nil, []string{"ines@example.com"})
	if err := s.db.SaveSession(t.Context(), hash("old"), "ines@example.com", time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if who, err := s.db.Session(t.Context(), hash("old")); err != nil || who != "" {
		t.Errorf("got %q, %v", who, err)
	}
}

func TestLocal(t *testing.T) {
	for to, want := range map[string]string{
		"/inbox/12?a=b": "/inbox/12?a=b", "": "/", "inbox": "/", "https://evil.example": "/", "//evil.example": "/", `/\evil.example`: "/",
		"/\t/evil.example": "/", "/auth/logout": "/", "/api/state": "/",
	} {
		if got := local(to); got != want {
			t.Errorf("local(%q) = %q, want %q", to, got, want)
		}
	}
}

func TestSettings(t *testing.T) {
	good := Config{Issuer: "https://idp.example", ClientID: "a", ClientSecret: "b", Origins: []string{"https://sleeve.example"}, Groups: []string{"g"}}
	for name, tt := range map[string]struct {
		change func(*Config)
		ok     bool
	}{
		"complete":        {func(*Config) {}, true},
		"no secret":       {func(c *Config) { c.ClientSecret = "" }, false},
		"no issuer":       {func(c *Config) { c.Issuer = "" }, false},
		"no address":      {func(c *Config) { c.Origins = nil }, false},
		"a bad address":   {func(c *Config) { c.Origins = []string{"sleeve.example"} }, false},
		"nobody comes in": {func(c *Config) { c.Groups = nil }, false},
	} {
		t.Run(name, func(t *testing.T) {
			c := good
			tt.change(&c)
			if l, err := New(c, nil, slog.New(slog.DiscardHandler)); (err == nil) != tt.ok {
				t.Errorf("got %v", err)
			} else if tt.ok && !l.cookie("session", "x", time.Hour).Secure {
				t.Error("the cookie travels without TLS")
			}
		})
	}
}

func TestBrokenDatabase(t *testing.T) {
	p := newProvider(t)
	p.claims = map[string]any{"email": "ines@example.com"}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "sleeve.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	var l *Login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { l.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	if l, err = New(Config{Issuer: p.URL, ClientID: "sleeve", ClientSecret: "secret", Origins: []string{srv.URL}, Users: []string{"ines@example.com"}}, db, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	b := newBrowser(t)
	if code, body := do(t, b, http.MethodGet, srv.URL+StartPath); code != http.StatusInternalServerError || !strings.Contains(body, "remember you") {
		t.Errorf("sign in: %d %s", code, body)
	}
	if code, _ := do(t, b, http.MethodPost, srv.URL+EndPath, "Cookie", "sleeve-session=x"); code != http.StatusInternalServerError {
		t.Errorf("sign out: %d", code)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	r.Header.Set("Cookie", "sleeve-session=x")
	if who, err := l.Who(r); err == nil || who != "" {
		t.Errorf("got %q, %v", who, err)
	}
}

func TestTooManyAttempts(t *testing.T) {
	l := &Login{attempts: map[string]attempt{}}
	for i := range maxAttempts {
		if !l.remember(strconv.Itoa(i), attempt{until: time.Now().Add(time.Minute)}) {
			t.Fatalf("refused attempt %d", i)
		}
	}
	if l.remember("one more", attempt{until: time.Now().Add(time.Minute)}) {
		t.Error("remembers without a limit")
	}
	for s, a := range l.attempts {
		a.until = time.Now().Add(-time.Second)
		l.attempts[s] = a
	}
	if _, ok := l.take("1"); ok {
		t.Error("an old attempt still counts")
	}
	if !l.remember("later", attempt{until: time.Now().Add(time.Minute)}) || len(l.attempts) != 1 {
		t.Errorf("old attempts stay: %d", len(l.attempts))
	}
}

func TestReturnsToTheAddressInUse(t *testing.T) {
	l := &Login{cfg: Config{Origins: []string{"https://sleeve.example/", "https://music.example"}}}
	for host, want := range map[string]string{"music.example": "https://music.example", "sleeve.example": "https://sleeve.example", "evil.example": "https://sleeve.example"} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		r.Host = host
		if got := l.origin(r); got != want {
			t.Errorf("%s returns to %s, want %s", host, got, want)
		}
	}
}
