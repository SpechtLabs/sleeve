package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

func noDeadline(w http.ResponseWriter) {
	c := http.NewResponseController(w)
	_ = c.SetReadDeadline(time.Time{})
	_ = c.SetWriteDeadline(time.Time{})
}

func (s *Server) inbox(w http.ResponseWriter, r *http.Request) {
	qs, err := s.engine.DB.OpenQuestions(r.Context())
	if err != nil {
		s.problem(w, r, err)
		return
	}
	if qs == nil {
		qs = []*store.Question{}
	}
	reply(w, qs)
}

func (s *Server) compare(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	var in struct {
		Link string `json:"link"`
	}
	if !read(w, r, &in) {
		return
	}
	out, err := s.engine.CompareLink(r.Context(), n, in.Link)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	reply(w, out)
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	a := &engine.Answer{}
	if read(w, r, a) {
		s.done(w, r, s.engine.Answer(r.Context(), n, a))
	}
}

func (s *Server) again(w http.ResponseWriter, r *http.Request) {
	n, err := s.engine.Again(r.Context())
	if err != nil {
		s.problem(w, r, err)
		return
	}
	reply(w, map[string]int{"files": n})
}

func (s *Server) rules(w http.ResponseWriter, r *http.Request) {
	rs, err := s.engine.DB.Rules(r.Context())
	if err != nil {
		s.problem(w, r, err)
		return
	}
	if rs == nil {
		rs = []*store.Rule{}
	}
	reply(w, rs)
}

func (s *Server) previewRule(w http.ResponseWriter, r *http.Request) {
	names, err := s.engine.WaitingFor(r.Context(), r.URL.Query().Get("pattern"))
	if err != nil {
		s.problem(w, r, err)
		return
	}
	reply(w, names)
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request) {
	if n, ok := id(w, r); ok {
		s.done(w, r, s.engine.DB.DeleteRule(r.Context(), n))
	}
}

// brief leaves out the fingerprints and everything else the page can't show.
func brief(c *store.Change) *store.Change {
	b := *c
	b.Moves, b.Spent, b.Settled, b.Edits = nil, nil, nil, nil
	strip := func(ts []store.Track) []store.Track {
		out := make([]store.Track, len(ts))
		for i, t := range ts {
			t.File.Raw, t.File.Fingerprint = nil, ""
			out[i] = t
		}
		return out
	}
	b.Added, b.Removed = strip(c.Added), strip(c.Removed)
	return &b
}

const historyPage = 100

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64) // 0 starts at the newest
	cs, err := s.engine.DB.Search(r.Context(), r.URL.Query().Get("q"), before, historyPage)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	var files []int64
	for _, c := range cs {
		for _, f := range c.Settled {
			files = append(files, f.ID)
		}
	}
	shares, err := s.engine.DB.SharesOf(r.Context(), files)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	out := make([]changeView, 0, len(cs))
	for _, c := range cs {
		out = append(out, changeView{Change: brief(c), Edited: len(c.Edits), Shared: sharedBy(c, shares)})
	}
	reply(w, out)
}

type changeView struct {
	*store.Change
	Shared *sharedView `json:"shared,omitempty"`
	Edited int         `json:"edited,omitempty"` // songs with other tags or another cover
}

// sharedView counts the matches of a change that go to AcoustID, or went there.
type sharedView struct {
	Waiting int   `json:"waiting"`
	Sent    int   `json:"sent"`
	Due     int64 `json:"due,omitempty"`    // when the first one goes
	SentAt  int64 `json:"sentAt,omitempty"` // when the last one went
}

