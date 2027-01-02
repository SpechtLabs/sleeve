package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/spechtlabs/sleeve/internal/itunes"
	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
	"github.com/spechtlabs/sleeve/internal/text"
)

// homeKey is where the album of a single is remembered. The number goes up
// when sleeve learns to find more, so that it looks again.
const homeKey = "home/1/"

// waitForDrops is how long the search for albums steps aside for new music.
const waitForDrops = 20 * time.Second

// giveUp is how many songs in a row may stay without an answer before the
// search takes a break.
const giveUp = 5

// Home is the album that a single belongs to.
type Home struct {
	Artist       string `json:"artist"`
	Album        string `json:"album"`
	Year         string `json:"year,omitempty"`
	Release      string `json:"release,omitempty"` // empty if only the other catalog has it
	ReleaseGroup string `json:"group,omitempty"`
	ReleaseTrack string `json:"on,omitempty"`
	Disc         int    `json:"disc"`
	Track        int    `json:"track"`
	Discs        int    `json:"discs,omitempty"`
	Tracks       int    `json:"tracks,omitempty"`
	alone        bool   // it's a single, unless the library has more of it
}

// homeOf names what an answer depends on: other names may have another album.
func homeOf(t *store.Track) string {
	s := &t.Tags
	return homeKey + cmp.Or(s.Recording, "-") + "/" + text.Key(s.Artist) + "/" + text.Key(s.Title) + fmt.Sprintf("/%.0f", math.Round(t.File.Duration))
}

// homes returns the albums of the singles that have a free place there.
func (e *Engine) homes(ctx context.Context, all []*store.Track) (map[string]*Home, error) {
	known, err := e.DB.Answers(ctx, homeKey)
	if err != nil {
		return nil, err
	}
	type place struct {
		release     string
		disc, track int
	}
	taken := map[place]*store.Track{}
	for _, t := range all {
		if t.Album {
			taken[place{t.Tags.Release, max(1, t.Tags.Disc), t.Tags.Track}] = t
			taken[place{text.Key(t.Tags.AlbumArtist + match.StoreAlbum(t.Tags.Album)), max(1, t.Tags.Disc), t.Tags.Track}] = t
		}
	}
	out := map[string]*Home{}
	for _, t := range all {
		body, ok := known[strings.TrimPrefix(homeOf(t), homeKey)]
		if !ok || !t.Tags.Single() {
			continue
		}
		var h Home
		if json.Unmarshal(body, &h) != nil || h.Album == "" {
			continue
		}
		at := place{cmp.Or(h.Release, text.Key(h.Artist+h.Album)), max(1, h.Disc), h.Track}
		if old := taken[at]; old != nil { // the better one of two copies gets the place
			if old.Album || !match.Better(&t.File, &old.File) {
				continue
			}
			delete(out, old.Path)
		}
		taken[at] = t
		out[t.Path] = &h
	}
	return out, nil
}

// Searched says how many singles sleeve has looked for an album for.
func (e *Engine) Searched() *Lookup { return e.searched.Load() }

// WatchHomes looks for the albums of all singles, once. No file changes, and
// new music goes first.
func (e *Engine) WatchHomes(ctx context.Context) error {
	events, stop := e.Events.Listen()
	defer stop()
	for fails := 0; ; {
		err := e.findHomes(ctx)
		if ctx.Err() != nil {
			return nil
		}
		var again <-chan time.Time
		if err != nil {
			wait := detailPauses[min(fails, len(detailPauses)-1)]
			fails++
			again = time.After(wait)
			e.Log.WarnContext(ctx, "looking for the albums of singles is paused", slog.Duration("next_try_in", wait), slog.Any("error", err))
		} else {
			fails = 0
		}
		for waiting := true; waiting; {
			select {
			case <-ctx.Done():
				return nil
			case <-again:
				waiting = false
			case x := <-events:
				waiting = err != nil || x.Kind != eventLibrary
			}
		}
	}
}

