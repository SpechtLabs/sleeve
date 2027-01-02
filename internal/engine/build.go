package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/cover"
	"github.com/spechtlabs/sleeve/internal/match"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/musicbrainz"
	"github.com/spechtlabs/sleeve/internal/store"
	"github.com/spechtlabs/sleeve/internal/tags"
)

var (
	discDir   = regexp.MustCompile(`(?i)^(cd|disc|disk)[ _-]*(\d+)|^(flac|mp3)$`)
	coverName = regexp.MustCompile(`(?i)^(cover|folder|front)\.(jpe?g|png|webp)$`)
)

// untouched compares an MP3 with its tagged copy byte by byte, for the few that
// a decoder reads differently as soon as the tag has another size.
func untouched(codec, from, out string) bool {
	if codec != "mp3" {
		return false
	}
	same, err := audio.SameFrames(from, out)
	return err == nil && same
}

// errChanged stops a file whose audio isn't the same after tagging.
var errChanged = errors.New("the audio changed while the tags were written")

// fileError is a problem with one file. Its album waits in the inbox, and the
// rest of the drop goes on.
type fileError struct{ err error }

func (f *fileError) Error() string { return f.err.Error() }
func (f *fileError) Unwrap() error { return f.err }

// item is a file on its way into the library.
type item struct {
	row      *store.File
	file     *music.File
	set      *tags.Set
	release  *musicbrainz.Release
	fit      *match.Fit
	evidence []string
	label    *Home // the album that the label names, for a song that no catalog has
}

// ext returns the file extension for a codec, and whether sleeve has to
// rewrap or convert the audio. Only lossless formats that can't hold tags
// properly are converted, to FLAC and without changing a sample.
func ext(f *music.File) (extension string, rewrap []string) {
	have := strings.ToLower(filepath.Ext(f.Disk))
	switch f.Codec {
	case "flac":
		if have == ".ogg" || have == ".oga" || have == ".mka" {
			return ".flac", []string{"-c:a", "copy"}
		}
		return ".flac", nil
	case "mp3":
		return ".mp3", nil
	case "opus":
		return ".opus", nil
	case "vorbis":
		return ".ogg", nil
	case "wmav1", "wmav2", "wmapro":
		return ".wma", nil
	case "aac", "alac":
		if have != ".m4a" && have != ".mp4" && have != ".m4b" {
			return ".m4a", []string{"-c:a", "copy"}
		}
		return ".m4a", nil
	}
	if f.Lossless() {
		format := "s16"
		if f.Bits > 16 || f.Bits == 0 && strings.Contains(f.Codec, "24") {
			format = "s32"
		}
		return ".flac", []string{"-c:a", "flac", "-compression_level", "8", "-sample_fmt", format, "-bits_per_raw_sample", strconv.Itoa(max(16, f.Bits))}
	}
	return "", nil
}

// build makes the finished file in the work folder and proves that its audio
// is the same as in the dropped file.
func (e *Engine) build(ctx context.Context, it *item, img []byte) (string, error) {
	extension, rewrap := ext(it.file)
	if extension == "" {
		return "", &fileError{fmt.Errorf("sleeve can't tag %s files yet", it.file.Codec)}
	}
	tmp, err := os.CreateTemp(e.work(), "*"+extension)
	if err != nil {
		return "", fmt.Errorf("create a working copy: %w", err)
	}
	out := tmp.Name()
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("create a working copy: %w", err)
	}
	fail := func(err error) (string, error) {
		_ = os.Remove(out) // the next start clears the folder anyway
		return "", err
	}
	codec := it.file.Codec
	if rewrap != nil {
		args := append([]string{"-nostdin", "-v", "error", "-y", "-i", it.file.Disk, "-map", "0:a:0", "-vn"}, rewrap...)
		if msg, err := exec.CommandContext(ctx, "ffmpeg", append(args, out)...).CombinedOutput(); err != nil {
			return fail(&fileError{fmt.Errorf("convert %s: %s", it.row.Path, strings.TrimSpace(string(msg)))})
		}
		if extension == ".flac" {
			codec = "flac"
		}
	} else if err := copyFile(it.file.Disk, out); err != nil {
		return fail(err)
	}
	if err := tags.Write(out, codec, it.set, img); err != nil {
		return fail(&fileError{fmt.Errorf("%s: %w", it.row.Path, err)})
	}
	sum, _, err := audio.SampleMD5(ctx, out, it.file.Channels)
	if err != nil {
		return fail(fmt.Errorf("verify %s: %w", it.row.Path, err))
	}
	if sum != it.file.SampleMD5 {
		if !untouched(it.file.Codec, it.file.Disk, out) {
			return fail(&fileError{fmt.Errorf("%s: %w", it.row.Path, errChanged)})
		}
		it.file.SampleMD5 = sum // what the file in the library decodes to
	}
	if err := os.Chmod(out, 0o644); err != nil { //nolint:gosec // the media server runs as another user
		return fail(fmt.Errorf("set permissions: %w", err))
	}
	return out, syncFile(out)
}

// facts describes the finished file for the library.
func (e *Engine) facts(it *item, staged string) (music.File, error) {
	f := *it.file
	f.Path, f.Disk, f.Tags, f.HasCover = "", "", music.Tags{}, false
	st, err := os.Stat(staged)
	if err != nil {
		return f, fmt.Errorf("look at the finished file: %w", err)
	}
	f.Size = st.Size()
	if filepath.Ext(staged) == ".flac" && f.Codec != "flac" {
		f.Codec = "flac"
		f.Bitrate = int(float64(f.Size) * 8 / max(1, f.Duration) / 1000)
	}
	if f.SHA256, err = audio.Hash(staged); err != nil {
		return f, err
	}
	var flags []string
	for _, x := range f.Flags {
		if x != music.FlagWrongLength { // repaired while tagging
			flags = append(flags, x)
		}
	}
	f.Flags = flags
	return f, nil
}

// findCover looks at the Cover Art Archive first, then at what came with the
// files. If nothing reaches a decent size, the largest one wins.
func (e *Engine) findCover(ctx context.Context, release, group string, files []*music.File) ([]byte, error) {
	var best []byte
	offer := func(img []byte) bool {
		if cover.Size(img) > cover.Size(best) {
			best = img
		}
		return cover.Size(best) >= cover.Large
	}
	if release != "" {
		img, err := e.Covers.Release(ctx, release, group)
		if err != nil {
			return nil, err
		}
		if offer(img) {
			return cover.JPEG(best), nil
		}
	}
	for _, p := range pictures(files) {
		if img, err := os.ReadFile(p); err == nil {
			offer(img)
		}
	}
	for _, f := range files[:min(3, len(files))] {
		if cover.Size(best) >= cover.Large {
			break
		}
		offer(tags.Cover(f.Disk))
	}
	if best == nil {
		return nil, nil
	}
	return cover.JPEG(best), nil
}

// copyFile clones a file where the file system can do that, and copies it
// otherwise.
func copyFile(from, to string) error {
	if cloneFile(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("copy file: %w", err)
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("copy file: %w", err)
	}
	if _, err := io.Copy(out, in); err != nil {
		return errors.Join(fmt.Errorf("copy file: %w", err), out.Close())
	}
	return out.Close()
}

func syncFile(path string) error {
	fd, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("write to disk: %w", err)
	}
	return errors.Join(fd.Sync(), fd.Close())
}

func syncDir(path string) {
	if fd, err := os.Open(path); err == nil {
		_ = fd.Sync() // some file systems don't support this, and then there's nothing to do
		_ = fd.Close()
	}
}
