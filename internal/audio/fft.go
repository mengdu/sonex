package audio

import (
	"math"
	"math/cmplx"
)

const (
	FFTSize    = 1024
	BinCount   = FFTSize / 2
	DefaultSm  = 0.8
	DefaultMin = -75.0
	DefaultMax = -30.0
)

// Analyser mirrors Web Audio's AnalyserNode (1024-pt Blackman-windowed FFT,
// temporal smoothing, and dB-to-byte clamping with noise gate at MinDecibels).
type Analyser struct {
	Smoothing   float64
	MinDecibels float64
	MaxDecibels float64

	window   [FFTSize]float64
	bitRev   [FFTSize]int
	twiddles [FFTSize / 2]complex128
	buf      [FFTSize]complex128
	smoothed [BinCount]float64
}

// NewAnalyser returns a precomputed 1024-point FFT analyser.
func NewAnalyser() *Analyser {
	a := &Analyser{
		Smoothing:   DefaultSm,
		MinDecibels: DefaultMin,
		MaxDecibels: DefaultMax,
	}
	const n = FFTSize
	for i := range n {
		p := 2 * math.Pi * float64(i) / float64(n-1)
		a.window[i] = 0.42 - 0.5*math.Cos(p) + 0.08*math.Cos(2*p)
	}
	bits := 10 // log2(1024)
	for i := range n {
		r := 0
		x := i
		for b := 0; b < bits; b++ {
			r = (r << 1) | (x & 1)
			x >>= 1
		}
		a.bitRev[i] = r
	}
	for k := range n / 2 {
		ang := -2 * math.Pi * float64(k) / float64(n)
		a.twiddles[k] = complex(math.Cos(ang), math.Sin(ang))
	}
	return a
}

// Reset clears temporal smoothing history.
func (a *Analyser) Reset() {
	clear(a.smoothed[:])
}

// Decay smoothly attenuates the current smoothed spectrum when paused or idle.
func (a *Analyser) Decay(factor float64, out *[BinCount]uint8) {
	invRange := 255.0 / (a.MaxDecibels - a.MinDecibels)
	for i := range BinCount {
		a.smoothed[i] *= factor
		out[i] = magToByte(a.smoothed[i], a.MinDecibels, invRange)
	}
}

// Process computes the 512-bin frequency magnitude spectrum from up to 1024 mono samples.
// If len(samples) < 1024, the remaining tail is zero-padded.
func (a *Analyser) Process(samples []float32, out *[BinCount]uint8) {
	n := min(len(samples), FFTSize)
	for i := range FFTSize {
		var s float64
		if i < n {
			v := float64(samples[i])
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				s = v
			}
		}
		rev := a.bitRev[i]
		a.buf[rev] = complex(s*a.window[i], 0)
	}

	// Iterative Cooley-Tukey radix-2 FFT.
	for size := 2; size <= FFTSize; size <<= 1 {
		half := size >> 1
		step := FFTSize / size
		for start := 0; start < FFTSize; start += size {
			twIdx := 0
			for k := 0; k < half; k++ {
				w := a.twiddles[twIdx]
				twIdx += step
				even := a.buf[start+k]
				odd := w * a.buf[start+k+half]
				a.buf[start+k] = even + odd
				a.buf[start+k+half] = even - odd
			}
		}
	}

	sm := a.Smoothing
	invN := 1.0 / float64(FFTSize)
	invRange := 255.0 / (a.MaxDecibels - a.MinDecibels)
	for k := range BinCount {
		// Scale single-sided non-DC bins by 2/N so a unit sine maps cleanly around 0 dB.
		scale := invN
		if k > 0 {
			scale *= 2
		}
		mag := cmplx.Abs(a.buf[k]) * scale
		a.smoothed[k] = sm*a.smoothed[k] + (1-sm)*mag
		out[k] = magToByte(a.smoothed[k], a.MinDecibels, invRange)
	}
}

func magToByte(mag, minDB, invRange float64) uint8 {
	if mag <= 1e-12 {
		return 0
	}
	db := 20 * math.Log10(mag)
	if db <= minDB {
		return 0
	}
	scaled := (db - minDB) * invRange
	if scaled >= 255 {
		return 255
	}
	if scaled <= 0 {
		return 0
	}
	return uint8(scaled)
}
