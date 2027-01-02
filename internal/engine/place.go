package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

// WhyReplace asks whether a new copy should replace the one in the library.
const WhyReplace = "replace"

// place brings every decision into the library, the attic or the inbox.
func (e *Engine) place(ctx context.Context, d *store.Drop, rows []*store.File, ds []*match.Decision) error {
	row := map[*music.File]*store.File{}
	for i, x := range ds {
		row[x.File] = rows[i]
	}
	hints, err := e.hiddenBooks(ctx, d, ds, row)
	if err != nil {
		return err
	}
	albums, asks := map[string][]*item{}, map[*match.Group][]*match.Decision{}
	tagged := map[*match.Group][]*match.Decision{}
	var singles, loose, copies []*match.Decision
	for _, x := range ds {
		if row[x.File].State != store.FileNew {
			continue // done before a restart
		}
		switch x.Kind {
		case match.Album:
			r := x.Candidate.Release
			albums[r.ID] = append(albums[r.ID], &item{row: row[x.File], file: x.File, release: r, fit: x.Fit, evidence: x.Evidence})
		case match.Single:
			singles = append(singles, x)
		case match.Named:
			loose = append(loose, x)
		case match.Tagged:
			tagged[x.Group] = append(tagged[x.Group], x)
		case match.Duplicate:
			copies = append(copies, x)
		case match.Ask:
			if x.Group != nil && (len(x.Group.Files()) > 1 || !x.Group.Loose) {
				asks[x.Group] = append(asks[x.Group], x)
			} else {
				loose = append(loose, x)
			}
		}
	}
	total := len(albums) + len(tagged) + len(singles) + len(loose) + len(asks)
	n := 0
	next := func() { e.step(d, StepShelve, n, total); n++ }
	for _, items := range inOrder(albums) {
		next()
		if err := e.orAsk(ctx, d, items, e.album(ctx, d, items)); err != nil {
			return err
		}
	}
	for _, g := range sortedGroups(tagged) {
		next()
		if err := e.tagged(ctx, d, g, tagged[g], row, hints); err != nil {
			return err
		}
	}
	for _, x := range singles {
		next()
		err := e.single(ctx, d, row[x.File], x)
		if err := e.orAsk(ctx, d, []*item{{row: row[x.File], file: x.File}}, err); err != nil {
			return err
		}
	}
	if err := e.copies(ctx, d, copies, row); err != nil {
		return err
	}
	rules, err := e.DB.Rules(ctx)
	if err != nil {
		return err
	}
	for _, x := range loose {
		next()
		if err := e.stray(ctx, d, row[x.File], x, rules, hints[x.File]); err != nil {
			return err
		}
	}
	for _, g := range sortedGroups(asks) {
		next()
		if err := e.askGroup(ctx, d, g, asks[g], row, hints); err != nil {
			return err
		}
	}
	return e.leftovers(ctx, d)
}

// WhyFailed means that a file couldn't be tagged safely.
const WhyFailed = "failed"

// orAsk turns a problem with single files into a question.
func (e *Engine) orAsk(ctx context.Context, d *store.Drop, items []*item, err error) error {
	var bad *fileError
	if !errors.As(err, &bad) {
		return err
	}
	rows, files := make([]*store.File, 0, len(items)), make([]*music.File, 0, len(items))
	for _, it := range items {
		it.row.State, it.row.Result = store.FileNew, ""
		rows, files = append(rows, it.row), append(files, it.file)
	}
	files[0].Error = bad.Error()
	return e.ask(ctx, d, &question{Why: WhyFailed, Title: nameOf(files[0]), Suggestion: suggest(files[0])}, rows, files)
}

// inOrder sorts albums so that the plain edition gets the plain folder name,
// whatever order the files came in.
func inOrder(albums map[string][]*item) [][]*item {
	out := make([][]*item, 0, len(albums))
	for _, items := range albums {
		out = append(out, items)
	}
	slices.SortFunc(out, func(a, b []*item) int {
		x, y := a[0].release, b[0].release
		return cmp.Or(
			strings.Compare(x.ReleaseGroup.ID, y.ReleaseGroup.ID),
			plain(x)-plain(y),
			cmp.Compare(len(b), len(a)),
			strings.Compare(x.Date, y.Date),
			strings.Compare(x.ID, y.ID),
		)
	})
	return out
}

