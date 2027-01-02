package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/store"
)

// lookAgain is how often sleeve compares its list with the files.
const lookAgain = 5 * time.Minute

var errSilent = errors.New("there's no sound in it")

// sighting is a file that the library doesn't know.
type sighting struct {
	changed time.Time
	size    int64
	bad     bool // it can't be read, and somebody has been told
}

// WatchFiles follows songs that somebody moves, adds or deletes by hand.
func (e *Engine) WatchFiles(ctx context.Context) error {
	for {
		if err := e.follow(ctx); err != nil && ctx.Err() == nil {
			e.Log.WarnContext(ctx, "can't compare the library with its files", slog.Any("error", err))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(lookAgain):
		}
	}
}

// follow forgets songs whose files are gone, and takes in files that it
// doesn't know. Somebody may have moved them by hand, and a new copy must not
// be thrown out because of a song that's no longer there.
func (e *Engine) follow(ctx context.Context) error {
	e.following.Lock()
	defer e.following.Unlock()
	gone, strange, err := e.differences(ctx)
	if err != nil {
		return err
	}
	if err := e.remember(ctx, gone); err != nil {
		return err
	}
	// Reading takes time, and sleeve has other things to do meanwhile.
	var found []store.Track
	seen := map[string]sighting{}
	for _, p := range strange {
		t, now, err := e.takeIn(ctx, p)
		if err != nil {
			return err
		}
		if t != nil {
			found = append(found, *t)
		} else {
			seen[p] = now
		}
	}
	e.seen = seen
	if len(gone)+len(found) == 0 {
		return nil
	}
	return e.keepUp(ctx, gone, found)
}

// remember keeps what sleeve knows about the sound of these songs. Wherever
// they turn up again, they're recognized at once.
func (e *Engine) remember(ctx context.Context, songs []string) error {
	if len(songs) == 0 {
		return nil
	}
	all, err := e.DB.Library(ctx)
	if err != nil {
		return err
	}
	for _, t := range all {
		if f := t.File; slices.Contains(songs, t.Path) {
			if err := e.DB.SaveChecked(ctx, &f); err != nil {
				return err
			}
		}
	}
	return nil
}

// differences returns the songs without a file, and the files without a song.
func (e *Engine) differences(ctx context.Context) (gone, strange []string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	files, err := e.files(ctx)
	if err != nil {
		return nil, nil, err // not mounted, so nothing is known to be gone
	}
	paths, err := e.DB.TrackPaths(ctx)
	if err != nil {
		return nil, nil, err
	}
	known := make(map[string]bool, len(paths))
	for _, p := range paths {
		if _, err := os.Lstat(e.LibraryPath(p)); errors.Is(err, fs.ErrNotExist) {
			gone = append(gone, p)
			continue
		} else if err != nil {
			return nil, nil, fmt.Errorf("read the library: %w", err)
		}
		known[spelling(p)] = true
	}
	for _, f := range files {
		rel, err := filepath.Rel(e.cfg.Library, f)
		if err != nil {
			return nil, nil, fmt.Errorf("read the library: %w", err)
		}
		if !known[spelling(filepath.ToSlash(rel))] {
			strange = append(strange, f)
		}
	}
	return gone, strange, nil
}

// spelling is the same for two paths that some disks can't tell apart.
func spelling(p string) string { return norm.NFC.String(strings.ToLower(p)) }

// takeIn reads a file that the library doesn't know. A file that's new to
// sleeve may still be on its way, so it has to look the same twice.
func (e *Engine) takeIn(ctx context.Context, p string) (*store.Track, sighting, error) {
	before := e.seen[p]
	info, err := os.Stat(p)
	if err != nil {
		return nil, sighting{}, nil //nolint:nilerr // it's gone again
	}
	now := sighting{changed: info.ModTime(), size: info.Size()}
	same := before.size == now.size && before.changed.Equal(now.changed)
	if same && before.bad {
		return nil, before, nil
	}
	if !same {
		sum, err := audio.Hash(p)
		if err != nil {
			return nil, now, nil //nolint:nilerr // the next look says why
		}
		if f, err := e.DB.Checked(ctx, sum); err != nil || f == nil {
			return nil, now, err
		}
	}
	t, err := e.scanOne(ctx, p)
	if ctx.Err() != nil {
		return nil, now, ctx.Err()
	}
	if err == nil && t.File.Duration == 0 {
		err = errSilent
	}
	if err != nil {
		now.bad = true
		e.Log.WarnContext(ctx, "can't read a file that somebody put into the library", slog.String("path", p), slog.Any("error", err))
		return nil, now, nil
	}
	return &t, now, nil
}

// keepUp writes down where the songs are now.
func (e *Engine) keepUp(ctx context.Context, gone []string, found []store.Track) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	there := found[:0]
	for i := range found {
		if info, err := os.Stat(e.LibraryPath(found[i].Path)); err == nil && info.Size() == found[i].File.Size {
			there = append(there, found[i])
		}
	}
	if err := e.DB.FollowTracks(ctx, gone, there); err != nil {
		return err
	}
	e.Log.InfoContext(ctx, "somebody changed the library by hand", slog.Int("gone", len(gone)), slog.Int("found", len(there)))
	e.Events.Send(Event{Kind: eventLibrary})
	return nil
}
