package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/sync/errgroup"
	"golang.org/x/text/encoding/charmap"

	"github.com/spechtlabs/sleeve/internal/audio"
	"github.com/spechtlabs/sleeve/internal/library"
	"github.com/spechtlabs/sleeve/internal/music"
	"github.com/spechtlabs/sleeve/internal/store"
)

// cueTrack is one song on a CD that was ripped into a single file.
type cueTrack struct {
	title  string
	artist string
	number int
	start  int // in CD sectors, 75 per second
}

type cueSheet struct {
	file   string
	title  string
	artist string
	date   string
	genre  string
	tracks []cueTrack
}

var cueLine = regexp.MustCompile(`^\s*(?:REM\s+)?(FILE|TITLE|PERFORMER|DATE|GENRE|TRACK|INDEX)\s+(?:"([^"]*)"|(\S+))\s*(\S*)`)

const sectorsPerSecond = 75

// readCue returns nil if the sheet doesn't describe one file with several
// songs. A sheet for songs that are files already says nothing new.
func readCue(raw []byte) *cueSheet {
	if !utf8.Valid(raw) { // older rippers write in the code page of Windows
		if s, err := charmap.Windows1252.NewDecoder().Bytes(raw); err == nil {
			raw = s
		}
	}
	c := &cueSheet{}
	for line := range strings.Lines(strings.TrimPrefix(string(raw), "\ufeff")) {
		m := cueLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		value := m[2] + m[3]
		var t *cueTrack
		if len(c.tracks) > 0 {
			t = &c.tracks[len(c.tracks)-1]
		}
		switch m[1] {
		case "FILE":
			if c.file != "" {
				return nil
			}
			c.file = value
		case "TRACK":
			n, err := strconv.Atoi(value)
			if err != nil || m[4] != "AUDIO" {
				return nil // a data track has no place in a music file
			}
			c.tracks = append(c.tracks, cueTrack{number: n, start: -1})
		case "INDEX":
			at, ok := cueTime(m[4])
			if t == nil || !ok {
				return nil
			}
			if value == "01" {
				t.start = at
			}
		case "TITLE":
			if t != nil {
				t.title = value
			} else {
				c.title = value
			}
		case "PERFORMER":
			if t != nil {
				t.artist = value
			} else {
				c.artist = value
			}
		case "DATE":
			c.date = value
		case "GENRE":
			c.genre = value
		}
	}
	if len(c.tracks) < 2 || c.file == "" {
		return nil
	}
	c.tracks[0].start = 0 // whatever comes before the first song stays with it
	for i := 1; i < len(c.tracks); i++ {
		if c.tracks[i].start <= c.tracks[i-1].start {
			return nil
		}
	}
	return c
}

// cueTime reads minutes:seconds:frames.
func cueTime(s string) (int, bool) {
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return 0, false
	}
	n := [3]int{}
	for i := range p {
		v, err := strconv.Atoi(p[i])
		if err != nil || v < 0 || i == 1 && v >= 60 || i == 2 && v >= sectorsPerSecond {
			return 0, false
		}
		n[i] = v
	}
	return (n[0]*60+n[1])*sectorsPerSecond + n[2], true
}

// splitImages looks for CDs in one file and cuts them into songs. A CD that
// can't be cut with proof stays as it is and ends up in the inbox.
func (e *Engine) splitImages(ctx context.Context, d *store.Drop, root string) error {
	var sheets []string
	err := filepath.WalkDir(root, func(p string, de fs.DirEntry, err error) error {
		if err == nil && de.Type().IsRegular() && !ignored(de.Name()) && strings.EqualFold(filepath.Ext(p), ".cue") {
			sheets = append(sheets, p)
		}
		return err
	})
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the drop: %w", err)
	}
	for _, p := range sheets {
		raw, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("read cue sheet: %w", err)
		}
		c := readCue(raw)
		if c == nil {
			continue
		}
		image := imageOf(p, c.file)
		if image == "" {
			continue
		}
		e.Events.Send(Event{Kind: "step", Step: StepReceive, Drop: d.ID, Message: fmt.Sprintf("Cutting a CD into %d songs", len(c.tracks))})
		if err := e.split(ctx, image, c); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			e.Log.WarnContext(ctx, "can't split a CD", slog.String("file", filepath.Base(image)), slog.Any("error", err))
		}
	}
	return nil
}

