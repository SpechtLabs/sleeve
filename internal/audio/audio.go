// Package audio finds out what is really inside an audio file. It decodes
// the whole file instead of believing its header.
package audio

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // FLAC defines its checksum as MD5
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spechtlabs/sleeve/internal/music"
)

// ErrNoAudio means that the file has no audio track.
var ErrNoAudio = errors.New("no audio track")

const (
	// wrongLength is how many seconds header and audio may differ.
	wrongLength = 1.5
	// lossyEdgeDB and lossyEdgeKHz describe the cut-off that lossy encoders
	// leave behind. Calibrated on real CD rips and re-encoded copies.
	lossyEdgeDB  = 30
	lossyEdgeKHz = 20.6
	maxMessage   = 300
)

type probe struct {
	Streams []struct {
		CodecType   string `json:"codec_type"`
		CodecName   string `json:"codec_name"`
		SampleRate  string `json:"sample_rate"`
		RawBits     string `json:"bits_per_raw_sample"`
		BitRate     string `json:"bit_rate"`
		Duration    string `json:"duration"`
		Channels    int    `json:"channels"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
	Format struct {
		Name     string `json:"format_name"`
		Duration string `json:"duration"`
		BitRate  string `json:"bit_rate"`
	} `json:"format"`
}

// Probe reads the technical facts from the header. It returns ErrNoAudio for
// anything without an audio track.
func Probe(ctx context.Context, path string) (*music.File, string, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json", "--", path)
	raw, err := cmd.Output()
	if err != nil {
		return nil, "", ErrNoAudio
	}
	var p probe
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, "", fmt.Errorf("read ffprobe answer: %w", err)
	}
	f := &music.File{Disk: path}
	for i := range p.Streams {
		s := &p.Streams[i]
		if s.CodecType == "video" && s.Disposition.AttachedPic == 1 {
			f.HasCover = true
		}
		if s.CodecType != "audio" || f.Codec != "" {
			continue
		}
		f.Codec, f.Channels = s.CodecName, s.Channels
		f.Rate, f.Bits = atoi(s.SampleRate), atoi(s.RawBits)
		f.HeaderSecs = firstFloat(s.Duration, p.Format.Duration)
		f.Bitrate = int(firstFloat(s.BitRate, p.Format.BitRate) / 1000)
	}
	if f.Codec == "" || f.Rate == 0 || f.Channels == 0 {
		return nil, "", ErrNoAudio
	}
	return f, p.Format.Name, nil
}

// Check probes and decodes a file and fills in everything but its tags and
// its fingerprint.
func Check(ctx context.Context, path string) (*music.File, error) {
	f, _, err := Probe(ctx, path)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("check file: %w", err)
	}
	f.Size = st.Size()
	if f.SHA256, err = Hash(path); err != nil {
		return nil, err
	}
	d, err := decode(ctx, path, f)
	if err != nil {
		return nil, err
	}
	f.SampleMD5, f.Samples, f.Error = d.md5, d.samples, d.messages
	f.Duration = float64(d.samples) / float64(f.Rate)
	if f.Bitrate == 0 && f.Duration > 0 {
		f.Bitrate = int(float64(f.Size) * 8 / f.Duration / 1000)
	}
	switch {
	case d.failed || d.samples == 0:
		f.Flags = append(f.Flags, music.FlagDecodeError)
	case d.messages != "":
		f.Flags = append(f.Flags, music.FlagDecodeWarning)
	}
	if f.HeaderSecs > 0 && abs(f.Duration-f.HeaderSecs) > wrongLength {
		hole, err := hasHole(path)
		if err != nil {
			return nil, err
		}
		if hole {
			f.Flags = append(f.Flags, music.FlagHole)
		} else {
			f.Flags = append(f.Flags, music.FlagWrongLength)
		}
	}
	if f.Codec == "flac" {
		if want := flacMD5(path); want != "" && want != d.nativeMD5 {
			f.Flags = append(f.Flags, music.FlagWrongMD5)
		}
	}
	if f.Lossless() {
		f.CutKHz, f.CutDB = d.edge(f.Rate)
		if f.CutDB >= lossyEdgeDB && f.CutKHz <= lossyEdgeKHz {
			f.Flags = append(f.Flags, music.FlagLossyOrigin)
		}
	}
	return f, nil
}

// SampleMD5 decodes a file and returns the checksum and the number of its
// samples per channel. It's how sleeve proves that tagging changed nothing.
func SampleMD5(ctx context.Context, path string, channels int) (sum string, samples int64, err error) {
	f := &music.File{Channels: channels}
	d, err := decode(ctx, path, f)
	if err != nil {
		return "", 0, err
	}
	return d.md5, d.samples, nil
}

type decoded struct {
	spectrum  *spectrum
	md5       string
	nativeMD5 string // over samples in their original width, as FLAC stores it
	messages  string
	samples   int64
	failed    bool
}

func (d *decoded) edge(rate int) (khz, db float64) {
	if d.spectrum == nil {
		return 0, 0
	}
	return d.spectrum.edge(rate)
}

func decode(ctx context.Context, path string, f *music.File) (*decoded, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-i", path, "-map", "0:a:0", "-c:a", "pcm_s32le", "-f", "s32le", "-")
	var stderr bytes.Buffer
	cmd.Stderr = &limited{w: &stderr, left: maxMessage}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}
	d := &decoded{}
	sum, native := md5.New(), md5.New() //nolint:gosec // see import
	width := (f.Bits + 7) / 8
	if f.Codec != "flac" || width < 1 || width > 3 {
		width = 0
	}
	if f.Lossless() && f.HeaderSecs > 0 {
		d.spectrum = newSpectrum(f.Channels, int64(f.HeaderSecs*float64(f.Rate)), f.Rate)
	}
	buf, packed := make([]byte, 1<<18-(1<<18)%(4*max(1, f.Channels))), []byte(nil)
	var total int64
	rd := bufio.NewReaderSize(out, 1<<18)
	for {
		n, readErr := io.ReadFull(rd, buf)
		if n > 0 {
			sum.Write(buf[:n])
			if width > 0 {
				packed = pack(packed[:0], buf[:n], width)
				native.Write(packed)
			}
			if d.spectrum != nil {
				d.spectrum.add(buf[:n])
			}
			total += int64(n)
		}
		if readErr != nil {
			break
		}
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	d.failed = waitErr != nil
	d.messages = strings.TrimSpace(stderr.String())
	d.samples = total / 4 / int64(max(1, f.Channels))
	d.md5, d.nativeMD5 = hex.EncodeToString(sum.Sum(nil)), hex.EncodeToString(native.Sum(nil))
	return d, nil
}

// pack turns left-aligned 32 bit samples into samples of width bytes.
func pack(dst, src []byte, width int) []byte {
	for i := 0; i+4 <= len(src); i += 4 {
		dst = append(dst, src[i+4-width:i+4]...)
	}
	return dst
}

// flacMD5 returns the checksum FLAC keeps of its audio, or "" if the encoder
// didn't write one.
func flacMD5(path string) string {
	fd, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = fd.Close() }()
	head := make([]byte, 10)
	if _, err := io.ReadFull(fd, head); err != nil {
		return ""
	}
	start := int64(0)
	if string(head[:3]) == id3Mark {
		start = int64(10 + synchsafe(head[6:10]))
	}
	if _, err := fd.ReadAt(head[:4], start); err != nil || string(head[:4]) != "fLaC" {
		return ""
	}
	// The stream info should come first, but not every program knows that.
	for at := start + 4; ; {
		if _, err := fd.ReadAt(head[:4], at); err != nil {
			return ""
		}
		if head[0]&0x7f == 0 {
			sum := make([]byte, 16)
			if _, err := fd.ReadAt(sum, at+4+18); err != nil || bytes.Equal(sum, make([]byte, 16)) {
				return ""
			}
			return hex.EncodeToString(sum)
		}
		if head[0]&0x80 != 0 {
			return ""
		}
		at += 4 + int64(head[1])<<16 + int64(head[2])<<8 + int64(head[3])
	}
}

const (
	holeStep = 4096
	holeRun  = 16 // blocks: 64 KB of one repeated byte
)

// hasHole looks for a long run of one repeated byte, which is what data
// recovery and broken copies leave in the middle of a file.
func hasHole(path string) (bool, error) {
	fd, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("look for holes: %w", err)
	}
	defer func() { _ = fd.Close() }()
	head := make([]byte, 10)
	if n, _ := io.ReadFull(fd, head); n == 10 && string(head[:3]) == "ID3" {
		skip := int64(10 + synchsafe(head[6:10])) // padding inside the tag is no hole
		if _, err := fd.Seek(skip, io.SeekStart); err != nil {
			return false, fmt.Errorf("look for holes: %w", err)
		}
	}
	block, run := make([]byte, holeStep), 0
	for {
		if _, err := io.ReadFull(fd, block); err != nil {
			return false, nil
		}
		if bytes.Count(block, block[:1]) == holeStep {
			if run++; run >= holeRun {
				return true, nil
			}
			continue
		}
		run = 0
	}
}

func synchsafe(b []byte) int {
	return int(b[0])<<21 | int(b[1])<<14 | int(b[2])<<7 | int(b[3])
}

// Hash returns the SHA-256 checksum of a file.
func Hash(path string) (string, error) {
	fd, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("hash file: %w", err)
	}
	defer func() { _ = fd.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, fd); err != nil {
		return "", fmt.Errorf("hash file: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func sample(b []byte) float64 {
	return float64(int32(binary.LittleEndian.Uint32(b))) / (1 << 31)
}

type limited struct {
	w    io.Writer
	left int
}

// Write keeps the beginning of the messages and swallows the rest.
func (l *limited) Write(p []byte) (int, error) {
	if n := min(len(p), l.left); n > 0 {
		l.left -= n
		if _, err := l.w.Write(p[:n]); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func firstFloat(ss ...string) float64 {
	for _, s := range ss {
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			return v
		}
	}
	return 0
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// JoinedMD5 returns the checksum of the samples of several files in a row.
func JoinedMD5(ctx context.Context, paths ...string) (string, error) {
	sum := md5.New() //nolint:gosec // a checksum, not a secret
	for _, p := range paths {
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-i", p, "-map", "0:a:0", "-f", "s32le", "-c:a", "pcm_s32le", "-")
		cmd.Stdout, cmd.Stderr = sum, &stderr
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("decode %s: %w: %s", filepath.Base(p), err, bytes.TrimSpace(stderr.Bytes()))
		}
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
