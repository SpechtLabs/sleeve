package audio

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"

	"github.com/spechtlabs/sleeve/internal/music"
)

const (
	speechRate   = 8000
	speechSecs   = 15 // of one sample
	speechFrame  = speechRate / 50
	speechFrames = speechSecs * 50
	tooQuiet     = 20.0 / 32768 // nothing to judge
	quietShare   = 0.5          // of the average level: a pause
	manyPauses   = 0.3          // of all frames
	unevenSound  = 0.55         // vowels and hisses take turns
	maxSamples   = 4            // per file
)

// Speech listens to short samples of a file and counts those that sound like
// somebody talking. Speech has pauses between the words, and its sound jumps
// between vowels and hisses; a song goes on. Samples that are almost silent
// don't count. One sample says little: some songs are quiet and some have
// interludes, so judge a whole album.
func Speech(ctx context.Context, f *music.File) (talking, samples int, err error) {
	n := min(maxSamples, 1+int(f.Duration/60))
	for i := range n {
		at := f.Duration*float64(i+1)/float64(n+1) - speechSecs/2
		b, err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "quiet", "-ss", strconv.FormatFloat(max(0, at), 'f', 2, 64), "-t", strconv.Itoa(speechSecs),
			"-i", f.Disk, "-map", "0:a:0", "-ac", "1", "-ar", strconv.Itoa(speechRate), "-c:a", "pcm_s32le", "-f", "s32le", "-").Output()
		if ctx.Err() != nil {
			return 0, 0, ctx.Err()
		}
		if err != nil && len(b) == 0 {
			return 0, 0, fmt.Errorf("listen to %s: %w", f.Path, err)
		}
		if yes, ok := talks(b); ok {
			samples++
			if yes {
				talking++
			}
		}
	}
	return talking, samples, nil
}

// talks judges one sample. It's not ok if there's too little to hear.
func talks(b []byte) (yes, ok bool) {
	levels, crossings := make([]float64, 0, speechFrames), make([]float64, 0, speechFrames)
	for r := bytes.NewBuffer(b); r.Len() >= 4*speechFrame; {
		frame := r.Next(4 * speechFrame)
		sum, crossed, last := 0.0, 0, 0.0
		for i := 0; i < len(frame); i += 4 {
			v := sample(frame[i:])
			sum += v * v
			if i > 0 && (v < 0) != (last < 0) {
				crossed++
			}
			last = v
		}
		levels, crossings = append(levels, math.Sqrt(sum/speechFrame)), append(crossings, float64(crossed))
	}
	if len(levels) < speechFrames/4 {
		return false, false
	}
	level, _ := spread(levels)
	if level < tooQuiet {
		return false, false
	}
	pauses := 0
	for _, v := range levels {
		if v < quietShare*level {
			pauses++
		}
	}
	mean, deviation := spread(crossings)
	return float64(pauses) > manyPauses*float64(len(levels)) && deviation > unevenSound*mean, true
}

// spread is the mean and the standard deviation.
func spread(vs []float64) (mean, deviation float64) {
	for _, v := range vs {
		mean += v / float64(len(vs))
	}
	for _, v := range vs {
		deviation += (v - mean) * (v - mean) / float64(len(vs))
	}
	return mean, math.Sqrt(deviation)
}
