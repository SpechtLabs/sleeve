package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
	"github.com/spechtlabs/sleeve/internal/text"
)

// single places a song that came without its album.
func (e *Engine) single(ctx context.Context, d *store.Drop, row *store.File, x *match.Decision) error {
	r, err := e.MB.Recording(ctx, x.Recording.ID)
	if errors.Is(err, musicbrainz.ErrNotFound) { // AcoustID remembers recordings that MusicBrainz deleted
		return &fileError{fmt.Errorf("MusicBrainz doesn't know the recording %s anymore", x.Recording.ID)}
	}
	if e.Store != nil && errors.Is(err, music.ErrUnreachable) { // AcoustID said who it is, and the other catalog may know the rest
		r, err = heardAs(x.Recording), nil
	}
	if err != nil {
		return fmt.Errorf("ask about %s: %w", row.Path, err)
	}
	it := &item{row: row, file: x.File, set: library.SingleTags(r, x.File.Tags.Year()), evidence: x.Evidence}
	e.mu.Lock()
	defer e.mu.Unlock()
	if done, err := e.fillsGap(ctx, d, it, r); done || err != nil {
		return err
	}
	return e.shelveSong(ctx, d, it)
}

// shelveSong puts a song on the album that it belongs to, or among the singles
// if it has none. The caller holds the lock.
func (e *Engine) shelveSong(ctx context.Context, d *store.Drop, it *item) error {
	it.set = e.spell(ctx, it.set)
	old, err := e.sameSong(ctx, it)
	if err != nil {
		return err
	}
	if len(old) > 0 { // the library has it, so this is about the better copy
		return e.shelveSingle(ctx, d, it)
	}
	spot, listing, err := e.home(ctx, it.set, it.file)
	if err != nil {
		return err
	}
	if listing != nil {
		return e.shelveListed(ctx, d, it, listing)
	}
	if spot == nil {
		if it.label != nil {
			return e.shelveNamed(ctx, d, it, it.label, "The label says it's on “"+it.label.Album+"”")
		}
		return e.shelveSingle(ctx, d, it)
	}
	h := homeAt(spot)
	plain, err := e.plainAlbum(ctx, &h)
	if err != nil {
		return err
	}
	if plain {
		return e.shelveListed(ctx, d, it, &h)
	}
	it.release, it.fit = spot.Release, spot.Fit
	it.evidence = append(slices.Clone(it.evidence), "It belongs to the album “"+spot.Release.Title+"”")
	return e.onAlbum(ctx, d, []*item{it})
}

// heardAs makes do with what AcoustID says about a recording.
func heardAs(h *acoustid.Hit) *musicbrainz.Recording {
	r := &musicbrainz.Recording{ID: h.ID, Title: h.Title, Length: int(h.Duration * 1000)}
	for i, a := range h.Artists {
		c := musicbrainz.Credit{Name: a, Artist: musicbrainz.Artist{Name: a}}
		if i < len(h.Artists)-1 {
			c.JoinPhrase = " & "
		}
		r.ArtistCredit = append(r.ArtistCredit, c)
	}
	return r
}

// home looks for the album of a song: on MusicBrainz, and then in the other
// catalog. If MusicBrainz is busy, one answer is enough.
func (e *Engine) home(ctx context.Context, s *tags.Set, f *music.File) (*match.Spot, *Home, error) {
	group := ""
	if f.Tags.Album != tags.Singles {
		group = f.Tags.Album
	}
	mine, err := e.DB.TracksBy(ctx, s.AlbumArtist)
	if err != nil {
		return nil, nil, err
	}
	m := &match.Matcher{MB: e.MB, Store: e.Store}
	song := &match.Song{Artist: s.Artist, Title: s.Title, Recording: s.Recording, Album: group, Seconds: f.Duration}
	spot, err := m.Home(ctx, song, shelves(mine))
	if spot != nil || e.Store == nil || err != nil && !errors.Is(err, music.ErrUnreachable) {
		return spot, nil, err
	}
	l, other := m.Listed(ctx, song)
	if l != nil && other == nil {
		return nil, listedHome(l), nil
	}
	return nil, nil, cmp.Or(err, other)
}

