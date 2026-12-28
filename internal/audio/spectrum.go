package audio

import (
	"math"
	"math/cmplx"
)

const (
	fftSize     = 4096
	windowSecs  = 8
	silentLevel = -20 // dB; below that there's no edge worth measuring
	edgeWidthHz = 700
	edgeGapHz   = 250
	edgeFromHz  = 14500
)

// spectrum adds up the energy per frequency in four stretches of the song.
type spectrum struct {
	power    []float64
	window   []float64
	mono     []float64
	starts   [4]int64
	length   int64
	pos      int64 // samples seen so far
	blocks   int
	channels int
}

func newSpectrum(channels int, samples int64, rate int) *spectrum {
	s := &spectrum{
		power: make([]float64, fftSize/2+1), window: make([]float64, fftSize), mono: make([]float64, 0, fftSize),
		length: int64(windowSecs * rate), channels: max(1, channels),
	}
	for i := range s.window {
		s.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/(fftSize-1))
	}
	for i, at := range []float64{0.2, 0.4, 0.6, 0.8} {
		s.starts[i] = max(0, int64(float64(samples)*at)-s.length/2)
	}
	return s
}

func (s *spectrum) wanted(pos int64) bool {
	for _, a := range s.starts {
		if pos >= a && pos < a+s.length {
			return true
		}
	}
	return false
}

func (s *spectrum) add(b []byte) {
	frame := 4 * s.channels
	for i := 0; i+frame <= len(b); i += frame {
		if !s.wanted(s.pos) {
			s.pos++
			s.mono = s.mono[:0]
			continue
		}
		s.pos++
		v := 0.0
		for c := range s.channels {
			v += sample(b[i+4*c:])
		}
		s.mono = append(s.mono, v/float64(s.channels))
		if len(s.mono) == fftSize {
			s.block()
			s.mono = s.mono[:0]
		}
	}
}

func (s *spectrum) block() {
	x := make([]complex128, fftSize)
	for i, v := range s.mono {
		x[i] = complex(v*s.window[i], 0)
	}
	fft(x)
	for i := range s.power {
		a := cmplx.Abs(x[i])
		s.power[i] += a * a
	}
	s.blocks++
}

// edge finds the steepest drop in the treble: its frequency, and how much
// quieter it is just above than just below.
func (s *spectrum) edge(rate int) (khz, db float64) {
	if s.blocks == 0 {
		return 0, 0
	}
	hz := float64(rate) / fftSize
	level, loudest := make([]float64, len(s.power)), math.Inf(-1)
	for i, p := range s.power {
		level[i] = 10 * math.Log10(p/float64(s.blocks)+1e-14)
		loudest = max(loudest, level[i])
	}
	w, g := int(edgeWidthHz/hz), int(edgeGapHz/hz)
	lo, hi := int(edgeFromHz/hz), int(float64(rate)*0.5/hz)-w-g
	if hi <= lo || loudest < silentLevel {
		return 0, 0
	}
	sum := make([]float64, len(level)+1)
	for i, v := range level {
		sum[i+1] = sum[i] + v
	}
	mean := func(a int) float64 { return (sum[a+w] - sum[a]) / float64(w) }
	best, at := math.Inf(-1), lo
	for i := lo; i < hi; i++ {
		if d := mean(i-w) - mean(i+g); d > best {
			best, at = d, i
		}
	}
	return math.Round(float64(at)*hz/100) / 10, math.Round(best*10) / 10
}

// fft is an in-place radix-2 transform; len(x) must be a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		step := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*w
				x[start+k], x[start+k+size/2] = a+b, a-b
				w *= step
			}
		}
	}
}