// homeless returns the singles that nobody has looked up yet, the albums that
// every artist has or is about to get, and the number of all singles.
func homeless(all []*store.Track, known map[string][]byte) (open []*store.Track, byArtist map[string][]match.Shelf, total int) {
	byArtist = map[string][]match.Shelf{}
	for _, t := range all {
		k := text.Key(t.Tags.AlbumArtist)
		if t.Album {
			for _, s := range shelves([]*store.Track{t}) {
				if !slices.Contains(byArtist[k], s) {
					byArtist[k] = append(byArtist[k], s)
				}
			}
			continue
		}
		if !t.Tags.Single() {
			continue
		}
		total++
		body, ok := known[strings.TrimPrefix(homeOf(t), homeKey)]
		if !ok {
			open = append(open, t)
			continue
		}
		var h Home
		if json.Unmarshal(body, &h) == nil && h.Release != "" {
			byArtist[k] = append(byArtist[k], match.Shelf{Group: h.ReleaseGroup, Release: h.Release})
		}
	}
	return open, byArtist, total
}

func (e *Engine) findHomes(ctx context.Context) error {
	all, err := e.DB.Library(ctx)
	if err != nil {
		return err
	}
	known, err := e.DB.Answers(ctx, homeKey)
	if err != nil {
		return err
	}
	open, byArtist, total := homeless(all, known)
	e.searched.Store(&Lookup{Done: total - len(open), Total: total})
	if len(open) == 0 {
		return nil
	}
	m, found := &match.Matcher{MB: e.MB, Store: e.Store}, 0
	done, inARow := 0, 0
	var busy error
	for _, t := range open {
		if err := e.letDropsPass(ctx); err != nil {
			return err
		}
		k := text.Key(t.Tags.AlbumArtist)
		song := &match.Song{Artist: t.Tags.Artist, Title: t.Tags.Title, Recording: t.Tags.Recording, Seconds: t.File.Duration}
		h, err := e.homeFor(ctx, m, song, byArtist[k])
		if errors.Is(err, music.ErrUnreachable) { // maybe the next song is luckier, and this one gets another turn
			busy = err
			if inARow++; inARow == giveUp {
				return fmt.Errorf("find the album of %q: %w", t.Tags.Title, err)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("find the album of %q: %w", t.Tags.Title, err)
		}
		inARow = 0
		if h.Album != "" {
			found++
		}
		if h.Release != "" {
			byArtist[k] = append(byArtist[k], match.Shelf{Group: h.ReleaseGroup, Release: h.Release})
		}
		done++
		body, err := json.Marshal(h)
		if err != nil {
			return fmt.Errorf("keep the album: %w", err)
		}
		if err := e.DB.SaveAnswer(ctx, homeOf(t), body); err != nil {
			return err
		}
		e.searched.Store(&Lookup{Done: total - len(open) + done, Total: total})
		if done%tellEvery == 0 {
			e.Events.Send(Event{Kind: eventDetails})
		}
	}
	e.Events.Send(Event{Kind: eventDetails})
	e.Log.InfoContext(ctx, "looked for the albums of singles", slog.Int("singles", done), slog.Int("found", found))
	return busy
}

// homeFor asks MusicBrainz for the album of a song, and then the other catalog.
// The home is empty if the song has no album.
func (e *Engine) homeFor(ctx context.Context, m *match.Matcher, s *match.Song, have []match.Shelf) (Home, error) {
	spot, err := m.Home(ctx, s, have)
	if spot != nil {
		return homeAt(spot), nil
	}
	if err != nil && (e.Store == nil || !errors.Is(err, music.ErrUnreachable)) {
		return Home{}, err
	}
	l, other := m.Listed(ctx, s)
	if l != nil && other == nil {
		return *listedHome(l), nil
	}
	return Home{}, cmp.Or(err, other)
}

// listedHome is an album that only the other catalog has.
func listedHome(l *itunes.Song) *Home {
	artist := cmp.Or(l.AlbumArtist, l.Artist)
	return &Home{
		Artist: library.Text(library.MainArtist(artist)), Album: library.Text(match.StoreAlbum(l.Album)), Year: l.Released[:min(4, len(l.Released))],
		Disc: max(1, l.Disc), Discs: max(1, l.Discs), Track: l.Track, Tracks: l.Tracks,
	}
}

// shelveListed puts a song on an album that only the other catalog has. The
// caller holds the lock.
func (e *Engine) shelveListed(ctx context.Context, d *store.Drop, it *item, h *Home) error {
	if h.Track == 0 {
		return e.shelveSingle(ctx, d, it)
	}
	return e.shelveNamed(ctx, d, it, h, "Apple's catalog has it on the album “"+h.Album+"”")
}

// shelveNamed puts a song on an album that MusicBrainz doesn't have. says is
// how sleeve knows. The track's number may be missing.
func (e *Engine) shelveNamed(ctx context.Context, d *store.Drop, it *item, h *Home, says string) error {
	set, free, err := e.joined(ctx, it.set, h)
	if err != nil {
		return err
	}
	if !free {
		return e.shelveSingle(ctx, d, it)
	}
	old, err := e.DB.TracksIn(ctx, library.Folder(set))
	if err != nil {
		return err
	}
	if h.alone && len(old) == 0 {
		return e.shelveSingle(ctx, d, it)
	}
	it.set = set
	it.evidence = append(slices.Clone(it.evidence), says)
	c := &store.Change{Kind: KindAdded, DropID: d.ID, Evidence: it.evidence}
	if len(old) > 0 {
		c.Kind = KindFilled
	}
	return e.shelve(ctx, c, []*item{it}, old)
}

// joined returns the tags of a song on such an album. If the library has the
// album, the song takes over its name and numbers. It's false if the place is
// taken.
func (e *Engine) joined(ctx context.Context, s *tags.Set, h *Home) (*tags.Set, bool, error) {
	set := *s
	set.Album, set.AlbumArtist, set.Year = h.Album, h.Artist, h.Year
	set.Track, set.TrackTotal, set.Disc, set.DiscTotal = h.Track, h.Tracks, h.Disc, h.Discs
	set = *e.spell(ctx, &set)
	mine, err := e.DB.TracksBy(ctx, set.AlbumArtist)
	if err != nil {
		return nil, false, err
	}
	dir := ""
	for _, t := range mine {
		if !t.Album || text.Key(match.StoreAlbum(t.Tags.Album)) != text.Key(h.Album) || dir != "" && t.Dir != dir {
			continue
		}
		dir = t.Dir
		if set.Track > 0 && max(1, t.Tags.Disc) == set.Disc && t.Tags.Track == set.Track {
			return nil, false, nil
		}
		o := &t.Tags
		set.Album, set.AlbumArtist, set.Year = o.Album, o.AlbumArtist, o.Year
		set.AlbumArtistIDs, set.AlbumArtists = o.AlbumArtistIDs, o.AlbumArtists
		set.Release, set.ReleaseGroup, set.OriginalDate, set.ReleaseDate = o.Release, o.ReleaseGroup, o.OriginalDate, o.ReleaseDate
		set.DiscTotal = o.DiscTotal
	}
	if set.DiscTotal > 0 && set.Disc > set.DiscTotal {
		return nil, false, nil // it's another edition
	}
	return &set, true, nil
}

// plainAlbum says whether the library has the album without a release of
// MusicBrainz. All songs of an album have to agree on that, or else players
// show it twice.
func (e *Engine) plainAlbum(ctx context.Context, h *Home) (bool, error) {
	mine, err := e.DB.TracksBy(ctx, h.Artist)
	return slices.ContainsFunc(mine, func(t *store.Track) bool {
		return t.Album && t.Tags.Release == "" && text.Key(match.StoreAlbum(t.Tags.Album)) == text.Key(match.StoreAlbum(h.Album))
	}), err
}

// agree gives songs that only the other catalog knows the release of the songs
// that move to the same album with them.
func agree(sets map[string]*tags.Set) {
	same := func(a, b *tags.Set) bool {
		return text.Key(a.AlbumArtist) == text.Key(b.AlbumArtist) && text.Key(match.StoreAlbum(a.Album)) == text.Key(match.StoreAlbum(b.Album))
	}
	for _, s := range sets {
		if s.Release != "" {
			continue
		}
		for _, o := range sets {
			if s != o && same(s, o) && (o.Release != "" || o.Year > s.Year) {
				s.Album, s.AlbumArtist, s.Year = o.Album, o.AlbumArtist, o.Year
				s.AlbumArtistIDs, s.AlbumArtists = o.AlbumArtistIDs, o.AlbumArtists
				s.Release, s.ReleaseGroup, s.OriginalDate, s.ReleaseDate = o.Release, o.ReleaseGroup, o.OriginalDate, o.ReleaseDate
				s.TrackTotal, s.DiscTotal = o.TrackTotal, o.DiscTotal
				if o.Release != "" {
					break
				}
			}
		}
	}
}

func homeAt(s *match.Spot) Home {
	set := library.AlbumTags(s.Release, s.Fit, "")
	return Home{
		Artist: set.AlbumArtist, Album: set.Album, Year: set.Year, Release: set.Release, ReleaseGroup: set.ReleaseGroup, ReleaseTrack: set.ReleaseTrack,
		Disc: set.Disc, Track: set.Track,
	}
}

// letDropsPass waits while a drop needs MusicBrainz.
func (e *Engine) letDropsPass(ctx context.Context) error {
	for {
		ds, err := e.DB.DropsIn(ctx, store.DropWorking)
		if err != nil || len(ds) == 0 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(waitForDrops):
		}
	}
}