func plain(r *musicbrainz.Release) int {
	if r.Disambiguation == "" {
		return 0
	}
	return 1
}

func sortedGroups(m map[*match.Group][]*match.Decision) []*match.Group {
	out := make([]*match.Group, 0, len(m))
	for g := range m {
		out = append(out, g)
	}
	slices.SortFunc(out, func(a, b *match.Group) int { return strings.Compare(a.Key, b.Key) })
	return out
}

// pair is a dropped file and the song in the library that it repeats.
type pair struct {
	it  *item
	old *store.Track
}

// album places the files of one release.
func (e *Engine) album(ctx context.Context, d *store.Drop, items []*item) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.onAlbum(ctx, d, items)
}

// onAlbum does that while the caller holds the lock.
func (e *Engine) onAlbum(ctx context.Context, d *store.Drop, items []*item) error {
	r := items[0].release
	dir, old, err := e.sameAlbum(ctx, items)
	if err != nil {
		return err
	}
	if dir == "" {
		return e.newAlbum(ctx, d, items)
	}
	pairs, gaps, uncovered := compareAlbum(items, old)
	better, worse, unsure := 0, 0, 0
	for _, p := range pairs {
		switch v, sure := match.Compare(p.it.file, &p.old.File); {
		case !sure:
			unsure++
		case v > 0:
			better++
		case v < 0:
			worse++
		}
	}
	switch {
	case better+unsure == 0: // nothing new, except maybe songs that were missing
		return e.fill(ctx, d, dir, old, gaps, pairs)
	case unsure == 0 && worse == 0 && len(uncovered) == 0:
		return e.replace(ctx, d, old, items)
	default:
		return e.askReplace(ctx, d, r, dir, old, items)
	}
}

// sameAlbum finds the folder that holds the same album already: the same
// release, or another pressing with the same recordings.
func (e *Engine) sameAlbum(ctx context.Context, items []*item) (string, []*store.Track, error) {
	r := items[0].release
	all, err := e.DB.TracksOfGroup(ctx, r.ReleaseGroup.ID)
	if err != nil {
		return "", nil, err
	}
	dirs, names := map[string][]*store.Track{}, []string{}
	for _, t := range all {
		if !t.Album {
			continue
		}
		if dirs[t.Dir] == nil {
			names = append(names, t.Dir)
		}
		dirs[t.Dir] = append(dirs[t.Dir], t)
	}
	for _, n := range names {
		if dirs[n][0].Tags.Release == r.ID {
			return n, dirs[n], nil
		}
	}
	tracks := 0
	for i := range r.Media {
		tracks += r.Media[i].TrackCount
	}
	for _, n := range names {
		pairs, gaps, uncovered := compareAlbum(items, dirs[n])
		incomplete := len(items) < tracks && len(pairs) > 0
		if len(gaps) == 0 && (len(uncovered) == 0 || incomplete) {
			return n, dirs[n], nil
		}
	}
	return "", nil, nil
}

// compareAlbum pairs dropped files with songs in a folder. Gaps are songs the
// folder doesn't have, uncovered are songs the drop doesn't have.
func compareAlbum(items []*item, old []*store.Track) (pairs []pair, gaps []*item, uncovered []*store.Track) {
	used := map[*store.Track]bool{}
	find := func(fits func(*store.Track) bool) *store.Track {
		for _, t := range old {
			if !used[t] && fits(t) {
				used[t] = true
				return t
			}
		}
		return nil
	}
	for _, it := range items {
		t := find(func(t *store.Track) bool {
			return t.Tags.Release == it.release.ID && t.Tags.Disc == it.fit.Medium && t.Tags.Track == it.fit.Track.Position
		})
		if t == nil {
			t = find(func(t *store.Track) bool {
				return t.Tags.Recording != "" && t.Tags.Recording == it.fit.Track.Recording.ID && match.SameRecording(it.file, &t.File)
			})
		}
		if t == nil {
			t = find(func(t *store.Track) bool {
				return t.Tags.Track == it.fit.Track.Position && match.SameRecording(it.file, &t.File)
			})
		}
		if t == nil {
			gaps = append(gaps, it)
			continue
		}
		pairs = append(pairs, pair{it, t})
	}
	for _, t := range old {
		if !used[t] {
			uncovered = append(uncovered, t)
		}
	}
	return pairs, gaps, uncovered
}