func sharedBy(c *store.Change, shares map[int64]*store.Share) *sharedView {
	v := &sharedView{}
	for _, f := range c.Settled {
		x := shares[f.ID]
		if x == nil || c.Kind == engine.KindUndo {
			continue
		}
		switch x.State {
		case store.ShareWaiting, store.ShareSending:
			if v.Waiting++; v.Due == 0 || x.Due < v.Due {
				v.Due = x.Due
			}
		case store.ShareSent:
			v.Sent++
			v.SentAt = max(v.SentAt, x.Changed)
		}
	}
	if v.Waiting+v.Sent == 0 {
		return nil
	}
	return v
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request) {
	if n, ok := id(w, r); ok {
		s.done(w, r, s.engine.Undo(r.Context(), n))
	}
}

func (s *Server) attic(w http.ResponseWriter, r *http.Request) {
	as, err := s.engine.DB.Attic(r.Context())
	if err != nil {
		s.problem(w, r, err)
		return
	}
	if as == nil {
		as = []store.AtticEntry{}
	}
	reply(w, as)
}

type pathsIn struct {
	Paths []string `json:"paths"`
}

func (s *Server) restore(w http.ResponseWriter, r *http.Request) {
	var in pathsIn
	if !read(w, r, &in) {
		return
	}
	where, err := s.engine.Restore(r.Context(), in.Paths)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	reply(w, where)
}

func (s *Server) deleteAttic(w http.ResponseWriter, r *http.Request) {
	var in pathsIn
	if !read(w, r, &in) {
		return
	}
	freed, err := s.engine.EmptyAttic(r.Context(), in.Paths)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	reply(w, map[string]int64{"freed": freed})
}

// cover sends the picture of an album (dir), a song (track) or a waiting file
// (file).
func (s *Server) cover(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if dir := r.URL.Query().Get("dir"); dir != "" {
		if p := filepath.Join(s.engine.LibraryPath("."), filepath.FromSlash(dir), "cover.jpg"); filepath.IsLocal(filepath.FromSlash(dir)) {
			if _, err := os.Stat(p); err == nil {
				http.ServeFile(w, r, p)
				return
			}
		}
	}
	p, err := s.locate(r)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".jpg", ".jpeg", ".png", ".webp": // a scan of the booklet, in the attic
		http.ServeFile(w, r, p)
		return
	}
	if p != "" {
		if img := tags.Cover(p); img != nil {
			w.Header().Set("Content-Type", http.DetectContentType(img))
			_, _ = w.Write(img)
			return
		}
	}
	fail(w, http.StatusNotFound, "There's no cover.")
}

// audio plays a waiting file, a song of the library or a copy in the attic.
func (s *Server) audio(w http.ResponseWriter, r *http.Request) {
	p, err := s.locate(r)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	if p == "" {
		fail(w, http.StatusNotFound, "This file isn't here anymore.")
		return
	}
	noDeadline(w)
	types := map[string]string{".flac": "audio/flac", ".mp3": "audio/mpeg", ".opus": "audio/ogg", ".ogg": "audio/ogg", ".m4a": "audio/mp4", ".wav": "audio/wav", ".wma": "audio/x-ms-wma"}
	if t := types[strings.ToLower(filepath.Ext(p))]; t != "" {
		w.Header().Set("Content-Type", t)
	}
	http.ServeFile(w, r, p)
}

// locate turns a request into a path. Only paths that sleeve's own database
// knows are served, never one that comes from the request.
func (s *Server) locate(r *http.Request) (string, error) {
	q, ctx := r.URL.Query(), r.Context()
	if n, err := strconv.ParseInt(q.Get("file"), 10, 64); err == nil {
		f, err := s.engine.DB.File(ctx, n)
		if f == nil || err != nil {
			return "", err
		}
		return f.Disk, nil
	}
	if p := q.Get("track"); p != "" {
		t, err := s.engine.DB.Track(ctx, p)
		if t == nil || err != nil {
			return "", err
		}
		return s.engine.LibraryPath(t.Path), nil
	}
	if p := q.Get("attic"); p != "" {
		as, err := s.engine.DB.Attic(ctx)
		if err != nil {
			return "", err
		}
		for _, a := range as {
			if a.Path == p {
				return s.engine.AtticPath(p), nil
			}
		}
	}
	return "", nil
}
