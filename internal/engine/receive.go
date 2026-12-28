package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/text/unicode/norm"

	"github.com/spechtlabs/sleeve/internal/acoustid"
	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

// notMusic are files that sleeve never opens. Everything else could be
// audio, even with a wrong extension: recovery tools lose those.
var notMusic = map[string]bool{
	".txt": true, ".nfo": true, ".log": true, ".cue": true, ".m3u": true, ".m3u8": true, ".pls": true, ".sfv": true, ".md5": true, ".accurip": true,
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true, ".rtf": true, ".odt": true, ".pages": true,
	".html": true, ".htm": true, ".url": true, ".xml": true, ".json": true, ".ini": true, ".db": true, ".zip": true, ".rar": true, ".7z": true, ".torrent": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true, ".tif": true, ".tiff": true, ".heic": true, ".psd": true,
	".exe": true, ".dll": true, ".eml": true, ".vcf": true, ".ics": true, ".key": true, ".pem": true, ".kdbx": true,
}

// audioExt is the container for a codec that comes out of a video.
var audioExt = map[string]string{"aac": ".m4a", "alac": ".m4a", "mp3": ".mp3", "opus": ".opus", "vorbis": ".ogg", "flac": ".flac"}

// ignored are files that systems leave behind.
func ignored(name string) bool {
	return strings.HasPrefix(name, ".") || name == "Thumbs.db" || name == "desktop.ini" || strings.HasPrefix(name, "@eaDir") || strings.HasSuffix(name, sidecar)
}

// sidecar marks audio that sleeve took out of a video.
const sidecar = ".sleeve-video"

// receive finds the audio files of a drop and counts the others.
func (e *Engine) receive(ctx context.Context, d *store.Drop) ([]*store.File, error) {
	root := e.DropDir(d.ID)
	known, err := e.DB.FilesOf(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	if len(known) > 0 && d.Others != nil && d.Bytes > 0 {
		return known, nil // a restart: files that are done have already left the folder
	}
	if err := e.splitImages(ctx, d, root); err != nil {
		return nil, err
	}
	var paths []string
	d.Others, d.Bytes = map[string]int{}, 0
	err = filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if de.IsDir() {
			if p != root && ignored(de.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !de.Type().IsRegular() || ignored(de.Name()) {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if notMusic[ext] {
			d.Others[ext]++
			return nil
		}
		paths = append(paths, p)
		return ctx.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("read the drop: %w", err)
	}
	disks, errs := make([]string, len(paths)), make([]error, len(paths))
	slots, wg := make(chan struct{}, max(1, e.cfg.Workers)), sync.WaitGroup{}
	var done atomic.Int64
	for i, p := range paths {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			disks[i], errs[i] = e.takeAudio(ctx, p)
			e.step(d, StepReceive, int(done.Add(1)), len(paths))
		})
	}
	wg.Wait()
	var rows []*store.File
	for i, disk := range disks {
		if errors.Is(errs[i], audio.ErrNoAudio) {
			d.Others[strings.ToLower(filepath.Ext(paths[i]))]++
			continue
		}
		if errs[i] != nil {
			return nil, errs[i]
		}
		if st, err := os.Stat(disk); err == nil {
			d.Bytes += st.Size()
		}
		rel, err := filepath.Rel(root, disk)
		if err != nil {
			return nil, fmt.Errorf("read the drop: %w", err)
		}
		rows = append(rows, &store.File{DropID: d.ID, Path: norm.NFC.String(filepath.ToSlash(rel)), Disk: disk})
	}
	if err := e.DB.AddFiles(ctx, rows); err != nil {
		return nil, err
	}
	if err := e.DB.SetDrop(ctx, d); err != nil {
		return nil, err
	}
	return e.DB.FilesOf(ctx, d.ID)
}

// takeAudio returns the file itself, or the audio track of a video.
func (e *Engine) takeAudio(ctx context.Context, path string) (string, error) {
	f, format, err := audio.Probe(ctx, path)
	if err != nil {
		return "", err
	}
	if !isVideo(path, format) {
		return path, nil
	}
	ext := audioExt[f.Codec]
	if ext == "" {
		return "", audio.ErrNoAudio
	}
	out := strings.TrimSuffix(path, filepath.Ext(path)) + ext
	if out == path {
		return path, nil
	}
	if _, err := os.Stat(out); err == nil {
		return "", fmt.Errorf("%s and its video are in the same drop", filepath.Base(out))
	}
	msg, err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-i", path, "-map", "0:a:0", "-vn", "-c", "copy", "-map_metadata", "0", out).CombinedOutput()
	if err != nil {
		return "", errors.Join(fmt.Errorf("take the audio out of %s: %s", filepath.Base(path), strings.TrimSpace(string(msg))), os.Remove(out))
	}
	// The video stays next to it and moves to the attic with the leftovers.
	return out, os.Rename(path, path+sidecar)
}

// isVideo tells a video file from a song with a cover.
func isVideo(path, format string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".m4a", ".m4b", ".mka", ".oga", ".ogg", ".opus":
		return false
	}
	return strings.Contains(format, "matroska") || strings.Contains(format, "mp4") || strings.Contains(format, "avi") || strings.Contains(format, "mpegts") || format == "mpeg" || strings.Contains(format, "asf") && strings.EqualFold(filepath.Ext(path), ".wmv")
}