var editionYear = regexp.MustCompile(`^\d{4}`)

// edition finds a label if another release already has the plain folder name.
func (e *Engine) edition(ctx context.Context, r *musicbrainz.Release, fit *match.Fit) (string, error) {
	for _, l := range editionLabels(r) {
		dir := e.spell(ctx, library.AlbumTags(r, fit, l))
		ts, err := e.DB.TracksIn(ctx, library.Folder(dir))
		if err != nil {
			return "", err
		}
		if len(ts) == 0 {
			return l, nil
		}
	}
	return r.ID, nil
}

// editionLabels lists what can tell an edition from the others, the nicest
// first.
func editionLabels(r *musicbrainz.Release) []string {
	labels := []string{""}
	if r.Disambiguation != "" {
		labels = append(labels, r.Disambiguation)
	}
	if r.Country != "" && r.Country != "XW" && r.Country != "XE" {
		labels = append(labels, r.Country+" edition")
	}
	if y := editionYear.FindString(r.Date); y != "" {
		labels = append(labels, y+" edition")
	}
	return append(labels, r.ID[:8])
}

// spell uses the spelling of an artist that the library already has.
func (e *Engine) spell(ctx context.Context, s *tags.Set) *tags.Set {
	if len(s.Artists)+len(s.AlbumArtists)+len(s.Producers) > 0 {
		if all, err := e.DB.Library(ctx); err == nil {
			spellingOf(all).use(s)
		}
	}
	known, err := e.DB.TracksBy(ctx, s.AlbumArtist)
	if err != nil || len(known) == 0 {
		return s
	}
	name := known[0].Tags.AlbumArtist
	if s.Artist == s.AlbumArtist {
		s.Artist = name
	}
	s.AlbumArtist = name
	return s
}

func (e *Engine) newAlbum(ctx context.Context, d *store.Drop, items []*item) error {
	r := items[0].release
	label, err := e.edition(ctx, r, items[0].fit)
	if err != nil {
		return err
	}
	for _, it := range items {
		it.set = e.spell(ctx, library.AlbumTags(r, it.fit, label))
	}
	c := &store.Change{Kind: KindAdded, DropID: d.ID, Evidence: items[0].evidence}
	return e.shelve(ctx, c, items, nil)
}

// shelve builds the finished files and moves them in, together with whatever
// the change already contains.
func (e *Engine) shelve(ctx context.Context, c *store.Change, items []*item, old []*store.Track) error {
	files := make([]*music.File, 0, len(items))
	for _, it := range items {
		files = append(files, it.file)
	}
	for _, it := range items {
		if it.set.Identity() == "" {
			it.set.ID = newID()
		}
	}
	first := items[0].set
	album := !first.Single()
	genre := commonGenre(files)
	for _, it := range items {
		it.set.Genre = genre
	}
	if err := e.detailsFor(ctx, items); err != nil {
		return err
	}
	img, err := e.findCover(ctx, first.Release, first.ReleaseGroup, files)
	if err != nil {
		return err
	}
	staged, facts, err := e.buildAll(ctx, items, img)
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for i, it := range items {
		staged, f := staged[i], facts[i]
		rel := library.Path(it.set, filepath.Ext(staged))
		for n := 2; taken[strings.ToLower(rel)] || it.set.Track == 0 && e.occupied(ctx, rel); n++ {
			base := library.Path(it.set, "")
			rel = fmt.Sprintf("%s (%d)%s", base, n, filepath.Ext(staged))
		}
		taken[strings.ToLower(rel)] = true
		c.Moves = append(c.Moves, store.Move{From: staged, To: e.LibraryPath(rel), Size: f.Size})
		c.Added = append(c.Added, store.Track{Path: rel, Dir: path.Dir(rel), Tags: *it.set, File: f, Album: album})
		c.Settled = append(c.Settled, store.Settled{ID: it.row.ID, State: store.FileShelved, Result: rel})
		c.Spent = append(c.Spent, it.file.Disk)
		it.row.State, it.row.Result = store.FileShelved, rel
	}
	c.Dir = path.Dir(c.Added[0].Path)
	if c.Title == "" {
		c.Title = first.AlbumArtist + " - " + first.Album
		if !album {
			c.Title = first.Artist + " - " + first.Title
		}
	}
	if album && img != nil && len(old) == 0 {
		staged := filepath.Join(e.work(), fmt.Sprintf("cover-%d.jpg", items[0].row.ID))
		if err := writeCover(staged, img); err != nil {
			return err
		}
		if to := e.LibraryPath(path.Join(c.Dir, coverFile)); !exists(to) {
			c.Moves = append(c.Moves, store.Move{From: staged, To: to})
		}
	}
	return e.apply(ctx, c)
}