// MoveHome moves singles to the albums that sleeve found for them. They keep
// their identity, so playlists and ratings stay.
func (e *Engine) MoveHome(ctx context.Context, songs []string, try bool) (*Effect, error) {
	if !try {
		e.mu.Lock()
		defer e.mu.Unlock()
	}
	all, err := e.DB.Library(ctx)
	if err != nil {
		return nil, err
	}
	homes, err := e.homes(ctx, all)
	if err != nil {
		return nil, err
	}
	p, covers := newPlan(all), map[string]*Home{}
	for _, t := range all {
		h := homes[t.Path]
		if h == nil || !slices.Contains(songs, t.Path) {
			continue
		}
		set, err := e.atHome(ctx, t, h)
		if err != nil {
			return nil, err
		}
		if set != nil {
			p.sets[t.Path] = set
			covers[library.Folder(set)] = h
		}
	}
	agree(p.sets)
	p.countDiscs()
	rs, notes, err := p.finish(func(rel string) bool { return exists(e.LibraryPath(rel)) })
	if err != nil {
		return nil, err
	}
	out := effect(rs, notes)
	if try {
		return out, nil
	}
	if len(rs) == 0 {
		return nil, errNothing
	}
	c := &store.Change{Kind: KindEdited, Title: titleOf(rs), Dir: path.Dir(rs[0].to), Evidence: append([]string{"Moved from the singles to the albums that they belong to"}, describe(rs)...)}
	if err := e.albumCovers(ctx, c, covers); err != nil {
		return nil, err
	}
	if err := e.rewrite(ctx, c, rs); err != nil {
		return nil, err
	}
	out.Change = c.ID
	return out, nil
}

