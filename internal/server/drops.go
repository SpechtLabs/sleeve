package server

import (
	"net/http"

	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/store"
)

// dropView is a drop with its count: where each of its files is.
type dropView struct {
	*store.Drop
	Count map[string]int `json:"count"`
	Files int            `json:"files"`
	Step  *engine.Event  `json:"step,omitempty"`
	// Found says what the files turned out to be; FoundMore counts what didn't fit.
	Found     []foundView `json:"found"`
	FoundMore int         `json:"foundMore,omitempty"`
}

type foundView struct {
	store.Found
	File *fileView `json:"file,omitempty"`
}

// fileView is the quality of the copy in the library.
type fileView struct {
	Codec    string  `json:"codec"`
	Bits     int     `json:"bits,omitempty"`
	Rate     int     `json:"rate"`
	Bitrate  int     `json:"bitrate"`
	Duration float64 `json:"duration"`
}

type stateView struct {
	Drops   []dropView    `json:"drops"`
	Last    *store.Change `json:"last,omitempty"`
	Version string        `json:"version"`
	Watched string        `json:"watched"`
	// User is who signed in, if sleeve has a sign-in of its own.
	User       string `json:"user,omitempty"`
	Inbox      int    `json:"inbox"`
	Songs      int    `json:"songs"`
	AtticFiles int    `json:"atticFiles"`
	AtticBytes int64  `json:"atticBytes"`
	Gaps       int    `json:"gaps"`
	// Shares says that matches made by hand go to AcoustID.
	Shares bool `json:"shares"`
	// Books says that audiobooks have a folder of their own.
	Books bool `json:"books"`
	// Lookup says how many songs sleeve has looked up. It's missing if sleeve
	// doesn't look up genre, tempo and mood.
	Lookup *engine.Lookup `json:"lookup,omitempty"`
	// Searched says for how many singles sleeve has looked for an album.
	Searched *engine.Lookup `json:"searched,omitempty"`
	// Job is what sleeve does with many songs in the background.
	Job *engine.Job `json:"job,omitempty"`
}

const (
	recentDrops = 60
	lookBack    = 10
	foundLimit  = 5
)

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	ctx, db := r.Context(), s.engine.DB
	v := stateView{Version: s.cfg.Version, Watched: s.engine.WatchedDir(), Shares: s.engine.Shares(), Books: s.engine.Books(), Lookup: s.engine.Lookup(), Searched: s.engine.Searched(), Job: s.engine.Job(), Drops: []dropView{}}
	ds, err := db.Drops(ctx, recentDrops)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	for _, d := range ds {
		view, err := s.view(r, d)
		if err != nil {
			s.problem(w, r, err)
			return
		}
		v.Drops = append(v.Drops, view)
	}
	if v.Inbox, v.Songs, v.AtticFiles, v.AtticBytes, err = db.Totals(ctx); err != nil {
		s.problem(w, r, err)
		return
	}
	last, err := db.History(ctx, 0, lookBack)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	for _, c := range last { // booklets that went to the attic aren't news
		if c.Kind == engine.KindUndo || c.Undone > 0 || engine.CanUndo(c) {
			v.Last = brief(c)
			break
		}
	}
	v.Gaps = s.gaps.count(s.engine)
	if s.cfg.Login != nil {
		if v.User, err = s.cfg.Login.Who(r); err != nil {
			s.problem(w, r, err)
			return
		}
	}
	reply(w, v)
}

func (s *Server) view(r *http.Request, d *store.Drop) (dropView, error) {
	n, err := s.engine.DB.CountFiles(r.Context(), d.ID)
	v := dropView{Drop: d, Count: n}
	for _, x := range n {
		v.Files += x
	}
	if e, ok := s.engine.Events.Step(d.ID); ok {
		v.Step = &e
	}
	if err != nil {
		return v, err
	}
	found, more, err := s.engine.DB.FoundIn(r.Context(), d.ID, foundLimit)
	v.Found, v.FoundMore = make([]foundView, len(found)), more
	for i, f := range found {
		v.Found[i].Found = f
		if x := f.File; x != nil {
			v.Found[i].File = &fileView{Codec: x.Codec, Bits: x.Bits, Rate: x.Rate, Bitrate: x.Bitrate, Duration: x.Duration}
		}
	}
	return v, err
}

func (s *Server) newDrop(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string             `json:"name"`
		Files []engine.Announced `json:"files"`
	}
	if !read(w, r, &in) {
		return
	}
	d, have, err := s.engine.Announce(r.Context(), in.Name, in.Files)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	reply(w, map[string]any{"id": d.ID, "have": have})
}

func (s *Server) putFile(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	noDeadline(w)
	s.done(w, r, s.engine.Receive(r.Context(), n, r.URL.Query().Get("path"), r.ContentLength, r.Body))
}

func (s *Server) completeDrop(w http.ResponseWriter, r *http.Request) {
	if n, ok := id(w, r); ok {
		s.done(w, r, s.engine.Complete(r.Context(), n))
	}
}

func (s *Server) retryDrop(w http.ResponseWriter, r *http.Request) {
	if n, ok := id(w, r); ok {
		s.done(w, r, s.engine.Retry(r.Context(), n))
	}
}

func (s *Server) abandonDrop(w http.ResponseWriter, r *http.Request) {
	if n, ok := id(w, r); ok {
		s.done(w, r, s.engine.Abandon(r.Context(), n))
	}
}
