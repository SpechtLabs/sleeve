package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
	"github.com/spechtlabs/sleeve/internal/text"
)

// SongNames are the artists of a song on their own.
type SongNames struct {
	Path         string   `json:"path"`
	Was          string   `json:"was"`
	Artist       string   `json:"artist"`
	Artists      []string `json:"artists,omitempty"`
	AlbumArtists []string `json:"albumArtists,omitempty"`
	Producers    []string `json:"producers,omitempty"`
}

// spelled is how the library writes artists, by identifier and by name.
type spelled struct{ byID, byName map[string]string }

// spellingOf goes by the songs of one artist alone.
func spellingOf(all []*store.Track) *spelled {
	ids, names := map[string]map[string]int{}, map[string]map[string]int{}
	count := func(in map[string]map[string]int, key, name string) {
		if key == "" || name == "" {
			return
		}
		if in[key] == nil {
			in[key] = map[string]int{}
		}
		in[key][name]++
	}
	for _, t := range all {
		s := &t.Tags
		if len(s.ArtistIDs) == 1 {
			count(ids, s.ArtistIDs[0], s.Artist)
			count(names, text.Key(s.Artist), s.Artist)
		}
		if len(s.AlbumArtistIDs) == 1 {
			count(ids, s.AlbumArtistIDs[0], s.AlbumArtist)
			count(names, text.Key(s.AlbumArtist), s.AlbumArtist)
		}
	}
	out := &spelled{byID: map[string]string{}, byName: map[string]string{}}
	for k, c := range ids {
		out.byID[k] = commonest(c)
	}
	for k, c := range names {
		out.byName[k] = commonest(c)
	}
	return out
}

// use writes every name the way the library does.
func (sp *spelled) use(s *tags.Set) {
	spell := func(names, ids []string) []string {
		out := slices.Clone(names)
		for i, name := range out {
			if known := sp.byName[text.Key(name)]; known != "" {
				out[i] = known
			}
			if len(ids) == len(out) && sp.byID[ids[i]] != "" {
				out[i] = sp.byID[ids[i]]
			}
		}
		return out
	}
	s.Artists, s.AlbumArtists, s.Producers = spell(s.Artists, s.ArtistIDs), spell(s.AlbumArtists, s.AlbumArtistIDs), spell(s.Producers, nil)
}

// credits is who MusicBrainz says made a song and its album.
type credits struct{ song, album []musicbrainz.Credit }

// NameArtists gives the artists who share a song a name of their own, and moves
// producers out of the artist. MusicBrainz has to list them one by one. What a
// person reads stays the same, apart from the producers, and no file moves.
func (e *Engine) NameArtists(ctx context.Context, songs []string, try bool) (*Effect, error) {
	all, err := e.DB.Library(ctx)
	if err != nil {
		return nil, err
	}
	// MusicBrainz answers slowly, and new music shouldn't have to wait for it.
	found, inARow := map[string]*credits{}, 0
	var busy error
	for _, t := range all {
		if !slices.Contains(songs, t.Path) || !shared(&t.Tags) {
			continue
		}
		c, err := e.creditsOf(ctx, &t.Tags)
		if errors.Is(err, music.ErrUnreachable) { // the next song may be luckier, and its answer is kept for another try
			busy = err
			if inARow++; inARow == giveUp {
				break
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		found[t.Path], inARow = c, 0
	}
	if busy != nil {
		return nil, busy
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if all, err = e.DB.Library(ctx); err != nil {
		return nil, err
	}
	sp := spellingOf(all)
	var rs []*rewrite
	var notes []string
	for _, t := range all {
		c, ok := found[t.Path]
		if !ok {
			continue
		}
		set := apart(&t.Tags, c)
		if set == nil {
			notes = append(notes, t.Tags.Artist+" - "+t.Tags.Title+" stays as it is, because MusicBrainz names other artists now")
			continue
		}
		if sp.use(set); !sameTags(set, &t.Tags) {
			rs = append(rs, &rewrite{track: t, set: set, to: t.Path})
		}
	}
	out, err := e.edit(ctx, rs, notes, []string{"Every artist has a name of their own, as MusicBrainz lists them"}, try)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		out.Names = append(out.Names, SongNames{Path: r.track.Path, Was: r.track.Tags.Artist, Artist: r.set.Artist, Artists: r.set.Artists, AlbumArtists: r.set.AlbumArtists, Producers: r.set.Producers})
	}
	return out, nil
}

// shared says whether a song or its album has several artists who have no name
// of their own yet.
func shared(s *tags.Set) bool {
	return len(s.ArtistIDs) > 1 && len(s.Artists) == 0 || len(s.AlbumArtistIDs) > 1 && len(s.AlbumArtists) == 0
}

// apart returns the tags with these credits, or nil if they're about others.
func apart(s *tags.Set, c *credits) *tags.Set {
	if c == nil {
		return nil
	}
	set := *s
	if len(s.ArtistIDs) > 1 && len(s.Artists) == 0 {
		if !sameArtists(s.ArtistIDs, c.song) {
			return nil
		}
		if library.Credit(&set, c.song); len(set.Producers) == 0 {
			set.Producers, set.Artist = s.Producers, s.Artist
		}
	}
	if len(s.AlbumArtistIDs) > 1 && len(s.AlbumArtists) == 0 {
		for _, credit := range [][]musicbrainz.Credit{c.album, c.song} { // a single has no album to ask
			if n := len(s.AlbumArtistIDs); n <= len(credit) && sameArtists(s.AlbumArtistIDs, credit[:n]) {
				library.CreditAlbum(&set, credit[:n])
				break
			}
		}
	}
	return &set
}

func sameArtists(ids []string, credit []musicbrainz.Credit) bool {
	return slices.EqualFunc(ids, credit, func(id string, c musicbrainz.Credit) bool { return id == c.Artist.ID })
}

// creditsOf asks for the release of a song, whose answer is often there
// already, or else for its recording. It's nil if MusicBrainz has neither.
func (e *Engine) creditsOf(ctx context.Context, s *tags.Set) (*credits, error) {
	if s.Release != "" && s.ReleaseTrack != "" {
		r, err := e.MB.Release(ctx, s.Release)
		if err != nil && !errors.Is(err, musicbrainz.ErrNotFound) {
			return nil, fmt.Errorf("ask who made %q: %w", s.Title, err)
		}
		if err == nil {
			for _, m := range r.Media {
				for i := range m.Tracks {
					if m.Tracks[i].ID != s.ReleaseTrack {
						continue
					}
					if credit := m.Tracks[i].ArtistCredit; len(credit) > 0 {
						return &credits{song: credit, album: r.ArtistCredit}, nil
					}
					return &credits{song: r.ArtistCredit, album: r.ArtistCredit}, nil
				}
			}
		}
	}
	if s.Recording == "" {
		return nil, nil
	}
	r, err := e.MB.Recording(ctx, s.Recording)
	if errors.Is(err, musicbrainz.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ask who made %q: %w", s.Title, err)
	}
	return &credits{song: r.ArtistCredit}, nil
}
