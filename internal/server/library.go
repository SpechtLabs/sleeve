package server

import (
	"context"
	"net/http"

	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/tags"
)

// song is a song of the library without anything the page can't show. A big
// library is a few megabytes, so the names of empty fields stay out.
type song struct {
	Cover    *bool           `json:"cover,omitempty"` // missing if sleeve hasn't looked yet
	Tags     *tags.Set       `json:"tags"`
	Found    *engine.Details `json:"found,omitempty"`
	Home     *engine.Home    `json:"home,omitempty"`
	Path     string          `json:"path"`
	Dir      string          `json:"dir"`
	Codec    string          `json:"codec"`
	Size     int64           `json:"size"`
	Duration float64         `json:"duration"`
	Rate     int             `json:"rate"`
	Bits     int             `json:"bits,omitempty"`
	Bitrate  int             `json:"bitrate"`
	Damaged  bool            `json:"damaged,omitempty"`
}

func (s *Server) library(w http.ResponseWriter, r *http.Request) {
	all, err := s.engine.Songs(r.Context())
	if err != nil {
		s.problem(w, r, err)
		return
	}
	out := make([]song, 0, len(all))
	for _, x := range all {
		f := &x.File
		out = append(out, song{
			Path: x.Path, Dir: x.Dir, Tags: &x.Tags, Found: x.Found, Home: x.Home, Cover: x.Cover, Codec: f.Codec, Size: f.Size, Duration: f.Duration,
			Rate: f.Rate, Bits: f.Bits, Bitrate: f.Bitrate, Damaged: f.Damaged(),
		})
	}
	reply(w, out)
}

func (s *Server) editLibrary(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Steps []engine.Retag `json:"steps"`
		Try   bool           `json:"try"`
	}
	if !read(w, r, &in) {
		return
	}
	noDeadline(w) // hundreds of songs take minutes
	out, err := s.engine.Edit(r.Context(), in.Steps, in.Try)
	s.effect(w, r, out, err)
}

// writeDetails writes the tempo, moods and genres that the page has shown.
func (s *Server) writeDetails(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Songs []string `json:"songs"`
	}
	if !read(w, r, &in) {
		return
	}
	noDeadline(w)
	out, err := s.engine.WriteDetails(r.Context(), in.Songs)
	s.effect(w, r, out, err)
}

// startJob works on many songs while nobody waits.
func (s *Server) startJob(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind  string   `json:"kind"`
		Songs []string `json:"songs"`
	}
	if !read(w, r, &in) {
		return
	}
	if err := s.engine.StartJob(r.Context(), in.Kind, in.Songs); err != nil {
		s.problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// stopJob ends the job, or takes note that somebody has seen its end.
func (s *Server) stopJob(w http.ResponseWriter, r *http.Request) {
	if err := s.engine.StopJob(r.Context()); err != nil {
		s.problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// moveHome moves singles to the albums that the page has shown.
func (s *Server) moveHome(w http.ResponseWriter, r *http.Request) {
	s.onSongs(w, r, s.engine.MoveHome)
}

// nameArtists gives the artists who share a song a name of their own.
func (s *Server) nameArtists(w http.ResponseWriter, r *http.Request) {
	s.onSongs(w, r, s.engine.NameArtists)
}

// songWork changes songs, or only says what it would change.
type songWork func(ctx context.Context, songs []string, try bool) (*engine.Effect, error)

// onSongs does something with songs, or says what it would do.
func (s *Server) onSongs(w http.ResponseWriter, r *http.Request, do songWork) {
	var in struct {
		Songs []string `json:"songs"`
		Try   bool     `json:"try"`
	}
	if !read(w, r, &in) {
		return
	}
	noDeadline(w)
	out, err := do(r.Context(), in.Songs, in.Try)
	s.effect(w, r, out, err)
}

func (s *Server) setCover(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Songs   []string `json:"songs"`
		Picture []byte   `json:"picture"` // nothing asks the Cover Art Archive
	}
	if !read(w, r, &in) {
		return
	}
	noDeadline(w)
	out, err := s.engine.SetCover(r.Context(), in.Songs, in.Picture)
	s.effect(w, r, out, err)
}

type linkIn struct {
	Link  string   `json:"link"`
	Songs []string `json:"songs"`
	Only  []string `json:"only"` // the ones to change
}

func (s *Server) compareSongs(w http.ResponseWriter, r *http.Request) {
	var in linkIn
	if !read(w, r, &in) {
		return
	}
	noDeadline(w) // MusicBrainz and AcoustID set the pace
	out, err := s.engine.Link(r.Context(), in.Songs, in.Link)
	if err != nil {
		s.problem(w, r, err)
		return
	}
	reply(w, out)
}

func (s *Server) useLink(w http.ResponseWriter, r *http.Request) {
	var in linkIn
	if !read(w, r, &in) {
		return
	}
	noDeadline(w)
	out, err := s.engine.UseLink(r.Context(), in.Songs, in.Link, in.Only)
	s.effect(w, r, out, err)
}

func (s *Server) effect(w http.ResponseWriter, r *http.Request, out *engine.Effect, err error) {
	if err != nil {
		s.problem(w, r, err)
		return
	}
	reply(w, out)
}
