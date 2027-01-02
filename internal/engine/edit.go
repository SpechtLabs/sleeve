package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
	"github.com/spechtlabs/sleeve/internal/text"
)

// Fields are the tags that a person typed. Nil leaves a tag as it is, and an
// empty text or a zero clears it.
type Fields struct {
	Title       *string `json:"title"`
	Artist      *string `json:"artist"`
	AlbumArtist *string `json:"albumartist"`
	Album       *string `json:"album"`
	Year        *string `json:"year"`
	Genre       *string `json:"genre"`
	Track       *int    `json:"track"`
	Disc        *int    `json:"disc"`
	// Single takes the songs off their album.
	Single bool `json:"single"`
}

// Retag is one step of an edit: the same new tags for some songs.
type Retag struct {
	Songs []string `json:"songs"` // paths below the library
	Set   Fields   `json:"set"`
}

// Effect is what an edit does, or would do.
type Effect struct {
	Folders []FolderMove `json:"folders"`
	Paths   [][2]string  `json:"paths"`           // old and new, only where they differ
	Notes   []string     `json:"notes"`           // what else a person should know
	Names   []SongNames  `json:"names,omitempty"` // the artists that got a name of their own
	Change  int64        `json:"change,omitempty"`
	Songs   int          `json:"songs"`
}

// FolderMove counts the songs that go from one folder to another.
type FolderMove struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Songs int    `json:"songs"`
}

var yearText = regexp.MustCompile(`^\d{4}$`)

const maxNumber = 999

func answer(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrAnswer}, args...)...)
}

var errNothing = answer("Nothing would change.")

// rewrite is a song on its way to new tags.
type rewrite struct {
	track *store.Track
	set   *tags.Set
	to    string
	kept  string // the old cover, in the attic
	pic   tags.Picture
}

func (r *rewrite) moves() bool { return r.to != r.track.Path }

// Edit gives songs new tags and moves them where these tags belong. With try
// it only says what would happen.
func (e *Engine) Edit(ctx context.Context, steps []Retag, try bool) (*Effect, error) {
	if !try {
		e.mu.Lock()
		defer e.mu.Unlock()
	}
	all, err := e.DB.Library(ctx)
	if err != nil {
		return nil, err
	}
	p := newPlan(all)
	for _, s := range steps {
		if err := p.retag(s); err != nil {
			return nil, err
		}
	}
	p.follow()
	rs, notes, err := p.finish(func(rel string) bool { return exists(e.LibraryPath(rel)) })
	if err != nil {
		return nil, err
	}
	return e.edit(ctx, rs, notes, nil, try)
}

// edit carries out a finished plan and says what it did.
func (e *Engine) edit(ctx context.Context, rs []*rewrite, notes, evidence []string, try bool) (*Effect, error) {
	out := effect(rs, notes)
	if try {
		return out, nil
	}
	if len(rs) == 0 {
		return nil, errNothing
	}
	c := &store.Change{Kind: KindEdited, Title: titleOf(rs), Dir: path.Dir(rs[0].to), Evidence: append(evidence, describe(rs)...)}
	if err := e.rewrite(ctx, c, rs); err != nil {
		return nil, err
	}
	out.Change = c.ID
	return out, nil
}

// plan works out what new tags mean for a whole library.
type plan struct {
	byPath map[string]*store.Track
	sets   map[string]*tags.Set // the new tags of every song that a person or a rule touched
	all    []*store.Track
}

func newPlan(all []*store.Track) *plan {
	p := &plan{all: all, byPath: make(map[string]*store.Track, len(all)), sets: map[string]*tags.Set{}}
	for _, t := range all {
		p.byPath[t.Path] = t
	}
	return p
}

// touch returns the new tags of a song, which start as the old ones.
func (p *plan) touch(song string) (*tags.Set, error) {
	if s := p.sets[song]; s != nil {
		return s, nil
	}
	t := p.byPath[song]
	if t == nil {
		return nil, answer("“%s” isn't in the library any more. Reload the page.", path.Base(song))
	}
	s := t.Tags
	p.sets[song] = &s
	return &s, nil
}