// buildAll makes the finished files of an album side by side. If one fails,
// none of them is used.
func (e *Engine) buildAll(ctx context.Context, items []*item, img []byte) ([]string, []music.File, error) {
	staged, facts, errs := make([]string, len(items)), make([]music.File, len(items)), make([]error, len(items))
	slots, wg := make(chan struct{}, max(1, e.cfg.Workers)), sync.WaitGroup{}
	for i, it := range items {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if staged[i], errs[i] = e.build(ctx, it, img); errs[i] == nil {
				facts[i], errs[i] = e.facts(it, staged[i])
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		for _, p := range staged {
			if p != "" {
				_ = os.Remove(p) // only a copy, the original is untouched
			}
		}
		return nil, nil, err
	}
	return staged, facts, nil
}

func (e *Engine) occupied(ctx context.Context, rel string) bool {
	t, err := e.DB.Track(ctx, rel)
	return err != nil || t != nil || exists(e.LibraryPath(rel))
}

// replace swaps a whole album for a better copy.
func (e *Engine) replace(ctx context.Context, d *store.Drop, old []*store.Track, items []*item) error {
	r := items[0].release
	c := &store.Change{Kind: KindReplaced, DropID: d.ID, Evidence: append(slices.Clone(items[0].evidence), "Better than the copy you had: "+quality(items[0].file)+" instead of "+quality(&old[0].File))}
	for _, t := range old {
		e.toAttic(c, e.LibraryPath(t.Path), t.Path, "replaced", t.Tags.Artist+" - "+t.Tags.Title, t.File.Size)
		c.Removed = append(c.Removed, *t)
	}
	label := labelOf(old[0], r)
	for _, it := range items {
		it.set = e.spell(ctx, library.AlbumTags(r, it.fit, label))
	}
	pairs, _, _ := compareAlbum(items, old)
	for _, p := range pairs {
		p.it.set.Keep(p.old.Tags.Identity())
	}
	return e.shelve(ctx, c, items, old)
}

// labelOf keeps the edition label that an album already has.
func labelOf(t *store.Track, r *musicbrainz.Release) string {
	rest, ok := strings.CutPrefix(t.Tags.Album, library.Text(r.Title)+" [")
	if !ok {
		return ""
	}
	return strings.TrimSuffix(rest, "]")
}

func quality(f *music.File) string {
	if f.Lossless() {
		return fmt.Sprintf("%s %d bit, %g kHz", strings.ToUpper(f.Codec), max(16, f.Bits), float64(f.Rate)/1000)
	}
	return fmt.Sprintf("%s %d kbit/s", strings.ToUpper(f.Codec), f.Bitrate)
}

// fill adds songs that an album was missing, and puts away the rest.
func (e *Engine) fill(ctx context.Context, d *store.Drop, dir string, old []*store.Track, gaps []*item, pairs []pair) error {
	aside := &store.Change{Kind: KindAside, DropID: d.ID, Dir: dir, Title: old[0].Tags.AlbumArtist + " - " + old[0].Tags.Album, Evidence: []string{"The library already has this in the same or better quality"}}
	for _, p := range pairs {
		e.aside(aside, p.it.row, p.it.file, p.old)
	}
	if len(aside.Settled) > 0 {
		if err := e.apply(ctx, aside); err != nil {
			return err
		}
	}
	if len(gaps) == 0 {
		return nil
	}
	for _, it := range gaps {
		e.asPressing(ctx, it, old[0].Tags.Release)
	}
	label := labelOf(old[0], gaps[0].release)
	for _, it := range gaps {
		it.set = e.spell(ctx, library.AlbumTags(it.release, it.fit, label))
	}
	return e.shelve(ctx, &store.Change{Kind: KindFilled, DropID: d.ID, Evidence: gaps[0].evidence}, gaps, old)
}

// asPressing files a song under the pressing that the library has, if that
// one has the same recording.
func (e *Engine) asPressing(ctx context.Context, it *item, release string) {
	if release == "" || release == it.release.ID {
		return
	}
	r, err := e.MB.Release(ctx, release)
	if err != nil {
		return
	}
	for i := range r.Media {
		for k := range r.Media[i].Tracks {
			t := &r.Media[i].Tracks[k]
			if t.Recording.ID == it.fit.Track.Recording.ID {
				fit := *it.fit
				fit.Track, fit.Medium = t, r.Media[i].Position
				it.release, it.fit = r, &fit
				return
			}
		}
	}
}

// aside puts a dropped file away because the library has a copy that's as
// good. If the audio is the same to the last sample, there's nothing to keep.
func (e *Engine) aside(c *store.Change, row *store.File, f *music.File, old *store.Track) {
	if f.SampleMD5 == old.File.SampleMD5 {
		c.Spent = append(c.Spent, f.Disk)
		c.Settled = append(c.Settled, store.Settled{ID: row.ID, State: store.FileKnown, Note: "same", Result: old.Path})
	} else {
		rel := e.toAttic(c, f.Disk, row.Path, "worse", nameOf(f), f.Size)
		c.Settled = append(c.Settled, store.Settled{ID: row.ID, State: store.FileAttic, Note: "worse", Result: rel, Twin: old.Path})
	}
	row.State = c.Settled[len(c.Settled)-1].State
}

func nameOf(f *music.File) string {
	if f.Tags.Title != "" && f.Tags.Artist != "" {
		return f.Tags.Artist + " - " + f.Tags.Title
	}
	return strings.TrimSuffix(path.Base(f.Path), path.Ext(f.Path))
}

// copies puts second copies from the same drop into the attic.
func (e *Engine) copies(ctx context.Context, d *store.Drop, ds []*match.Decision, row map[*music.File]*store.File) error {
	if len(ds) == 0 {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	c := &store.Change{Kind: KindAside, DropID: d.ID, Title: d.Name, Evidence: []string{"Second copies inside the same drop"}}
	for _, x := range ds {
		r := row[x.File]
		rel := e.toAttic(c, x.File.Disk, r.Path, "duplicate", nameOf(x.File), x.File.Size)
		c.Settled = append(c.Settled, store.Settled{ID: r.ID, State: store.FileAttic, Note: "duplicate", Result: rel})
		r.State = store.FileAttic
	}
	return e.apply(ctx, c)
}

// junkGenre are words that say nothing.
var junkGenre = regexp.MustCompile(`(?i)^(other|unknown|misc.*|default|none|genre|\W*|\d+|\(\d+\))$`)

// hyphenGenre is how some rippers write two words, as in Alternative-Rock.
var hyphenGenre = regexp.MustCompile(`(?i)^(\w{4,})-(rock|metal|punk|pop)$`)

func commonGenre(files []*music.File) string {
	count := map[string]int{}
	for _, f := range files {
		if g := strings.TrimSpace(f.Tags.Genre); !junkGenre.MatchString(g) {
			count[library.Text(hyphenGenre.ReplaceAllString(g, "$1 $2"))]++
		}
	}
	best := ""
	for g, n := range count {
		if n > count[best] || n == count[best] && (best == "" || g < best) {
			best = g
		}
	}
	return best
}
