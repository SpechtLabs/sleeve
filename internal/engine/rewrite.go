package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/cover"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

const (
	whyCover  = "cover" // an old cover, in the attic
	coverFile = "cover.jpg"

	// eventEdit counts the songs of a running edit.
	eventEdit = "edit"
)

var (
	errNoCover = errors.New("the old cover isn't in the attic any more")
	errTags    = errors.New("the new tags didn't stick")
	errOutside = errors.New("another program changed this file; let sleeve read the library again with “sleeve scan”")
)

// rewrite makes new files next to the library, proves that their audio is the
// same, and swaps all of them in as one change. The caller holds the lock.
func (e *Engine) rewrite(ctx context.Context, c *store.Change, rs []*rewrite) error {
	staged, edits := make([]string, len(rs)), make([]store.Edit, len(rs))
	drop := func() {
		for _, p := range staged {
			if p != "" {
				_ = os.Remove(p) // only a copy, the song itself is untouched
			}
		}
	}
	errs := make([]error, len(rs), len(rs)+1)
	slots, wg := make(chan struct{}, max(1, e.cfg.Workers)), sync.WaitGroup{}
	var done atomic.Int64
	for i, r := range rs {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if ctx.Err() == nil {
				staged[i], edits[i], errs[i] = e.retagged(ctx, r)
			}
			e.Events.Send(Event{Kind: eventEdit, Done: int(done.Add(1)), Total: len(rs)})
		})
	}
	wg.Wait()
	if err := errors.Join(append(errs, ctx.Err())...); err != nil {
		drop()
		return err
	}
	for i, r := range rs {
		old := staged[i] + ".old"
		c.Moves = append(c.Moves, store.Move{From: e.LibraryPath(r.track.Path), To: old, Size: r.track.File.Size})
		c.Spent = append(c.Spent, old) // the same audio is in the new file, and the old tags are in the change
	}
	for i, r := range rs {
		c.Moves = append(c.Moves, store.Move{From: staged[i], To: e.LibraryPath(r.to), Size: edits[i].Size})
	}
	c.Edits = edits
	if err := e.moveRest(ctx, c, rs); err != nil {
		drop()
		return err
	}
	if err := e.apply(ctx, c); err != nil {
		if c.ID == 0 { // nothing has moved yet
			drop()
		}
		return err
	}
	return nil
}

// retagged makes the new file of one song in the work folder.
func (e *Engine) retagged(ctx context.Context, r *rewrite) (string, store.Edit, error) {
	t, from := r.track, e.LibraryPath(r.track.Path)
	x := store.Edit{From: t.Path, To: r.to, Old: t.Tags, New: *r.set, Kept: r.kept, Picture: r.pic.Change, Cover: sumOf(r.pic.Cover)}
	tmp, err := os.CreateTemp(e.work(), "*"+path.Ext(t.Path))
	if err != nil {
		return "", x, fmt.Errorf("create a working copy: %w", err)
	}
	out := tmp.Name()
	if err := tmp.Close(); err != nil {
		return "", x, fmt.Errorf("create a working copy: %w", err)
	}
	fail := func(err error) (string, store.Edit, error) {
		_ = os.Remove(out) // the next start clears the folder anyway
		return "", x, fmt.Errorf("%s: %w", path.Base(t.Path), err)
	}
	if err := copyFile(from, out); err != nil {
		return fail(err)
	}
	if sum, err := audio.Hash(out); err != nil {
		return fail(err)
	} else if sum != t.File.SHA256 {
		if now, err := tags.ReadSet(out); err != nil || !sameWords(now, &t.Tags) {
			return fail(errOutside)
		}
	}
	set, err := adopt(out, &x)
	if err != nil {
		return fail(err)
	}
	if err := tags.Edit(out, t.File.Codec, set, r.pic); err != nil {
		return fail(err)
	}
	if now, err := tags.ReadSet(out); err != nil {
		return fail(err)
	} else if !sameWords(now, set) {
		return fail(errTags)
	}
	if sum, _, err := audio.SampleMD5(ctx, out, t.File.Channels); err != nil {
		return fail(fmt.Errorf("verify: %w", err))
	} else if sum != t.File.SampleMD5 && !untouched(t.File.Codec, from, out) {
		return fail(errChanged)
	}
	if err := os.Chmod(out, 0o644); err != nil { //nolint:gosec // the media server runs as another user
		return fail(fmt.Errorf("set permissions: %w", err))
	}
	if x.SHA256, err = audio.Hash(out); err != nil {
		return fail(err)
	}
	st, err := os.Stat(out)
	if err != nil {
		return fail(err)
	}
	x.Size = st.Size()
	return out, x, syncFile(out)
}