// atHome returns the tags of a song on its album.
func (e *Engine) atHome(ctx context.Context, t *store.Track, h *Home) (*tags.Set, error) {
	plain, err := e.plainAlbum(ctx, h)
	if err != nil {
		return nil, err
	}
	if h.Release == "" || plain {
		set, free, err := e.joined(ctx, &t.Tags, h)
		if err != nil || !free || set.Track == 0 {
			return nil, err
		}
		return set, nil
	}
	r, err := e.MB.Release(ctx, h.Release)
	if errors.Is(err, musicbrainz.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, notThere(err)
	}
	for i := range r.Media {
		for k := range r.Media[i].Tracks {
			x := &r.Media[i].Tracks[k]
			if x.ID != h.ReleaseTrack {
				continue
			}
			label, err := e.labelFor(ctx, r, []*store.Track{t})
			if err != nil {
				return nil, err
			}
			set := e.spell(ctx, library.AlbumTags(r, &match.Fit{Track: x, Medium: r.Media[i].Position}, label))
			set.Genre, set.BPM, set.Moods, set.ID = t.Tags.Genre, t.Tags.BPM, t.Tags.Moods, t.Tags.ID
			return set, nil
		}
	}
	return nil, nil
}

// albumCovers gets the covers of new albums. Without one, the album shows the
// picture inside its first song.
func (e *Engine) albumCovers(ctx context.Context, c *store.Change, albums map[string]*Home) error {
	for dir, h := range albums {
		to := e.LibraryPath(path.Join(dir, coverFile))
		if exists(to) {
			continue
		}
		img, err := e.findCover(ctx, h.Release, h.ReleaseGroup, nil)
		if err != nil {
			e.Log.InfoContext(ctx, "no cover for now", slog.String("album", h.Album), slog.Any("error", err))
			continue
		}
		if img == nil {
			continue
		}
		staged, err := e.stage(img)
		if err != nil {
			return err
		}
		c.Moves = append(c.Moves, store.Move{From: staged, To: to, Size: int64(len(img))})
	}
	return nil
}