func (p *plan) retag(step Retag) error {
	x := &step.Set
	if x.Year != nil {
		if y := strings.TrimSpace(*x.Year); y != "" && !yearText.MatchString(y) {
			return answer("A year has four digits, like 1997.")
		}
	}
	for _, n := range []*int{x.Track, x.Disc} {
		if n != nil && (*n < 0 || *n > maxNumber) {
			return answer("Track and disc numbers go from 1 to %d.", maxNumber)
		}
	}
	for _, need := range []struct {
		v    *string
		name string
	}{{x.Title, "title"}, {x.Artist, "artist"}, {x.AlbumArtist, "album artist"}, {x.Album, "album"}} {
		if need.v != nil && library.Text(*need.v) == "" {
			return answer("A song needs an %s, or its file has no name.", need.name)
		}
	}
	for _, song := range step.Songs {
		s, err := p.touch(song)
		if err != nil {
			return err
		}
		x.into(s)
	}
	return nil
}

func (x *Fields) into(s *tags.Set) {
	for _, f := range []struct {
		from *string
		to   *string
	}{{x.Title, &s.Title}, {x.Artist, &s.Artist}, {x.AlbumArtist, &s.AlbumArtist}, {x.Album, &s.Album}, {x.Year, &s.Year}, {x.Genre, &s.Genre}} {
		if f.from != nil {
			*f.to = library.Text(*f.from)
		}
	}
	if x.Track != nil {
		s.Track = *x.Track
	}
	if x.Disc != nil {
		s.Disc = *x.Disc
	}
	if x.Single {
		s.Album, s.Track, s.Disc = tags.Singles, 0, 0
		if x.AlbumArtist == nil {
			s.AlbumArtist = library.MainArtist(s.Artist)
		}
	}
}

// follow brings the tags in line that a person doesn't see: identifiers,
// dates and totals.
func (p *plan) follow() {
	ids, names := p.artists()
	for _, song := range slices.Sorted(maps.Keys(p.sets)) {
		old, s := &p.byPath[song].Tags, p.sets[song]
		if s.Artist != old.Artist {
			s.ArtistIDs = knownFor(ids, s.Artist, old.Artist, old.ArtistIDs)
			s.Artists = knownFor(names, s.Artist, old.Artist, old.Artists)
		}
		if s.AlbumArtist != old.AlbumArtist {
			s.AlbumArtistIDs = knownFor(ids, s.AlbumArtist, old.AlbumArtist, old.AlbumArtistIDs)
			s.AlbumArtists = knownFor(names, s.AlbumArtist, old.AlbumArtist, old.AlbumArtists)
		}
		if s.Year != old.Year && !strings.HasPrefix(s.OriginalDate, s.Year) || s.Year == "" {
			s.OriginalDate = s.Year
		}
		switch {
		case s.Single():
			if !old.Single() {
				leaveAlbum(s)
			}
		case !library.SameName(library.Folder(s), library.Folder(old)):
			p.joinAlbum(song, s)
		}
		if s.TrackTotal > 0 {
			s.TrackTotal = max(s.TrackTotal, s.Track)
		}
	}
	p.countDiscs()
}

// artists collects what the library knows about artists: their identifiers,
// and the names of those who share a credit.
func (p *plan) artists() (ids, names map[string][]string) {
	ids, names = map[string][]string{}, map[string][]string{}
	note := func(into map[string][]string, credit string, what []string) {
		if len(what) > 0 && into[credit] == nil {
			into[credit] = what
		}
	}
	for _, t := range p.all {
		note(ids, t.Tags.Artist, t.Tags.ArtistIDs)
		note(ids, t.Tags.AlbumArtist, t.Tags.AlbumArtistIDs)
		note(names, t.Tags.Artist, t.Tags.Artists)
		note(names, t.Tags.AlbumArtist, t.Tags.AlbumArtists)
	}
	return ids, names
}

// knownFor finds the identifiers or names behind a new credit. Another
// spelling is still the same artist, and a credit that nobody knows has none.
func knownFor(known map[string][]string, name, old string, was []string) []string {
	if k := known[name]; k != nil {
		return k
	}
	if text.Key(name) == text.Key(old) {
		return was
	}
	return nil
}