// shelves lists the albums among some songs.
func shelves(ts []*store.Track) []match.Shelf {
	var out []match.Shelf
	for _, t := range ts {
		if s := (match.Shelf{Group: t.Tags.ReleaseGroup, Release: t.Tags.Release}); t.Album && s.Release != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// named files a song that MusicBrainz has no recording of, under the names
// that its tags and its file name agree on.
func (e *Engine) named(ctx context.Context, d *store.Drop, row *store.File, x *match.Decision) error {
	n := x.Said
	set := &tags.Set{Title: library.Text(n.Title), Artist: library.Text(n.Artist), Year: x.File.Tags.Year(), Album: tags.Singles}
	if len(x.Credit) > 0 {
		library.Credit(set, x.Credit)
	}
	set.AlbumArtist = library.MainArtist(set.Artist)
	if len(x.Credit) > 0 && text.Key(x.Credit[0].Name) == text.Key(set.AlbumArtist) {
		set.AlbumArtistIDs = []string{x.Credit[0].Artist.ID}
	}
	it := &item{row: row, file: x.File, set: set, evidence: x.Evidence}
	if t := x.File.Tags; t.Delivered {
		set.AlbumArtist = cmp.Or(library.Text(t.AlbumArtist), set.AlbumArtist)
		if text.Key(t.Album) != "" {
			it.label = &Home{Artist: set.AlbumArtist, Album: library.Text(match.StoreAlbum(t.Album)), Year: t.Year(), Disc: max(1, t.Disc), Track: t.Track, alone: aloneOn(x)}
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.shelveSong(ctx, d, it)
}

// aloneOn says whether a song seems to be all that its release has: the release
// is called like the song, and nothing else in the drop is on it.
func aloneOn(x *match.Decision) bool {
	t := x.File.Tags
	name, title := text.Key(match.StoreAlbum(t.Album)), text.Key(t.Title)
	if t.Track > 1 || name != title && name != text.Core(t.Title) {
		return false
	}
	return x.Group == nil || !slices.ContainsFunc(x.Group.Files(), func(f *music.File) bool {
		return f != x.File && text.Key(f.Tags.Album) == text.Key(t.Album)
	})
}

// shelveSingle compares a song with what's there and keeps the best copy.
func (e *Engine) shelveSingle(ctx context.Context, d *store.Drop, it *item) error {
	it.set = e.spell(ctx, it.set)
	old, err := e.sameSong(ctx, it)
	if err != nil {
		return err
	}
	var worse []*store.Track
	for _, t := range old {
		v, sure := match.Compare(it.file, &t.File)
		if !sure || v > 0 && t.Album {
			continue // both stay: an album never gives up a single song
		}
		if v <= 0 {
			c := &store.Change{Kind: KindAside, DropID: d.ID, Dir: t.Dir, Title: it.set.Artist + " - " + it.set.Title, Evidence: []string{"The library already has this in the same or better quality"}}
			e.aside(c, it.row, it.file, t)
			return e.apply(ctx, c)
		}
		worse = append(worse, t)
	}
	c := &store.Change{Kind: KindAdded, DropID: d.ID, Evidence: it.evidence}
	for _, t := range worse {
		c.Kind = KindReplaced
		it.set.Keep(worse[0].Tags.Identity())
		e.toAttic(c, e.LibraryPath(t.Path), t.Path, "replaced", t.Tags.Artist+" - "+t.Tags.Title, t.File.Size)
		c.Removed = append(c.Removed, *t)
	}
	return e.shelve(ctx, c, []*item{it}, worse)
}

// sameSong finds other copies of a recording in the library.
func (e *Engine) sameSong(ctx context.Context, it *item) ([]*store.Track, error) {
	exact, err := e.DB.TracksWith(ctx, it.file.SampleMD5)
	if err != nil {
		return nil, err
	}
	byArtist, err := e.DB.TracksBy(ctx, it.set.AlbumArtist)
	if err != nil {
		return nil, err
	}
	for _, t := range byArtist {
		same := (match.SameRecording(it.file, &t.File) || match.PoorerCopy(it.file, &t.File) && text.Key(it.set.Title) == text.Key(t.Tags.Title)) && text.SameVersion(it.set.Title, t.Tags.Title, "edit")
		if same && !slices.ContainsFunc(exact, func(x *store.Track) bool { return x.Path == t.Path }) {
			exact = append(exact, t)
		}
	}
	return exact, nil
}

// fillsGap puts a song into an album that misses exactly this recording.
func (e *Engine) fillsGap(ctx context.Context, d *store.Drop, it *item, r *musicbrainz.Recording) (bool, error) {
	mine, err := e.DB.TracksBy(ctx, it.set.AlbumArtist)
	if err != nil {
		return false, err
	}
	dirs := map[string][]*store.Track{}
	for _, t := range mine {
		if t.Album && slices.ContainsFunc(r.Releases, func(x musicbrainz.Release) bool { return x.ID == t.Tags.Release }) {
			dirs[t.Dir] = append(dirs[t.Dir], t)
		}
	}
	for dir, old := range dirs {
		rel, err := e.MB.Release(ctx, old[0].Tags.Release)
		if err != nil {
			continue // without the track list there's no gap to see
		}
		for i := range rel.Media {
			for k := range rel.Media[i].Tracks {
				t := &rel.Media[i].Tracks[k]
				if t.Recording.ID != r.ID || slices.ContainsFunc(old, func(o *store.Track) bool {
					return o.Tags.Disc == rel.Media[i].Position && o.Tags.Track == t.Position
				}) {
					continue
				}
				it.release, it.fit = rel, &match.Fit{Track: t, Medium: rel.Media[i].Position, OK: true}
				it.evidence = append(slices.Clone(it.evidence), "Your copy of the album was missing this song")
				return true, e.fill(ctx, d, dir, old, []*item{it}, nil)
			}
		}
	}
	return false, nil
}

// stray handles a file that nobody could identify for sure: a rule may know
// it, the library may have it, or a person has to look.
func (e *Engine) stray(ctx context.Context, d *store.Drop, row *store.File, x *match.Decision, rules []*store.Rule, hint string) error {
	known, err := e.DB.TracksWith(ctx, x.File.SampleMD5)
	if err != nil {
		return err
	}
	if len(known) > 0 {
		e.mu.Lock()
		defer e.mu.Unlock()
		c := &store.Change{Kind: KindAside, DropID: d.ID, Dir: known[0].Dir, Title: nameOf(x.File), Evidence: []string{"Exactly this file is in the library already"}}
		e.aside(c, row, x.File, known[0])
		return e.apply(ctx, c)
	}
	guess := suggest(x.File)
	for _, r := range rules {
		if !strings.Contains(strings.ToLower(path.Base(row.Path)), strings.ToLower(r.Pattern)) || contradicts(x, r.Artist) || guess.Title == "" {
			continue
		}
		set := &tags.Set{Title: library.Text(guess.Title), Artist: r.Artist, AlbumArtist: r.Artist, Album: "Singles", Year: x.File.Tags.Year()}
		e.mu.Lock()
		err := e.shelveSong(ctx, d, &item{row: row, file: x.File, set: set, evidence: []string{"Your rule: “" + r.Pattern + "” is by " + r.Artist}})
		e.mu.Unlock()
		if err != nil {
			return err
		}
		return e.DB.UsedRule(ctx, r.ID)
	}
	if x.Kind == match.Named {
		whole, err := e.wholeOf(ctx, x)
		if err != nil {
			return err
		}
		if whole != nil {
			x.Kind, x.Why = match.Ask, match.WhyClip
		}
	}
	if x.Kind == match.Named {
		return e.orAsk(ctx, d, []*item{{row: row, file: x.File}}, e.named(ctx, d, row, x))
	}
	return e.ask(ctx, d, &question{Why: x.Why, Book: hint, Title: nameOf(x.File), Hits: x.Hits, Candidates: summaries(x.Candidates, x.Group), Suggestion: guess}, []*store.File{row}, []*music.File{x.File})
}

// wholeOf finds a song in the library that this file is only a clip of.
func (e *Engine) wholeOf(ctx context.Context, x *match.Decision) (*store.Track, error) {
	mine, err := e.DB.TracksBy(ctx, library.MainArtist(library.Text(x.Said.Artist)))
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(mine, func(t *store.Track) bool {
		return match.IsClip(x.File.Duration, t.File.Duration) && text.Key(t.Tags.Title) == text.Key(x.Said.Title)
	})
	if i < 0 {
		return nil, nil
	}
	return mine[i], nil
}

// contradicts says whether the sound clearly belongs to somebody else.
func contradicts(x *match.Decision, artist string) bool {
	for _, h := range x.Hits {
		if h.Score < 0.9 || h.Duration > 0 && (h.Duration-x.File.Duration > 3 || x.File.Duration-h.Duration > 3) {
			continue
		}
		if !slices.ContainsFunc(h.Artists, func(a string) bool { return text.Similarity(a, artist) >= 0.8 }) {
			return true
		}
	}
	return false
}

// Suggestion fills the form in the inbox.
type Suggestion struct {
	Artist  string `json:"artist"`
	Title   string `json:"title"`
	Album   string `json:"album,omitempty"`
	Year    string `json:"year,omitempty"`
	Pattern string `json:"pattern,omitempty"` // words that could become a rule
}

var (
	coverBy     = regexp.MustCompile(`(?i)\bcover(?:ed)? by ([^()\[\]]+)`)
	coverNote   = regexp.MustCompile(`(?i)[(\[]([^()\[\]]*\bcover\b[^()\[\]]*)[)\]]`)
	coverStyle  = regexp.MustCompile(`(?i)\b(vocal|guitar|metal|rock|piano|acoustic|drum|bass|full|band|live|style|post-hardcore|cover)\b`)
	artistTitle = regexp.MustCompile(`^(.+?)\s+[-–—]\s+(.+)$`)
	leading     = regexp.MustCompile(`^\d{1,3}\s*[-._ ]\s*`)
	ripSuffix   = regexp.MustCompile(`(?i)_opus-best$|\s*[(\[](official|lyric|audio|music|hd|hq|4k)[^()\[\]]*[)\]]`)
)

// suggest reads artist and title from the tags and the file name. For a cover
// the performer is the artist, whoever wrote the song.
func suggest(f *music.File) Suggestion {
	s := Suggestion{Artist: f.Tags.Artist, Title: f.Tags.Title, Album: f.Tags.Album, Year: f.Tags.Year()}
	name := text.Repair(strings.TrimSuffix(path.Base(f.Path), path.Ext(f.Path)))
	name = strings.TrimSpace(leading.ReplaceAllString(ripSuffix.ReplaceAllString(name, ""), ""))
	note, performer := "", ""
	if m := coverNote.FindStringSubmatch(name); m != nil {
		note = m[0]
		performer = strings.TrimSpace(coverStyle.ReplaceAllString(m[1], ""))
	}
	if m := coverBy.FindStringSubmatch(name); m != nil {
		performer = strings.TrimSpace(m[1])
	}
	rest := strings.TrimSpace(strings.Replace(name, note, "", 1))
	m := artistTitle.FindStringSubmatch(rest)
	if note != "" || performer != "" {
		s.Pattern = strings.TrimSpace(note)
		if m != nil {
			s.Title = m[2]
		}
		if performer != "" {
			s.Artist = strings.Join(strings.Fields(performer), " ")
		}
		s.Album = ""
		return s
	}
	if m != nil {
		if s.Artist == "" {
			s.Artist = m[1]
		}
		if s.Title == "" {
			s.Title = m[2]
		}
	}
	if s.Title == "" {
		s.Title = rest
	}
	return s
}

// leftovers moves everything that isn't music to the attic, once nothing
// waits for an answer anymore.
func (e *Engine) leftovers(ctx context.Context, d *store.Drop) error {
	count, err := e.DB.CountFiles(ctx, d.ID)
	if err != nil {
		return err
	}
	if count[store.FileAsked]+count[store.FileNew] > 0 {
		return nil // covers may still be needed
	}
	root := e.DropDir(d.ID)
	c := &store.Change{Kind: KindAside, DropID: d.ID, Title: d.Name, Evidence: []string{"Files of the drop that aren't music"}}
	err = filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err != nil || !de.Type().IsRegular() || strings.HasPrefix(de.Name(), ".") {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		size := int64(0)
		if st, err := de.Info(); err == nil {
			size = st.Size()
		}
		rel = strings.TrimSuffix(filepath.ToSlash(rel), sidecar)
		e.toAttic(c, p, rel, "not-music", path.Base(rel), size)
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("clear the drop: %w", err)
	}
	if len(c.Moves) > 0 {
		if err := e.apply(ctx, c); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(root); err != nil { // only folders and hidden system files are left
		return fmt.Errorf("clear the drop: %w", err)
	}
	return nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func writeCover(p string, img []byte) error {
	if err := os.WriteFile(p, img, 0o644); err != nil { //nolint:gosec // the media server reads it as another user
		return fmt.Errorf("write cover: %w", err)
	}
	return syncFile(p)
}
