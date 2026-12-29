// Package login signs people in with an OpenID Connect provider and remembers
// them with a cookie.
package login

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	// StartPath begins a sign-in. The parameter `to` says where to go afterwards.
	StartPath = "/auth/login"
	// CallbackPath is where the provider sends people back to.
	CallbackPath = "/auth/callback"
	// EndPath signs out, with a POST.
	EndPath = "/auth/logout"

	sessionLife = 30 * 24 * time.Hour
	// attemptLife is how long somebody may take at the provider.
	attemptLife = 10 * time.Minute
	maxAttempts = 1000
	timeout     = 15 * time.Second

	again = "Try again"
)

// Config names the provider and who may come in.
type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// Origins are the addresses of the page. A sign-in returns to the one it
	// started at, or to the first.
	Origins []string
	// Groups and Users may use the page: anybody whose token has one of the
	// groups, or one of the names as its email or preferred_username.
	Groups []string
	Users  []string
}

// Sessions remembers who signed in.
type Sessions interface {
	SaveSession(ctx context.Context, key, name string, until time.Time) error
	Session(ctx context.Context, key string) (string, error)
	EndSession(ctx context.Context, key string) error
}

// Login answers everything under /auth/.
type Login struct {
	sessions Sessions
	log      *slog.Logger
	mux      *http.ServeMux
	attempts map[string]attempt
	provider *oidc.Provider
	cfg      Config
	secure   bool
	mu       sync.Mutex // guards attempts and provider
}

// attempt is a sign-in that is under way.
type attempt struct {
	until    time.Time
	nonce    string
	verifier string
	to       string
	origin   string
}

// ErrConfig says which setting is missing or wrong.
var ErrConfig = errors.New("sign-in isn't set up completely")

var (
	errNoToken     = errors.New("the answer has no ID token")
	errOtherSignIn = errors.New("the ID token belongs to another sign-in")
	errNobody      = errors.New("the ID token names nobody")
)

// New checks the settings. It doesn't contact the provider, so that sleeve
// also starts while the provider is down.
func New(cfg Config, sessions Sessions, log *slog.Logger) (*Login, error) {
	switch {
	case cfg.Issuer == "" || cfg.ClientID == "" || cfg.ClientSecret == "":
		return nil, fmt.Errorf("%w: the issuer, the client ID and the client secret belong together", ErrConfig)
	case len(cfg.Origins) == 0:
		return nil, fmt.Errorf("%w: the address of the page is missing", ErrConfig)
	case len(cfg.Groups) == 0 && len(cfg.Users) == 0:
		return nil, fmt.Errorf("%w: nobody is allowed in", ErrConfig)
	}
	secure := true
	for _, o := range cfg.Origins {
		u, err := url.Parse(o)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.Trim(u.Path, "/") != "" {
			return nil, fmt.Errorf("%w: %q isn't the address of a page", ErrConfig, o)
		}
		secure = secure && u.Scheme == "https"
	}
	l := &Login{cfg: cfg, sessions: sessions, log: log, secure: secure, attempts: map[string]attempt{}, mux: http.NewServeMux()}
	guard := http.NewCrossOriginProtection()
	for _, o := range cfg.Origins {
		if err := guard.AddTrustedOrigin(strings.TrimSuffix(o, "/")); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrConfig, err)
		}
	}
	l.mux.HandleFunc("GET "+StartPath, l.start)
	l.mux.HandleFunc("GET "+CallbackPath, l.callback)
	l.mux.Handle("POST "+EndPath, guard.Handler(http.HandlerFunc(l.end)))
	l.mux.HandleFunc("GET "+EndPath, func(w http.ResponseWriter, _ *http.Request) {
		show(w, http.StatusOK, page{Title: "You're signed out", Text: "sleeve carries on with its work.", Link: "Sign in again"})
	})
	return l, nil
}

func (l *Login) ServeHTTP(w http.ResponseWriter, r *http.Request) { l.mux.ServeHTTP(w, r) }

// Who returns the name of the person who asks, or nothing.
func (l *Login) Who(r *http.Request) (string, error) {
	c, err := r.Cookie(l.cookieName("session"))
	if err != nil {
		return "", nil //nolint:nilerr // no cookie means nobody is signed in
	}
	return l.sessions.Session(r.Context(), hash(c.Value))
}