// check decodes the files, a few at a time. Results are remembered by
// checksum, so nothing is decoded twice.
func (e *Engine) check(ctx context.Context, d *store.Drop, rows []*store.File) ([]*music.File, error) {
	out, errs := make([]*music.File, len(rows)), make([]error, len(rows))
	slots, wg := make(chan struct{}, max(1, e.cfg.Workers)), sync.WaitGroup{}
	var done atomic.Int64
	e.step(d, StepCheck, 0, len(rows))
	for i, r := range rows {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if ctx.Err() == nil {
				out[i], errs[i] = e.checkOne(ctx, r)
			}
			e.step(d, StepCheck, int(done.Add(1)), len(rows))
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, e.DB.SetFiles(ctx, rows...)
}

func (e *Engine) checkOne(ctx context.Context, r *store.File) (*music.File, error) {
	if r.SHA256 == "" {
		sum, err := audio.Hash(r.Disk)
		if err != nil {
			return nil, err
		}
		r.SHA256 = sum
	}
	f, err := e.DB.Checked(ctx, r.SHA256)
	if err != nil {
		return nil, err
	}
	if f == nil {
		if f, err = audio.Check(ctx, r.Disk); err != nil {
			return nil, fmt.Errorf("%s: %w", r.Path, err)
		}
		if err := audio.Fingerprint(ctx, f); err != nil && f.Error == "" {
			f.Error = err.Error()
		}
		if f.Tags, err = tags.Read(r.Disk); err != nil {
			f.Tags = music.Tags{} // unreadable tags are as good as none
		}
		if err := e.DB.SaveChecked(ctx, f); err != nil {
			return nil, err
		}
	}
	f.Path, f.Disk = r.Path, r.Disk
	return f, nil
}

const lookups = 4 // at the same time; the client keeps to the allowed rate

// listen asks AcoustID about every file.
func (e *Engine) listen(ctx context.Context, d *store.Drop, files []*music.File) (map[string][]acoustid.Hit, error) {
	out, errs := map[string][]acoustid.Hit{}, make([]error, len(files))
	var mu sync.Mutex
	var done atomic.Int64
	slots, wg := make(chan struct{}, lookups), sync.WaitGroup{}
	e.step(d, StepIdentify, 0, len(files))
	for i, f := range files {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			hits, err := e.AcoustID.Lookup(ctx, f)
			mu.Lock()
			out[f.SHA256], errs[i] = hits, err
			mu.Unlock()
			e.step(d, StepIdentify, int(done.Add(1)), len(files))
		})
	}
	wg.Wait()
	return out, errors.Join(errs...)
}

// pictures returns the images that look like a front cover in the folders of
// some files, best name first.
func pictures(files []*music.File) []string {
	var dirs []string
	for _, f := range files {
		d := filepath.Dir(f.Disk)
		for range 2 { // the album's folder may be one above the disc's
			if !slices.Contains(dirs, d) {
				dirs = append(dirs, d)
			}
			if !discDir.MatchString(filepath.Base(d)) {
				break
			}
			d = filepath.Dir(d)
		}
	}
	var out []string
	for _, d := range dirs {
		es, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, x := range es {
			if coverName.MatchString(x.Name()) {
				out = append(out, filepath.Join(d, x.Name()))
			}
		}
	}
	return out
}
