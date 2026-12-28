package server

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/spechtlabs/sleeve/internal/engine"
)

// gapList remembers the incomplete albums. Finding them reads every track
// list, so it happens in the background after the library changed.
type gapList struct {
	found     []engine.Gap
	songs     int
	mu        sync.Mutex
	running   bool
	ready     bool
	unchecked int
}

func (g *gapList) refresh(e *engine.Engine) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running {
		return
	}
	g.running = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		found, unchecked, err := e.Gaps(ctx)
		songs, _ := e.DB.Songs(ctx)
		g.mu.Lock()
		defer g.mu.Unlock()
		g.running = false
		if err != nil {
			e.Log.WarnContext(ctx, "can't look for gaps", slog.Any("error", err))
			return
		}
		first := !g.ready || len(found) != len(g.found)
		g.found, g.unchecked, g.songs, g.ready = found, unchecked, songs, true
		if first {
			e.Events.Send(engine.Event{Kind: "gaps"})
		}
	}()
}

func (g *gapList) count(e *engine.Engine) int {
	songs, err := e.DB.Songs(context.Background())
	g.mu.Lock()
	n, stale := 0, err == nil && (!g.ready || songs != g.songs)
	for i := range g.found {
		if !g.found[i].Hidden {
			n++
		}
	}
	g.mu.Unlock()
	if stale {
		g.refresh(e)
	}
	return n
}

func (s *Server) listGaps(w http.ResponseWriter, _ *http.Request) {
	s.gaps.count(s.engine)
	s.gaps.mu.Lock()
	defer s.gaps.mu.Unlock()
	found := s.gaps.found
	if found == nil {
		found = []engine.Gap{}
	}
	reply(w, map[string]any{"ready": s.gaps.ready, "unchecked": s.gaps.unchecked, "albums": found})
}

func (s *Server) hideGap(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Release string `json:"release"`
		Hidden  bool   `json:"hidden"`
	}
	if !read(w, r, &in) {
		return
	}
	if err := s.engine.DB.HideGap(r.Context(), in.Release, in.Hidden); err != nil {
		s.problem(w, r, err)
		return
	}
	s.gaps.mu.Lock()
	for i := range s.gaps.found {
		if s.gaps.found[i].Release == in.Release {
			s.gaps.found[i].Hidden = in.Hidden
		}
	}
	s.gaps.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
