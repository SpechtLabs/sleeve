package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/store"
)

// Announced is a file that a browser is about to send.
type Announced struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

const partial = ".sleeve-part"

// Announce prepares an upload. If the same thing was sent before and broke
// off, the old drop continues, and have lists the files that already arrived.
func (e *Engine) Announce(ctx context.Context, name string, files []Announced) (d *store.Drop, have []string, err error) {
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("%w: there are no files in it", ErrAnswer)
	}
	if name = library.Text(name); name == "" {
		name = path.Base(files[0].Path)
	}
	have = []string{}
	open, err := e.DB.DropsIn(ctx, store.DropReceiving)
	if err != nil {
		return nil, nil, err
	}
	for _, o := range open {
		if o.Name != name || o.Origin != "browser" {
			continue
		}
		for _, f := range files {
			to, err := e.target(o.ID, f.Path)
			if err != nil {
				return nil, nil, err
			}
			if st, err := os.Stat(to); err == nil && st.Size() == f.Size {
				have = append(have, f.Path)
			}
		}
		return o, have, nil
	}
	d = &store.Drop{Name: name, Origin: "browser", State: store.DropReceiving}
	if err := e.DB.AddDrop(ctx, d); err != nil {
		return nil, nil, err
	}
	return d, have, e.setDrop(ctx, d)
}

// target turns the path that a browser sent into one inside the drop.
func (e *Engine) target(drop int64, rel string) (string, error) {
	rel = strings.TrimPrefix(strings.ReplaceAll(rel, "\\", "/"), "/")
	local := filepath.FromSlash(rel)
	if rel == "" || !filepath.IsLocal(local) || strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("%w: %q isn't a file name", ErrAnswer, rel)
	}
	return filepath.Join(e.DropDir(drop), local), nil
}

// Receive writes one file of an upload. It counts only once it's complete.
func (e *Engine) Receive(ctx context.Context, drop int64, rel string, size int64, body io.Reader) error {
	d, err := e.DB.Drop(ctx, drop)
	if err != nil {
		return err
	}
	if d == nil || d.State != store.DropReceiving {
		return fmt.Errorf("%w: this drop doesn't take files anymore", ErrAnswer)
	}
	to, err := e.target(drop, rel)
	if err != nil {
		return err
	}
	if err := makeDir(filepath.Dir(to)); err != nil {
		return err
	}
	out, err := os.Create(to + partial)
	if err != nil {
		return fmt.Errorf("receive file: %w", err)
	}
	n, err := io.Copy(out, body)
	if err = errors.Join(err, out.Close()); err == nil && size >= 0 && n != size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return errors.Join(fmt.Errorf("receive %s: %w", path.Base(rel), err), os.Remove(to+partial))
	}
	return os.Rename(to+partial, to)
}

// Complete ends an upload and queues the drop.
func (e *Engine) Complete(ctx context.Context, drop int64) error {
	d, err := e.DB.Drop(ctx, drop)
	if err != nil {
		return err
	}
	if d == nil || d.State != store.DropReceiving {
		return fmt.Errorf("%w: this drop isn't being uploaded", ErrAnswer)
	}
	d.State = store.DropWaiting
	if err := e.setDrop(ctx, d); err != nil {
		return err
	}
	e.Wake()
	return nil
}

// Abandon moves everything of a failed drop or a broken upload to the attic.
func (e *Engine) Abandon(ctx context.Context, drop int64) error {
	d, err := e.DB.Drop(ctx, drop)
	if err != nil {
		return err
	}
	if d == nil || d.State != store.DropReceiving && d.State != store.DropFailed {
		return fmt.Errorf("%w: only a stopped drop can go to the attic", ErrAnswer)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	rows, err := e.DB.FilesOf(ctx, drop)
	if err != nil {
		return err
	}
	c := &store.Change{Kind: KindAside, DropID: drop, Title: d.Name, Evidence: []string{"You put the whole drop aside"}}
	for _, r := range rows {
		if r.State != store.FileNew || !exists(r.Disk) {
			continue
		}
		size := int64(0)
		if st, err := os.Stat(r.Disk); err == nil {
			size = st.Size()
		}
		rel := e.toAttic(c, r.Disk, r.Path, whyDiscarded, strings.TrimSuffix(path.Base(r.Path), path.Ext(r.Path)), size)
		c.Settled = append(c.Settled, store.Settled{ID: r.ID, State: store.FileAttic, Note: whyDiscarded, Result: rel})
	}
	if len(c.Moves) > 0 {
		if err := e.apply(ctx, c); err != nil {
			return err
		}
	}
	if err := e.leftovers(ctx, d); err != nil {
		return err
	}
	d.State, d.Message, d.Finished = store.DropCanceled, "", time.Now().Unix()
	return e.setDrop(ctx, d)
}

// WatchedDir is the folder for rip software and other programs.
func (e *Engine) WatchedDir() string { return filepath.Join(e.cfg.Work, watchedDir) }

const (
	watchedDir = "drop"
	watchEvery = 15 * time.Second
	watchStill = time.Minute
)

// Watch turns every folder or file in the watched folder into a drop, once
// nothing in it has changed for a minute.
func (e *Engine) Watch(ctx context.Context) error {
	type seen struct {
		shape string
		since time.Time
	}
	still := map[string]seen{}
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	for {
		es, err := os.ReadDir(e.WatchedDir())
		if err != nil {
			e.Log.WarnContext(ctx, "can't read the watched folder", slog.Any("error", err))
		}
		now := map[string]seen{}
		for _, x := range es {
			if ignored(x.Name()) {
				continue
			}
			shape, n := shapeOf(filepath.Join(e.WatchedDir(), x.Name()))
			s := seen{shape, time.Now()}
			if old, ok := still[x.Name()]; ok && old.shape == shape {
				s = old
			}
			if n > 0 && time.Since(s.since) >= watchStill {
				if err := e.takeWatched(ctx, x.Name()); err != nil {
					e.Log.ErrorContext(ctx, "can't take from the watched folder", slog.Any("error", err))
				}
				continue
			}
			now[x.Name()] = s
		}
		still = now
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// shapeOf sums up names, sizes and times, so a file that still grows shows.
func shapeOf(root string) (shape string, files int) {
	var size, newest int64
	_ = filepath.WalkDir(root, func(_ string, de fs.DirEntry, err error) error {
		if err != nil || !de.Type().IsRegular() || ignored(de.Name()) {
			return nil //nolint:nilerr // a file that vanishes changes the shape, and that's the point
		}
		if st, err := de.Info(); err == nil {
			files++
			size += st.Size()
			newest = max(newest, st.ModTime().UnixNano())
		}
		return nil
	})
	return fmt.Sprint(files, size, newest), files
}

func (e *Engine) takeWatched(ctx context.Context, name string) error {
	d := &store.Drop{Name: name, Origin: "watched folder", State: store.DropReceiving}
	if err := e.DB.AddDrop(ctx, d); err != nil {
		return err
	}
	if err := makeDir(e.DropDir(d.ID)); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(e.WatchedDir(), name), filepath.Join(e.DropDir(d.ID), name)); err != nil {
		return fmt.Errorf("take %s: %w", name, err)
	}
	d.State = store.DropWaiting
	if err := e.setDrop(ctx, d); err != nil {
		return err
	}
	e.Wake()
	return nil
}
