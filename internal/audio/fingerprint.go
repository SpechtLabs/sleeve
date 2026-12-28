package audio

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"os/exec"

	"github.com/spechtlabs/sleeve/internal/music"
)

const (
	maxShift   = 40 // fingerprint values, about 5 seconds
	minOverlap = 60
)

var errNoFingerprint = errors.New("the audio is too short or silent for a fingerprint")

// Fingerprint runs fpcalc and fills in the compressed form for AcoustID and
// the raw form for comparing files.
func Fingerprint(ctx context.Context, f *music.File) error {
	raw, err := exec.CommandContext(ctx, "fpcalc", "-json", "-raw", f.Disk).Output()
	if err != nil && len(raw) == 0 { // a damaged file gives an error and a usable fingerprint
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return fmt.Errorf("%w: %s", errNoFingerprint, bytes.TrimSpace(exit.Stderr))
		}
		return fmt.Errorf("run fpcalc: %w", err)
	}
	var out struct {
		Fingerprint []uint32 `json:"fingerprint"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("read fingerprint: %w", err)
	}
	if len(out.Fingerprint) == 0 {
		return errNoFingerprint
	}
	f.Raw, f.Fingerprint = out.Fingerprint, compress(out.Fingerprint)
	return nil
}

// SameAudio says how alike two fingerprints are, from 0 to 1. Different songs
// give about 0.5, the same recording more than 0.9.
func SameAudio(a, b []uint32) float64 {
	best := 0.0
	for shift := -maxShift; shift <= maxShift; shift++ {
		x, y := a, b
		if shift >= 0 {
			x = x[min(shift, len(x)):]
		} else {
			y = y[min(-shift, len(y)):]
		}
		n := min(len(x), len(y))
		if n < minOverlap {
			continue
		}
		diff := 0
		for i := range n {
			diff += bits.OnesCount32(x[i] ^ y[i])
		}
		best = max(best, 1-float64(diff)/float64(32*n))
	}
	return best
}

const (
	algorithm  = 1 // fpcalc's default
	normalBits = 3
	normalMax  = 1<<normalBits - 1
	extraBits  = 5
)

// compress packs a raw fingerprint the way Chromaprint does, so fpcalc has to
// decode every file only once.
func compress(fp []uint32) string {
	var normal, extra []byte
	prev := uint32(0)
	for _, v := range fp {
		x, last := v^prev, 0
		prev = v
		for bit := 1; x != 0; bit, x = bit+1, x>>1 {
			if x&1 == 0 {
				continue
			}
			d := bit - last
			last = bit
			if d >= normalMax {
				normal, extra = append(normal, normalMax), append(extra, byte(d-normalMax))
				continue
			}
			normal = append(normal, byte(d))
		}
		normal = append(normal, 0)
	}
	n := len(fp)
	out := []byte{algorithm, byte(n >> 16), byte(n >> 8), byte(n)}
	out = append(out, packBits(normal, normalBits)...)
	out = append(out, packBits(extra, extraBits)...)
	return base64.RawURLEncoding.EncodeToString(out)
}

func packBits(vals []byte, width int) []byte {
	var out []byte
	acc, have := 0, 0
	for _, v := range vals {
		acc |= int(v) << have
		for have += width; have >= 8; have -= 8 {
			out = append(out, byte(acc))
			acc >>= 8
		}
	}
	if have > 0 {
		out = append(out, byte(acc))
	}
	return out
}