// Ask sends the browser to the provider and later back to this address.
func (l *Login) Ask(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, StartPath+"?to="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
}

func (l *Login) start(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	origin := l.origin(r)
	config, _, err := l.client(r.Context(), origin)
	if err != nil {
		l.log.ErrorContext(r.Context(), "can't reach the sign-in service", slog.String("issuer", l.cfg.Issuer), slog.Any("error", err))
		show(w, http.StatusBadGateway, page{Title: "The sign-in service doesn't answer", Text: "sleeve can't check who you are at the moment. Your music and the work in progress aren't affected.", Link: again})
		return
	}
	state, a := rand.Text(), attempt{nonce: rand.Text(), verifier: oauth2.GenerateVerifier(), to: local(r.URL.Query().Get("to")), origin: origin, until: time.Now().Add(attemptLife)}
	if !l.remember(state, a) {
		show(w, http.StatusTooManyRequests, page{Title: "Too many sign-ins at once", Text: "Wait a few minutes, then try again.", Link: again})
		return
	}
	// Ties the attempt to this browser. Otherwise somebody could sign you in as
	// themselves with a link.
	http.SetCookie(w, l.cookie("attempt", state, attemptLife))
	http.Redirect(w, r, config.AuthCodeURL(state, oidc.Nonce(a.nonce), oauth2.S256ChallengeOption(a.verifier)), http.StatusFound)
}

func (l *Login) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	a, known := l.take(q.Get("state"))
	c, err := r.Cookie(l.cookieName("attempt"))
	http.SetCookie(w, l.cookie("attempt", "", -time.Second))
	if err != nil || !known || c.Value != q.Get("state") {
		show(w, http.StatusBadRequest, page{Title: "That sign-in is too old", Text: "It took too long, or it began in another browser.", Link: "Sign in"})
		return
	}
	if code := q.Get("error"); code != "" {
		l.log.WarnContext(r.Context(), "the sign-in service refused", slog.String("code", code), slog.String("description", q.Get("error_description")))
		show(w, http.StatusForbidden, page{Title: "The sign-in service said no", Text: "It didn't tell sleeve who you are. sleeve's log has its reason.", Link: again})
		return
	}
	p, err := l.identify(r.Context(), a, q.Get("code"))
	if err != nil {
		l.log.ErrorContext(r.Context(), "sign-in failed", slog.Any("error", err))
		show(w, http.StatusBadGateway, page{Title: "The sign-in didn't work", Text: "sleeve couldn't check the answer of the sign-in service. sleeve's log has the reason.", Link: again})
		return
	}
	if !l.allowed(p) {
		l.log.WarnContext(r.Context(), "somebody without access signed in", slog.String("name", p.name()))
		show(w, http.StatusForbidden, page{Title: "sleeve doesn't know you", Text: "You're signed in as " + p.name() + ". Ask the owner to let you in.", Link: again})
		return
	}
	token := rand.Text() + rand.Text()
	if err := l.sessions.SaveSession(r.Context(), hash(token), p.name(), time.Now().Add(sessionLife)); err != nil {
		l.log.ErrorContext(r.Context(), "can't remember a sign-in", slog.Any("error", err))
		show(w, http.StatusInternalServerError, page{Title: "sleeve can't remember you", Text: "Its database refused. sleeve's log has the reason.", Link: again})
		return
	}
	http.SetCookie(w, l.cookie("session", token, sessionLife))
	http.Redirect(w, r, a.to, http.StatusFound)
}

func (l *Login) end(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(l.cookieName("session")); err == nil {
		if err := l.sessions.EndSession(r.Context(), hash(c.Value)); err != nil {
			l.log.ErrorContext(r.Context(), "can't sign out", slog.Any("error", err))
			http.Error(w, "sleeve can't sign you out.", http.StatusInternalServerError)
			return
		}
	}
	http.SetCookie(w, l.cookie("session", "", -time.Second))
	w.WriteHeader(http.StatusNoContent)
}