func leaveAlbum(s *tags.Set) {
	s.Release, s.ReleaseGroup, s.ReleaseTrack, s.ReleaseDate = "", "", "", ""
	s.TrackTotal, s.DiscTotal = 0, 0
}

// joinAlbum makes a song part of the album that its folder belongs to. An
// album that moves as a whole stays what it was.
func (p *plan) joinAlbum(song string, s *tags.Set) {
	folder := library.Folder(s)
	var host *tags.Set
	for _, t := range p.all {
		if x := p.sets[t.Path]; x != nil && !library.SameName(library.Folder(x), library.Folder(&t.Tags)) {
			continue // on its way as well
		}
		if t.Tags.Single() || !library.SameName(library.Folder(&t.Tags), folder) {
			continue
		}
		if host == nil || t.Tags.Disc == s.Disc && host.Disc != s.Disc {
			host = &t.Tags
		}
	}
	if host != nil {
		s.Release, s.ReleaseGroup, s.ReleaseTrack = host.Release, host.ReleaseGroup, ""
		s.OriginalDate, s.ReleaseDate = host.OriginalDate, host.ReleaseDate
		s.AlbumArtistIDs, s.AlbumArtists = host.AlbumArtistIDs, host.AlbumArtists
		s.TrackTotal, s.DiscTotal = host.TrackTotal, host.DiscTotal
		if s.Disc == 0 {
			s.Disc = host.Disc
		}
		return
	}
	dir := p.byPath[song].Dir
	for _, t := range p.all {
		if t.Dir != dir {
			continue
		}
		if x := p.sets[t.Path]; x == nil || !library.SameName(library.Folder(x), folder) {
			leaveAlbum(s)
			return
		}
	}
}

// countDiscs gives all songs of a changed album the same number of discs,
// because their file names depend on it.
func (p *plan) countDiscs() {
	discs := map[string]int{}
	for _, s := range p.sets {
		if !s.Single() {
			k := strings.ToLower(library.Folder(s))
			discs[k] = max(discs[k], s.Disc, s.DiscTotal)
		}
	}
	for _, t := range p.all {
		s := p.sets[t.Path]
		if s == nil {
			s = &t.Tags
		}
		n := discs[strings.ToLower(library.Folder(s))]
		if n <= 1 || s.Single() || s.DiscTotal == n && s.Disc > 0 {
			continue
		}
		s, _ = p.touch(t.Path) // it's in the library, that's where it came from
		s.DiscTotal, s.Disc = n, max(1, s.Disc)
	}
}

// finish turns the new tags into file names and looks for clashes.
func (p *plan) finish(onDisk func(string) bool) ([]*rewrite, []string, error) {
	var rs []*rewrite
	leaving := map[string]bool{} // names that become free
	for _, t := range p.all {
		s := p.sets[t.Path]
		if s == nil {
			continue
		}
		s.Keep(t.Tags.Identity())
		if sameTags(s, &t.Tags) {
			continue
		}
		if s.Identity() == "" {
			s.ID = newID()
		}
		r := &rewrite{track: t, set: s, to: t.Path}
		extension := path.Ext(t.Path)
		if to := library.Path(s, extension); to != library.Path(&t.Tags, extension) {
			r.to = to
		}
		if r.moves() {
			leaving[strings.ToLower(t.Path)] = true
		}
		rs = append(rs, r)
	}
	taken := map[string]bool{}
	for _, t := range p.all {
		if k := strings.ToLower(t.Path); !leaving[k] {
			taken[k] = true
		}
	}
	for _, r := range rs {
		if !r.moves() {
			continue
		}
		extension := path.Ext(r.to)
		base := strings.TrimSuffix(r.to, extension)
		for n := 2; ; n++ {
			k := strings.ToLower(r.to)
			if !taken[k] && (leaving[k] || !onDisk(r.to)) {
				taken[k] = true
				break
			}
			if !r.set.Single() {
				return nil, nil, answer("“%s” already has a file named “%s”. Give one of them another title or number.", path.Base(path.Dir(r.to)), path.Base(r.to))
			}
			r.to = fmt.Sprintf("%s (%d)%s", base, n, extension)
		}
	}
	return rs, p.notes(rs), nil
}