// adopt keeps the tempo, the moods and the names that a file brought along
// before sleeve knew these tags. The database learns them from the edit.
func adopt(file string, x *store.Edit) (*tags.Set, error) {
	now, err := tags.ReadSet(file)
	if err != nil {
		return nil, err
	}
	if x.Old.BPM == 0 && now.BPM != 0 {
		x.Old.BPM = now.BPM
		x.New.BPM = cmp.Or(x.New.BPM, now.BPM)
	}
	take := func(file []string, old, next *[]string, still bool) {
		if len(*old) > 0 || len(file) == 0 {
			return
		}
		if *old = file; len(*next) == 0 && still {
			*next = file
		}
	}
	take(now.Moods, &x.Old.Moods, &x.New.Moods, true)
	take(now.Producers, &x.Old.Producers, &x.New.Producers, true)
	take(now.Artists, &x.Old.Artists, &x.New.Artists, x.Old.Artist == x.New.Artist)
	take(now.AlbumArtists, &x.Old.AlbumArtists, &x.New.AlbumArtists, x.Old.AlbumArtist == x.New.AlbumArtist)
	return &x.New, nil
}

// sameWords compares the tags that a person sees, and the ID.
func sameWords(a, b *tags.Set) bool {
	return a.Title == b.Title && a.Artist == b.Artist && a.AlbumArtist == b.AlbumArtist && a.Album == b.Album &&
		a.Genre == b.Genre && a.Year == b.Year && a.Track == b.Track && a.Disc == b.Disc && a.ID == b.ID &&
		a.BPM == b.BPM && sameList(a.Moods, b.Moods) && sameList(a.Artists, b.Artists) && sameList(a.AlbumArtists, b.AlbumArtists) && sameList(a.Producers, b.Producers)
}

