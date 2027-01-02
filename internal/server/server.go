// Package server is sleeve's web page and the API behind it.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/login"
	"github.com/spechtlabs/sleeve/internal/music"
)

// Config says who may use the page.
type Config struct {
	// Users are the Tailscale logins that may use sleeve without Login. Empty means that
	// everybody who reaches the port may, which is fine only behind Tailscale
	// Serve or on a trusted network.
	Users []string
	// Origins are extra addresses that the page may be opened under.
	Origins []string
	Version string
	// Login signs people in. Without it, sleeve believes the proxy in front.
	Login *login.Login
}

// Server answers the web page.
type Server struct {
	engine *engine.Engine
	log    *slog.Logger
	gaps   *gapList
	cfg    Config
}

// New returns the handler for everything.
func New(cfg Config, e *engine.Engine, page http.Handler, log *slog.Logger) (http.Handler, error) {
	s := &Server{engine: e, log: log, cfg: cfg, gaps: &gapList{}}
	api := http.NewServeMux()
	api.HandleFunc("GET /api/state", s.state)
	api.HandleFunc("GET /api/events", s.events)
	api.HandleFunc("POST /api/drops", s.newDrop)
	api.HandleFunc("PUT /api/drops/{id}/file", s.putFile)
	api.HandleFunc("POST /api/drops/{id}/complete", s.completeDrop)
	api.HandleFunc("POST /api/drops/{id}/retry", s.retryDrop)
	api.HandleFunc("POST /api/drops/{id}/attic", s.abandonDrop)
	api.HandleFunc("GET /api/inbox", s.inbox)
	api.HandleFunc("POST /api/inbox/{id}/compare", s.compare)
	api.HandleFunc("POST /api/inbox/{id}/answer", s.answer)
	api.HandleFunc("POST /api/inbox/again", s.again)
	api.HandleFunc("GET /api/rules", s.rules)
	api.HandleFunc("GET /api/rules/preview", s.previewRule)
	api.HandleFunc("DELETE /api/rules/{id}", s.deleteRule)
	api.HandleFunc("GET /api/library", s.library)
	api.HandleFunc("POST /api/library/edit", s.editLibrary)
	api.HandleFunc("POST /api/library/details", s.writeDetails)
	api.HandleFunc("POST /api/library/job", s.startJob)
	api.HandleFunc("DELETE /api/library/job", s.stopJob)
	api.HandleFunc("POST /api/library/albums", s.moveHome)
	api.HandleFunc("POST /api/library/artists", s.nameArtists)
	api.HandleFunc("POST /api/library/cover", s.setCover)
	api.HandleFunc("POST /api/library/compare", s.compareSongs)
	api.HandleFunc("POST /api/library/link", s.useLink)
	api.HandleFunc("GET /api/history", s.history)
	api.HandleFunc("POST /api/history/{id}/undo", s.undo)
	api.HandleFunc("GET /api/attic", s.attic)
	api.HandleFunc("POST /api/attic/restore", s.restore)
	api.HandleFunc("POST /api/attic/delete", s.deleteAttic)
	api.HandleFunc("GET /api/gaps", s.listGaps)
	api.HandleFunc("POST /api/gaps/hide", s.hideGap)
	api.HandleFunc("GET /api/cover", s.cover)
	api.HandleFunc("GET /api/audio", s.audio)
	api.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusNotFound, "There's nothing at this address.")
	})

	guard := http.NewCrossOriginProtection()
	for _, o := range cfg.Origins {
		if err := guard.AddTrustedOrigin(o); err != nil {
			return nil, err
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.Handle("/api/", s.known(guard.Handler(api)))
	if cfg.Login != nil {
		mux.Handle("/auth/", cfg.Login)
		page = s.signedIn(page)
	}
	mux.Handle("/", page)
	return mux, nil
}

// signedIn sends people to the sign-in before they see the page. Its scripts and
// pictures hold nothing private, and a redirect would only break them.
func (s *Server) signedIn(page http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
			who, err := s.cfg.Login.Who(r)
			if err != nil {
				s.problem(w, r, err)
				return
			}
			if who == "" {
				w.Header().Set("Cache-Control", "no-store")
				s.cfg.Login.Ask(w, r)
				return
			}
		}
		page.ServeHTTP(w, r)
	})
}

// known lets only people in who may use sleeve. Without a sign-in of its own,
// it believes the header that Tailscale Serve sets, and that Tailscale Serve
// removes from requests that try to bring their own.
func (s *Server) known(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Login != nil {
			who, err := s.cfg.Login.Who(r)
			if err != nil {
				s.problem(w, r, err)
				return
			}
			if who == "" {
				fail(w, http.StatusUnauthorized, "You're signed out. Reload the page to sign in again.")
				return
			}
		} else if len(s.cfg.Users) > 0 && !slices.Contains(s.cfg.Users, r.Header.Get("Tailscale-User-Login")) {
			fail(w, http.StatusForbidden, "You're signed in as someone sleeve doesn't know. Ask the owner to add your Tailscale name to the list of allowed users.")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v) // the browser is gone if this fails
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// problem answers with an error. A person can fix the ones that say why, and
// the rest goes to the log.
func (s *Server) problem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, engine.ErrAnswer):
		fail(w, http.StatusConflict, strings.TrimPrefix(err.Error(), engine.ErrAnswer.Error()+": "))
	case errors.Is(err, music.ErrUnreachable):
		fail(w, http.StatusServiceUnavailable, "MusicBrainz or one of its neighbors doesn't answer right now. Nothing was changed; try again in a moment.")
	default:
		s.log.ErrorContext(r.Context(), "request failed", slog.String("path", r.URL.Path), slog.Any("error", err))
		fail(w, http.StatusInternalServerError, err.Error())
	}
}

const maxBody = 32 << 20 // a list of a few hundred thousand files

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "sleeve can't read this request: "+err.Error())
		return false
	}
	return true
}

func id(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusNotFound, "There's nothing at this address.")
		return 0, false
	}
	return n, true
}

// done answers a request that only does something.
func (s *Server) done(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		s.problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

const heartbeat = 20 * time.Second

// events streams changes to the page, so it never has to poll.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	events, stop := s.engine.Events.Listen()
	defer stop()
	c := http.NewResponseController(w)
	_ = c.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	send := func(line string) bool {
		_, err := w.Write([]byte(line))
		return err == nil && c.Flush() == nil
	}
	if !send("retry: 3000\n\n") {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			if !send(": still here\n\n") {
				return
			}
		case e := <-events:
			b, err := json.Marshal(e)
			if err != nil || !send("data: "+string(b)+"\n\n") {
				return
			}
		}
	}
}