// notes says what a person may not expect.
func (p *plan) notes(rs []*rewrite) []string {
	type place struct {
		folder      string
		disc, track int
	}
	touched, songs := map[string]bool{}, map[place]int{}
	for _, r := range rs {
		if !r.set.Single() {
			touched[strings.ToLower(path.Dir(r.to))] = true
		}
	}
	for _, t := range p.all {
		s := p.sets[t.Path]
		if s == nil {
			s = &t.Tags
		}
		if k := strings.ToLower(library.Folder(s)); touched[k] && s.Track > 0 {
			songs[place{k, max(1, s.Disc), s.Track}]++
		}
	}
	twice := map[string][]string{}
	for at, n := range songs {
		if n > 1 {
			twice[at.folder] = append(twice[at.folder], fmt.Sprint(at.track))
		}
	}
	out := make([]string, 0, len(twice))
	for _, k := range slices.Sorted(maps.Keys(twice)) {
		slices.Sort(twice[k])
		name := k
		for _, r := range rs {
			if strings.EqualFold(path.Dir(r.to), k) {
				name = path.Base(path.Dir(r.to))
				break
			}
		}
		out = append(out, fmt.Sprintf("“%s” would have more than one track %s.", name, strings.Join(twice[k], ", ")))
	}
	return out
}

func sameTags(a, b *tags.Set) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && string(x) == string(y)
}

func effect(rs []*rewrite, notes []string) *Effect {
	out := &Effect{Folders: []FolderMove{}, Paths: [][2]string{}, Notes: notes, Songs: len(rs)}
	if out.Notes == nil {
		out.Notes = []string{}
	}
	for _, r := range rs {
		if !r.moves() {
			continue
		}
		out.Paths = append(out.Paths, [2]string{r.track.Path, r.to})
		from, to := path.Dir(r.track.Path), path.Dir(r.to)
		if from == to {
			continue
		}
		i := slices.IndexFunc(out.Folders, func(f FolderMove) bool { return f.From == from && f.To == to })
		if i < 0 {
			i = len(out.Folders)
			out.Folders = append(out.Folders, FolderMove{From: from, To: to})
		}
		out.Folders[i].Songs++
	}
	return out
}

// titleOf names an edit in the history: a song, an album, an artist or a
// number.
func titleOf(rs []*rewrite) string {
	first := rs[0].set
	if len(rs) == 1 {
		return first.Artist + " - " + first.Title
	}
	album, artist := true, true
	for _, r := range rs {
		album = album && r.set.Album == first.Album
		artist = artist && r.set.AlbumArtist == first.AlbumArtist
	}
	switch {
	case album && artist:
		return first.AlbumArtist + " - " + first.Album
	case artist:
		return fmt.Sprintf("%s - %d songs", first.AlbumArtist, len(rs))
	}
	return fmt.Sprintf("%d songs", len(rs))
}