// sameList ignores the order, because WMA turns it around.
func sameList(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// moveRest takes care of what isn't music: an album that moves takes its cover
// along, and a new album gets one.
func (e *Engine) moveRest(ctx context.Context, c *store.Change, rs []*rewrite) error {
	all, err := e.DB.Library(ctx)
	if err != nil {
		return err
	}
	moved := map[string]string{} // old path to new one
	for _, r := range rs {
		moved[r.track.Path] = r.to
	}
	stay, goes := map[string]bool{}, map[string][]string{} // folders that keep a song, and where the others go
	for _, t := range all {
		to, ok := moved[t.Path]
		if !ok {
			to = t.Path
		}
		stay[path.Dir(to)] = true
		if d := path.Dir(to); d != t.Dir && !slices.Contains(goes[t.Dir], d) {
			goes[t.Dir] = append(goes[t.Dir], d)
		}
	}
	filled := func(rel string) bool {
		full := e.LibraryPath(rel)
		return slices.ContainsFunc(c.Moves, func(m store.Move) bool { return strings.EqualFold(m.To, full) }) ||
			exists(full) && !slices.ContainsFunc(c.Moves, func(m store.Move) bool { return m.From == full })
	}
	type way struct{ from, to string }
	seen := map[way]bool{}
	for _, r := range rs {
		from, to := r.track.Dir, path.Dir(r.to)
		if from == to || seen[way{from, to}] {
			continue
		}
		seen[way{from, to}] = true
		if len(goes[from]) == 1 && !stay[from] && !r.track.Tags.Single() {
			if err := e.moveFiles(c, from, to, filled); err != nil {
				return err
			}
		}
		beside := path.Join(to, coverFile)
		if !r.set.Single() && !filled(beside) {
			if err := e.coverFor(c, r, beside); err != nil {
				return err
			}
		}
		if was := path.Join(from, coverFile); !stay[from] && filled(was) && !e.sameFile(was, beside) {
			e.toAttic(c, e.LibraryPath(was), was, whyCover, r.track.Tags.AlbumArtist+" - "+r.track.Tags.Album, 0)
		}
	}
	return nil
}

// moveFiles moves what lies next to the songs, such as a cover or lyrics.
func (e *Engine) moveFiles(c *store.Change, from, to string, filled func(string) bool) error {
	es, err := os.ReadDir(e.LibraryPath(from))
	if err != nil {
		return fmt.Errorf("read the album: %w", err)
	}
	for _, x := range es {
		name := x.Name()
		if !x.Type().IsRegular() || strings.HasPrefix(name, ".") || audioFile[strings.ToLower(path.Ext(name))] {
			continue
		}
		a, b := path.Join(from, name), path.Join(to, name)
		if filled(a) && !filled(b) {
			c.Moves = append(c.Moves, store.Move{From: e.LibraryPath(a), To: e.LibraryPath(b)})
		}
	}
	return nil
}

// coverFor gives an album without a cover the one that a song brings along.
func (e *Engine) coverFor(c *store.Change, r *rewrite, rel string) error {
	img, err := os.ReadFile(e.LibraryPath(path.Join(r.track.Dir, coverFile)))
	if err != nil || r.track.Tags.Single() {
		img = cover.JPEG(tags.Cover(e.LibraryPath(r.track.Path)))
	}
	if img == nil {
		return nil
	}
	p, err := e.stage(img)
	if err != nil {
		return err
	}
	c.Moves = append(c.Moves, store.Move{From: p, To: e.LibraryPath(rel), Size: int64(len(img))})
	return nil
}

// stage writes a picture into the work folder under a name of its own.
func (e *Engine) stage(img []byte) (string, error) {
	f, err := os.CreateTemp(e.work(), "cover-*.jpg")
	if err != nil {
		return "", fmt.Errorf("write cover: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("write cover: %w", err)
	}
	if err := writeCover(f.Name(), img); err != nil {
		return "", err
	}
	if err := os.Chmod(f.Name(), 0o644); err != nil { //nolint:gosec // the media server reads it as another user
		return "", fmt.Errorf("write cover: %w", err)
	}
	return f.Name(), nil
}

func (e *Engine) sameFile(a, b string) bool {
	x, errX := os.ReadFile(e.LibraryPath(a))
	y, errY := os.ReadFile(e.LibraryPath(b))
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

func sumOf(img []byte) string {
	if len(img) == 0 {
		return ""
	}
	sum := sha256.Sum256(img)
	return hex.EncodeToString(sum[:])
}

// keptPicture returns an old cover from the attic. No path means that there
// was none.
func (e *Engine) keptPicture(rel string) (tags.Picture, error) {
	if rel == "" {
		return tags.Picture{Change: true}, nil
	}
	img, err := os.ReadFile(e.AtticPath(rel))
	if err != nil {
		return tags.Picture{}, errNoCover
	}
	return tags.Picture{Change: true, Cover: img}, nil
}

// SetCover gives songs another cover, together with the rest of their albums.
// Without a picture it asks the Cover Art Archive. The old covers go to the
// attic.
func (e *Engine) SetCover(ctx context.Context, songs []string, img []byte) (*Effect, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	all, err := e.DB.Library(ctx)
	if err != nil {
		return nil, err
	}
	var ts []*store.Track
	dirs := map[string]bool{}
	for _, t := range all {
		if slices.Contains(songs, t.Path) && !t.Tags.Single() {
			dirs[t.Dir] = true
		}
	}
	for _, t := range all {
		if dirs[t.Dir] && !t.Tags.Single() || slices.Contains(songs, t.Path) {
			ts = append(ts, t)
		}
	}
	if len(ts) == 0 {
		return nil, answer("These songs aren't in the library any more. Reload the page.")
	}
	if img == nil {
		if len(dirs) > 1 || ts[0].Tags.Release == "" {
			return nil, answer("The Cover Art Archive needs one album that MusicBrainz knows.")
		}
		if img, err = e.Covers.Release(ctx, ts[0].Tags.Release, ts[0].Tags.ReleaseGroup); err != nil {
			return nil, err
		}
		if img == nil {
			return nil, answer("The Cover Art Archive has no cover for this album.")
		}
	}
	if img = cover.JPEG(img); img == nil {
		return nil, answer("sleeve can't read this picture. Use a JPEG or a PNG.")
	}
	c := &store.Change{Kind: KindEdited}
	rs, err := e.newCovers(c, ts, img)
	if err != nil {
		return nil, err
	}
	for dir := range dirs {
		p, err := e.stage(img)
		if err != nil {
			return nil, err
		}
		c.Moves = append(c.Moves, store.Move{From: p, To: e.LibraryPath(path.Join(dir, coverFile)), Size: int64(len(img))})
	}
	c.Title, c.Dir, c.Evidence = titleOf(rs), path.Dir(rs[0].to), describe(rs)
	if err := e.rewrite(ctx, c, rs); err != nil {
		return nil, err
	}
	out := effect(rs, nil)
	out.Change = c.ID
	return out, nil
}

// newCovers plans a new cover for songs and puts every old one into the attic,
// each only once.
func (e *Engine) newCovers(c *store.Change, ts []*store.Track, img []byte) ([]*rewrite, error) {
	kept := map[string]string{} // by checksum
	seen := map[string]bool{}
	rs := make([]*rewrite, 0, len(ts))
	for _, t := range ts {
		title := t.Tags.Artist + " - " + t.Tags.Title
		if !t.Tags.Single() {
			title = t.Tags.AlbumArtist + " - " + t.Tags.Album
		}
		if was := path.Join(t.Dir, coverFile); !t.Tags.Single() && !seen[was] {
			seen[was] = true
			if old, err := os.ReadFile(e.LibraryPath(was)); err == nil {
				kept[sumOf(old)] = e.toAttic(c, e.LibraryPath(was), was, whyCover, title, int64(len(old)))
			}
		}
		r := &rewrite{track: t, set: &t.Tags, to: t.Path, pic: tags.Picture{Change: true, Cover: img}}
		if old := tags.Cover(e.LibraryPath(t.Path)); len(old) > 0 {
			sum := sumOf(old)
			if kept[sum] == "" {
				p, err := e.stage(old)
				if err != nil {
					return nil, err
				}
				extension := ".jpg"
				if http.DetectContentType(old) == "image/png" {
					extension = ".png"
				}
				was := strings.TrimSuffix(t.Path, path.Ext(t.Path)) + extension
				kept[sum] = e.toAttic(c, p, was, whyCover, title, int64(len(old)))
			}
			r.kept = kept[sum]
		}
		rs = append(rs, r)
	}
	return rs, nil
}

// Song is a song of the library as the page shows it.
type Song struct {
	Found *Details `json:"found,omitempty"` // what the file lacks and sleeve knows
	Home  *Home    `json:"home,omitempty"`  // the album of a single
	Cover *bool    `json:"cover,omitempty"` // missing if sleeve hasn't looked yet
	*store.Track
}

// Songs returns the whole library.
func (e *Engine) Songs(ctx context.Context) ([]Song, error) {
	all, err := e.DB.Library(ctx)
	if err != nil {
		return nil, err
	}
	has, err := e.DB.Pictures(ctx)
	if err != nil {
		return nil, err
	}
	found, err := e.details(ctx, all)
	if err != nil {
		return nil, err
	}
	homes, err := e.homes(ctx, all)
	if err != nil {
		return nil, err
	}
	covers := map[string]bool{} // by folder
	out := make([]Song, 0, len(all))
	for _, t := range all {
		s := Song{Track: t, Found: found[t.Path], Home: homes[t.Path]}
		if !t.Tags.Single() {
			c, ok := covers[t.Dir]
			if !ok {
				c = exists(e.LibraryPath(path.Join(t.Dir, coverFile)))
				covers[t.Dir] = c
			}
			if c {
				s.Cover = &c
			}
		}
		if inside, ok := has[t.File.SHA256]; s.Cover == nil && ok {
			s.Cover = &inside
		}
		out = append(out, s)
	}
	return out, nil
}

// WatchCovers keeps track of which songs have a cover, so that the page can
// list those that don't.
func (e *Engine) WatchCovers(ctx context.Context) error {
	events, stop := e.Events.Listen()
	defer stop()
	for {
		if err := e.lookForCovers(ctx); err != nil && ctx.Err() == nil {
			e.Log.ErrorContext(ctx, "looking for covers failed", slog.Any("error", err))
		}
		for changed := false; !changed; {
			select {
			case <-ctx.Done():
				return nil
			case x := <-events:
				changed = x.Kind == eventLibrary
			}
		}
	}
}

// lookForCovers looks into every file that sleeve hasn't looked at yet.
func (e *Engine) lookForCovers(ctx context.Context) error {
	all, err := e.Songs(ctx)
	if err != nil {
		return err
	}
	n := 0
	for _, s := range all {
		if s.Cover != nil {
			continue
		}
		if ctx.Err() != nil {
			return nil
		}
		has, err := tags.HasPicture(filepath.Clean(e.LibraryPath(s.Path)))
		if err != nil {
			e.Log.WarnContext(ctx, "can't look for a cover", slog.String("path", s.Path), slog.Any("error", err))
			continue
		}
		if err := e.DB.SavePicture(ctx, s.File.SHA256, has); err != nil {
			return err
		}
		n++
	}
	if n > 0 {
		e.Events.Send(Event{Kind: eventLibrary})
	}
	return nil
}
