package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

var audioFile = map[string]bool{".flac": true, ".mp3": true, ".opus": true, ".ogg": true, ".m4a": true, ".wma": true}

// Scan reads the library as it is on disk. The files are the truth, so this
// is all it takes to rebuild a lost database, apart from the history.
func (e *Engine) Scan(ctx context.Context, progress func(done, total int)) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var paths []string
	err := filepath.WalkDir(e.cfg.Library, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(de.Name(), ".") || strings.HasPrefix(de.Name(), "@") || strings.HasPrefix(de.Name(), "#") {
			if de.IsDir() && p != e.cfg.Library {
				return fs.SkipDir
			}
			return nil
		}
		if de.Type().IsRegular() && audioFile[strings.ToLower(filepath.Ext(p))] {
			paths = append(paths, p)
		}
		return ctx.Err()
	})
	if err != nil {
		return 0, fmt.Errorf("read the library: %w", err)
	}
	out, errs := make([]store.Track, len(paths)), make([]error, len(paths))
	slots, wg := make(chan struct{}, max(1, e.cfg.Workers)), sync.WaitGroup{}
	var done atomic.Int64
	for i, p := range paths {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if ctx.Err() == nil {
				out[i], errs[i] = e.scanOne(ctx, p)
			}
			progress(int(done.Add(1)), len(paths))
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	good := out[:0]
	for i := range out {
		if errs[i] != nil {
			e.Log.WarnContext(ctx, "skipped a file of the library", slog.String("path", paths[i]), slog.Any("error", errs[i]))
			continue
		}
		good = append(good, out[i])
	}
	if len(good) == 0 && len(paths) > 0 {
		return 0, fmt.Errorf("no file of the library is readable: %w", errors.Join(errs[:1]...))
	}
	return len(good), e.DB.ReplaceTracks(ctx, good)
}

// FirstScan reads the library if the database is empty, which happens on the
// first start and after the database was lost.
func (e *Engine) FirstScan(ctx context.Context, progress func(done, total int)) error {
	n, err := e.DB.Songs(ctx)
	if err != nil || n > 0 {
		return err
	}
	n, err = e.Scan(ctx, progress)
	if n > 0 {
		e.Log.InfoContext(ctx, "read the library", slog.Int("songs", n))
	}
	return err
}

// forgetMissing drops songs from the database whose files are gone. Somebody
// may have moved them away by hand, and a new copy must not be thrown out
// because of a song that's no longer there.
func (e *Engine) forgetMissing(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, err := os.ReadDir(e.cfg.Library); err != nil {
		return fmt.Errorf("read the library: %w", err) // not mounted, so nothing is known to be gone
	}
	paths, err := e.DB.TrackPaths(ctx)
	if err != nil {
		return err
	}
	var gone []string
	for _, p := range paths {
		if _, err := os.Lstat(e.LibraryPath(p)); errors.Is(err, fs.ErrNotExist) {
			gone = append(gone, p)
		} else if err != nil {
			return fmt.Errorf("read the library: %w", err)
		}
	}
	if len(gone) == 0 {
		return nil
	}
	e.Log.InfoContext(ctx, "forgot songs that are no longer in the library", slog.Int("songs", len(gone)))
	return e.DB.ForgetTracks(ctx, gone)
}

func (e *Engine) scanOne(ctx context.Context, p string) (store.Track, error) {
	rel, err := filepath.Rel(e.cfg.Library, p)
	if err != nil {
		return store.Track{}, fmt.Errorf("read the library: %w", err)
	}
	rel = filepath.ToSlash(rel)
	sum, err := audio.Hash(p)
	if err != nil {
		return store.Track{}, err
	}
	f, err := e.DB.Checked(ctx, sum)
	if err != nil {
		return store.Track{}, err
	}
	if f == nil {
		if f, err = audio.Check(ctx, p); err != nil {
			return store.Track{}, err
		}
		if err := audio.Fingerprint(ctx, f); err != nil && f.Error == "" {
			f.Error = err.Error()
		}
		if err := e.DB.SaveChecked(ctx, f); err != nil {
			return store.Track{}, err
		}
	}
	set, err := tags.ReadSet(p)
	if err != nil {
		return store.Track{}, err
	}
	f.Path, f.Disk, f.Tags = "", "", music.Tags{}
	dir := path.Dir(rel)
	return store.Track{Path: rel, Dir: dir, Tags: *set, File: *f, Album: path.Base(dir) != "Singles"}, nil
}

// Import copies a folder or a file into a new drop. The source is only read.
func (e *Engine) Import(ctx context.Context, src string) (*store.Drop, error) {
	d := &store.Drop{Name: filepath.Base(src), Origin: "command line", State: store.DropReceiving}
	if err := e.DB.AddDrop(ctx, d); err != nil {
		return nil, err
	}
	root := e.DropDir(d.ID)
	type job struct{ from, to string }
	var jobs []job
	err := filepath.WalkDir(src, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !de.Type().IsRegular() || strings.HasPrefix(de.Name(), ".") {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			rel = filepath.Base(p)
		}
		jobs = append(jobs, job{p, filepath.Join(root, rel)})
		return ctx.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", src, err)
	}
	for _, j := range jobs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err := makeDir(filepath.Dir(j.to)); err != nil {
			return nil, err
		}
		if err := copyFile(j.from, j.to); err != nil {
			return nil, err
		}
	}
	d.State = store.DropWaiting
	return d, e.setDrop(ctx, d)
}