// person is what the provider says about somebody.
type person struct {
	Verified *bool    `json:"email_verified"`
	Subject  string   `json:"sub"`
	Email    string   `json:"email"`
	Username string   `json:"preferred_username"`
	Groups   []string `json:"groups"`
}

func (p *person) name() string {
	for _, n := range []string{p.Email, p.Username} {
		if n != "" {
			return n
		}
	}
	return p.Subject
}

func (l *Login) allowed(p *person) bool {
	for _, g := range p.Groups {
		if slices.Contains(l.cfg.Groups, g) {
			return true
		}
	}
	// An address that the provider hasn't checked could be anybody's.
	checked := p.Verified == nil || *p.Verified
	return slices.ContainsFunc(l.cfg.Users, func(u string) bool {
		return u != "" && (checked && strings.EqualFold(u, p.Email) || u == p.Username)
	})
}

// identify trades the code for a token and checks it.
func (l *Login) identify(ctx context.Context, a attempt, code string) (*person, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	config, provider, err := l.client(ctx, a.origin)
	if err != nil {
		return nil, err
	}
	token, err := config.Exchange(ctx, code, oauth2.VerifierOption(a.verifier))
	if err != nil {
		return nil, fmt.Errorf("trade the code: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return nil, errNoToken
	}
	id, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: l.cfg.ClientID}).Verify(ctx, raw)
	if err != nil {
		return nil, fmt.Errorf("check the ID token: %w", err)
	}
	if id.Nonce != a.nonce {
		return nil, errOtherSignIn
	}
	p := &person{}
	if err := id.Claims(p); err != nil {
		return nil, fmt.Errorf("read the ID token: %w", err)
	}
	if p.name() == "" {
		return nil, errNobody
	}
	return p, nil
}

// client asks the provider for its addresses, once.
func (l *Login) client(ctx context.Context, origin string) (*oauth2.Config, *oidc.Provider, error) {
	l.mu.Lock()
	p := l.provider
	l.mu.Unlock()
	if p == nil {
		// The provider keeps this context for fetching its keys later.
		found, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), &http.Client{Timeout: timeout}), l.cfg.Issuer)
		if err != nil {
			return nil, nil, fmt.Errorf("ask the provider: %w", err)
		}
		p = found
		l.mu.Lock()
		l.provider = p
		l.mu.Unlock()
	}
	return &oauth2.Config{
		ClientID: l.cfg.ClientID, ClientSecret: l.cfg.ClientSecret, Endpoint: p.Endpoint(),
		RedirectURL: origin + CallbackPath, Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
	}, p, nil
}

// origin is the page's address that the browser used.
func (l *Login) origin(r *http.Request) string {
	for _, o := range l.cfg.Origins {
		if u, err := url.Parse(o); err == nil && strings.EqualFold(u.Host, r.Host) {
			return strings.TrimSuffix(o, "/")
		}
	}
	return strings.TrimSuffix(l.cfg.Origins[0], "/")
}

func (l *Login) remember(state string, a attempt) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for s, old := range l.attempts {
		if now.After(old.until) {
			delete(l.attempts, s)
		}
	}
	if len(l.attempts) >= maxAttempts {
		return false
	}
	l.attempts[state] = a
	return true
}

// take returns an attempt once.
func (l *Login) take(state string) (attempt, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.attempts[state]
	delete(l.attempts, state)
	return a, ok && time.Now().Before(a.until)
}

// The prefix makes browsers refuse the cookie from another host or without TLS.
func (l *Login) cookieName(what string) string {
	if l.secure {
		return "__Host-sleeve-" + what
	}
	return "sleeve-" + what
}

func (l *Login) cookie(what, value string, life time.Duration) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure is off only if the owner's page has no TLS
		Name: l.cookieName(what), Value: value, Path: "/", MaxAge: int(life.Seconds()),
		Secure: l.secure, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
}

// local keeps a sign-in from ending on somebody else's page.
func local(to string) string {
	u, err := url.Parse(to)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") ||
		strings.ContainsAny(to, "\\\r\n\t") || strings.HasPrefix(u.Path, "/auth/") || strings.HasPrefix(u.Path, "/api/") {
		return "/"
	}
	return to
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