// describe puts an edit into words, one line per tag.
func describe(rs []*rewrite) []string {
	var out []string
	for _, f := range []struct {
		of   func(*tags.Set) string
		name string
	}{
		{func(s *tags.Set) string { return s.Title }, "Title"},
		{func(s *tags.Set) string { return s.Artist }, "Artist"},
		{func(s *tags.Set) string { return strings.Join(s.Artists, " / ") }, "Artists on their own"},
		{func(s *tags.Set) string { return s.AlbumArtist }, "Album artist"},
		{func(s *tags.Set) string { return strings.Join(s.AlbumArtists, " / ") }, "Album artists on their own"},
		{func(s *tags.Set) string { return strings.Join(s.Producers, " / ") }, "Producer"},
		{func(s *tags.Set) string { return s.Album }, "Album"},
		{func(s *tags.Set) string { return s.Year }, "Year"},
		{func(s *tags.Set) string { return s.Genre }, "Genre"},
		{func(s *tags.Set) string { return digits(s.BPM) }, "Tempo"},
		{func(s *tags.Set) string { return strings.Join(s.Moods, ", ") }, "Mood"},
		{func(s *tags.Set) string { return digits(s.Track) }, "Track"},
		{func(s *tags.Set) string { return digits(s.Disc) }, "Disc"},
		{func(s *tags.Set) string { return s.Release }, "MusicBrainz release"},
	} {
		n, from, to := 0, map[string]bool{}, map[string]bool{}
		for _, r := range rs {
			if a, b := f.of(&r.track.Tags), f.of(r.set); a != b {
				n++
				from[a], to[b] = true, true
			}
		}
		if n == 0 {
			continue
		}
		on := ""
		if len(rs) > 1 {
			on = fmt.Sprintf(" on %d songs", n)
			if n == 1 {
				on = " on 1 song"
			}
		}
		switch {
		case len(to) > 1:
			out = append(out, f.name+" changed"+on)
		case len(from) == 1:
			out = append(out, f.name+": "+orNothing(from)+" → "+orNothing(to)+on)
		default:
			out = append(out, f.name+" is now "+orNothing(to)+on)
		}
	}
	for _, r := range rs {
		if r.pic.Change {
			if r.pic.Cover == nil {
				return append(out, "Cover removed")
			}
			return append(out, "New cover")
		}
	}
	return out
}

func digits(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprint(n)
}

// orNothing returns the only value of a set.
func orNothing(values map[string]bool) string {
	for v := range values {
		if v != "" {
			return v
		}
	}
	return "none"
}

// undoEdits writes the old tags back. The caller holds the lock.
func (e *Engine) undoEdits(ctx context.Context, c *store.Change) error {
	u := &store.Change{Kind: KindUndo, Title: c.Title, Dir: c.Dir, Undoes: c.ID}
	leaving := map[string]bool{}
	for i := range c.Edits {
		leaving[strings.ToLower(c.Edits[i].To)] = true
	}
	rs := make([]*rewrite, 0, len(c.Edits))
	for i := range c.Edits {
		x := &c.Edits[i]
		t, err := e.DB.Track(ctx, x.To)
		if err != nil {
			return err
		}
		if t == nil || !unchanged(&t.Tags, &x.New) {
			return errLater
		}
		if x.From != x.To && !leaving[strings.ToLower(x.From)] && e.occupied(ctx, x.From) {
			return fmt.Errorf("%s: %w", x.From, errOccupied)
		}
		x.Old.Keep(t.Tags.Identity())
		r := &rewrite{track: t, set: &x.Old, to: x.From}
		if x.Picture {
			if sumOf(tags.Cover(e.LibraryPath(x.To))) != x.Cover {
				return errLater
			}
			if r.pic, err = e.keptPicture(x.Kept); err != nil {
				return err
			}
		}
		rs = append(rs, r)
	}
	for _, m := range c.Moves { // folder pictures that came with the change
		rel, err := filepath.Rel(e.cfg.Library, m.To)
		if err != nil || path.Base(filepath.ToSlash(rel)) != coverFile || !below(m.From, e.work()) || !exists(m.To) {
			continue
		}
		if rel = filepath.ToSlash(rel); rs[0].pic.Change {
			e.toAttic(u, m.To, rel, whyCover, c.Title, m.Size)
		}
	}
	for _, a := range c.Attic {
		if path.Base(a.Was) != coverFile { // a cover from inside a song goes back into the song
			continue
		}
		if !exists(e.AtticPath(a.Path)) {
			return errNoCover
		}
		to := e.LibraryPath(a.Was)
		if exists(to) && !slices.ContainsFunc(u.Moves, func(m store.Move) bool { return m.From == to }) {
			e.toAttic(u, to, a.Was, whyCover, a.Title, 0)
		}
		u.Moves = append(u.Moves, store.Move{From: e.AtticPath(a.Path), To: to, Size: a.Size})
		u.Emptied = append(u.Emptied, a)
	}
	return e.rewrite(ctx, u, rs)
}
