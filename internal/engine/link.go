package engine

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

// Linked is what a MusicBrainz link says about songs of the library.
type Linked struct {
	ID      string       `json:"id"`
	Kind    string       `json:"kind"` // release or recording
	Title   string       `json:"title"`
	Artist  string       `json:"artist"`
	Year    string       `json:"year"`
	Songs   []LinkedSong `json:"songs"`
	Missing []string     `json:"missing"` // on the release, but not among the songs
}

// LinkedSong is a song next to its place on a release.
type LinkedSong struct {
	Tags *tags.Set `json:"tags,omitempty"` // the new tags, or nothing if there's no place for it
	Path string    `json:"path"`
	Off  float64   `json:"off"`  // difference in length, in seconds
	Fits bool      `json:"fits"` // title, length or sound agree
}

const recordingLink = "recording"

// Link compares songs of the library with a MusicBrainz link. It changes
// nothing.
func (e *Engine) Link(ctx context.Context, songs []string, link string) (*Linked, error) {
	m := mbLink.FindStringSubmatch(strings.ToLower(link))
	if m == nil {
		return nil, answer("That isn't a MusicBrainz release or recording link.")
	}
	ts := make([]*store.Track, 0, len(songs))
	for _, p := range songs {
		t, err := e.DB.Track(ctx, p)
		if err != nil {
			return nil, err
		}
		if t == nil {
			return nil, answer("“%s” isn't in the library any more. Reload the page.", path.Base(p))
		}
		ts = append(ts, t)
	}
	if len(ts) == 0 {
		return nil, answer("Pick the songs first.")
	}
	if m[1] == recordingLink {
		return e.linkRecording(ctx, ts, m[2])
	}
	return e.linkRelease(ctx, ts, m[2])
}

func (e *Engine) linkRecording(ctx context.Context, ts []*store.Track, id string) (*Linked, error) {
	if len(ts) != 1 {
		return nil, answer("A recording fits one song only. Paste a link to a release.")
	}
	r, err := e.MB.Recording(ctx, id)
	if err != nil {
		return nil, notThere(err)
	}
	t := ts[0]
	set := e.spell(ctx, library.SingleTags(r, t.Tags.Year))
	if !t.Tags.Single() { // the song stays on its album
		on := t.Tags
		on.Title, on.Artist, on.Recording = set.Title, set.Artist, set.Recording
		on.ArtistIDs, on.Artists, on.Producers = set.ArtistIDs, set.Artists, set.Producers
		set = &on
	}
	set.Genre = t.Tags.Genre
	off := float64(r.Length)/1000 - t.File.Duration
	return &Linked{
		ID: r.ID, Kind: recordingLink, Title: r.Title, Artist: musicbrainz.CreditName(r.ArtistCredit), Year: r.FirstReleaseDate[:min(4, len(r.FirstReleaseDate))],
		Songs: []LinkedSong{{Path: t.Path, Tags: set, Off: off, Fits: off > -sameLength && off < sameLength}}, Missing: []string{},
	}, nil
}

// sameLength is how many seconds two pressings of a song may differ.
const sameLength = 5

func (e *Engine) linkRelease(ctx context.Context, ts []*store.Track, id string) (*Linked, error) {
	r, err := e.MB.Release(ctx, id)
	if err != nil {
		return nil, notThere(err)
	}
	mt := &match.Matcher{MB: e.MB, Hits: map[string][]acoustid.Hit{}}
	files := make([]*music.File, 0, len(ts))
	discs := 1
	for _, t := range ts {
		discs = max(discs, t.Tags.Disc)
	}
	for _, t := range ts {
		f := t.File
		f.Path = path.Base(t.Path)
		if discs > 1 && len(r.Media) > 1 {
			f.Path = fmt.Sprintf("album/CD%d/%s", max(1, t.Tags.Disc), f.Path)
		}
		s := &t.Tags
		f.Tags = music.Tags{Title: s.Title, Artist: s.Artist, AlbumArtist: s.AlbumArtist, Album: s.Album, Date: s.Year, Track: s.Track, Disc: s.Disc}
		if mt.Hits[f.SHA256], err = e.AcoustID.Lookup(ctx, &f); err != nil {
			return nil, err
		}
		files = append(files, &f)
	}
	g := match.MakeGroup(files, r)
	cs := mt.Score(g, []musicbrainz.Release{*r})
	if len(cs) == 0 {
		return nil, answer("This release has fewer discs than your album.")
	}
	albumArtist, _ := match.Artists(r.ArtistCredit)
	out := &Linked{ID: r.ID, Kind: "release", Title: r.Title, Artist: albumArtist, Year: r.ReleaseGroup.FirstReleaseDate[:min(4, len(r.ReleaseGroup.FirstReleaseDate))], Missing: []string{}}
	label, err := e.labelFor(ctx, r, ts)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for i, t := range ts {
		x := LinkedSong{Path: t.Path}
		if fit := cs[0].Fit(g, files[i]); fit != nil && fit.Track != nil {
			x.Tags = e.spell(ctx, library.AlbumTags(r, fit, label))
			x.Tags.Genre = t.Tags.Genre
			x.Fits, x.Off = fit.OK, float64(fit.Track.Length)/1000-t.File.Duration
			have[fit.Track.ID] = true
		}
		out.Songs = append(out.Songs, x)
	}
	for i := range r.Media {
		for k := range r.Media[i].Tracks {
			if x := &r.Media[i].Tracks[k]; !have[x.ID] {
				out.Missing = append(out.Missing, x.Title)
			}
		}
	}
	return out, nil
}

// labelFor keeps an edition apart from another one that has its folder
// already.
func (e *Engine) labelFor(ctx context.Context, r *musicbrainz.Release, ts []*store.Track) (string, error) {
	if len(r.Media) == 0 || len(r.Media[0].Tracks) == 0 {
		return "", answer("This release has no track list on MusicBrainz.")
	}
	fit := &match.Fit{Track: &r.Media[0].Tracks[0], Medium: r.Media[0].Position}
	for _, l := range editionLabels(r) {
		there, err := e.DB.TracksIn(ctx, library.Folder(e.spell(ctx, library.AlbumTags(r, fit, l))))
		if err != nil {
			return "", err
		}
		if !slices.ContainsFunc(there, func(x *store.Track) bool {
			return x.Tags.Release != r.ID && !slices.ContainsFunc(ts, func(t *store.Track) bool { return t.Path == x.Path })
		}) {
			return l, nil
		}
	}
	return r.ID, nil
}

// UseLink gives songs the tags of a MusicBrainz link.
func (e *Engine) UseLink(ctx context.Context, songs []string, link string, only []string) (*Effect, error) {
	l, err := e.Link(ctx, songs, link)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	all, err := e.DB.Library(ctx)
	if err != nil {
		return nil, err
	}
	p := newPlan(all)
	for _, s := range l.Songs {
		if s.Tags == nil || !slices.Contains(only, s.Path) {
			continue
		}
		if _, err := p.touch(s.Path); err != nil {
			return nil, err
		}
		p.sets[s.Path] = s.Tags
	}
	p.countDiscs()
	rs, notes, err := p.finish(func(rel string) bool { return exists(e.LibraryPath(rel)) })
	if err != nil {
		return nil, err
	}
	return e.edit(ctx, rs, notes, []string{"You said it's this " + l.Kind + " on MusicBrainz: " + l.Artist + " - " + l.Title}, false)
}