// imageOf finds the big file. Many sheets still name the WAV from before the
// file was compressed.
func imageOf(sheet, name string) string {
	dir := filepath.Dir(sheet)
	es, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	stem := func(s string) string { return strings.ToLower(strings.TrimSuffix(s, filepath.Ext(s))) }
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	for _, want := range []func(string) bool{
		func(s string) bool { return strings.EqualFold(s, name) },
		func(s string) bool { return stem(s) == stem(name) },
		func(s string) bool { return stem(s) == stem(filepath.Base(sheet)) },
	} {
		for _, x := range es {
			if x.Type().IsRegular() && !notMusic[strings.ToLower(filepath.Ext(x.Name()))] && !ignored(x.Name()) && want(x.Name()) {
				return filepath.Join(dir, x.Name())
			}
		}
	}
	return ""
}

var (
	errNotWhole = errors.New("the songs don't add up to the whole CD")
	errNoSplit  = errors.New("only lossless CDs can be cut without loss")
)

func (e *Engine) split(ctx context.Context, image string, c *cueSheet) error {
	f, err := audio.Check(ctx, image)
	if err != nil {
		return err
	}
	if !f.Lossless() || f.Damaged() || f.Rate%sectorsPerSecond != 0 {
		return errNoSplit
	}
	per := f.Rate / sectorsPerSecond
	if int64(c.tracks[len(c.tracks)-1].start*per) >= f.Samples {
		return errNotWhole
	}
	out := strings.TrimSuffix(image, filepath.Ext(image)) + ".sleeve-songs"
	if err := errors.Join(os.RemoveAll(out), os.Mkdir(out, 0o750)); err != nil { // what an interrupted cut left behind
		return fmt.Errorf("create folder: %w", err)
	}
	give := func(err error) error { return errors.Join(err, os.RemoveAll(out)) }
	// One ffmpeg reads the CD once and writes every song. The slow part on a
	// NAS is decoding, so one run per song would take ten times as long.
	_, coding := ext(&music.File{Codec: "wavpack", Bits: f.Bits})
	split, cuts, outputs := fmt.Sprintf("[0:a:0]asplit=%d", len(c.tracks)), "", []string{}
	songs := make([]string, len(c.tracks))
	for i, t := range c.tracks {
		songs[i] = filepath.Join(out, fmt.Sprintf("%02d - %s.flac", t.number, library.Name(t.title)))
		split += fmt.Sprintf("[in%d]", i)
		cuts += fmt.Sprintf(";[in%d]atrim=start_sample=%d", i, t.start*per)
		if i+1 < len(c.tracks) {
			cuts += fmt.Sprintf(":end_sample=%d", c.tracks[i+1].start*per)
		}
		cuts += fmt.Sprintf(",asetpts=PTS-STARTPTS[out%d]", i)
		artist := t.artist
		if artist == "" {
			artist = c.artist
		}
		outputs = append(outputs, "-map", fmt.Sprintf("[out%d]", i), "-map_metadata", "-1")
		for _, tag := range []string{"title=" + t.title, "artist=" + artist, "album_artist=" + c.artist, "album=" + c.title, "track=" + strconv.Itoa(t.number), "date=" + c.date, "genre=" + c.genre} {
			outputs = append(outputs, "-metadata", tag)
		}
		outputs = append(append(outputs, coding...), songs[i])
	}
	args := append([]string{"-nostdin", "-v", "error", "-y", "-i", image, "-filter_complex", split + cuts}, outputs...)
	if msg, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
		return give(fmt.Errorf("cut the songs: %w: %s", err, strings.TrimSpace(string(msg))))
	}
	var sum, whole string
	both, bctx := errgroup.WithContext(ctx)
	both.Go(func() (err error) { whole, err = audio.JoinedMD5(bctx, image); return err })
	both.Go(func() (err error) { sum, err = audio.JoinedMD5(bctx, songs...); return err })
	if err := both.Wait(); err != nil {
		return give(err)
	}
	if sum != whole {
		return give(errNotWhole)
	}
	final := strings.TrimSuffix(image, filepath.Ext(image))
	if exists(final) {
		final += " (songs)"
	}
	// First the songs, then the CD: a restart in between only cuts it again.
	if err := os.Rename(out, final); err != nil {
		return give(fmt.Errorf("move the songs: %w", err))
	}
	return os.Rename(image, image+sidecar)
}
