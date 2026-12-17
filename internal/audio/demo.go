package audio

import (
	"io"
	"math"
	"math/rand/v2"
)

const (
	demoSampleRate = 44100
	demoChannels   = 2
	demoBPM        = 120.0
	demoBeats      = 32 // 16-second loop
)

// DemoDecoder synthesizes a rich, looping electronic track (kick, snare, hi-hat,
// sub-bassline, warm pad, and high chime/arp) implementing mygo/audio.Decoder.
type DemoDecoder struct {
	pos      int64
	totalLen int64
	rng      *rand.Rand
}

func NewDemoDecoder() *DemoDecoder {
	beatDur := 60.0 / demoBPM
	total := int64(math.Round(demoSampleRate * beatDur * demoBeats))
	return &DemoDecoder{
		totalLen: total,
		rng:      rand.New(rand.NewPCG(42, 99)),
	}
}

func (d *DemoDecoder) SampleRate() int { return demoSampleRate }
func (d *DemoDecoder) Channels() int   { return demoChannels }
func (d *DemoDecoder) Len() int64      { return d.totalLen }

func (d *DemoDecoder) SetPosition(frame int64) error {
	if frame < 0 {
		frame = 0
	}
	if frame > d.totalLen {
		frame = d.totalLen
	}
	d.pos = frame
	return nil
}

func (d *DemoDecoder) Read(buf []float32) (int, error) {
	if d.pos >= d.totalLen {
		return 0, io.EOF
	}
	frames := len(buf) / demoChannels
	if frames == 0 {
		return 0, nil
	}
	if rem := d.totalLen - d.pos; int64(frames) > rem {
		frames = int(rem)
	}

	beatDur := 60.0 / demoBPM // 0.5s per beat
	arpFreqs := [8]float64{220.0, 261.63, 329.63, 392.0, 440.0, 523.25, 659.25, 783.99}
	bassFreqs := [4]float64{55.0, 55.0, 65.41, 49.0}

	for f := range frames {
		cur := d.pos
		tSec := float64(cur) / demoSampleRate
		beatF := tSec / beatDur
		beatIdx := int(beatF)
		beatFrac := (beatF - float64(beatIdx)) * beatDur

		var sampleL, sampleR float64

		// 1. Punchy 808 Kick on every downbeat (excites SubBass + Bass + KickEnvelope)
		kEnv := math.Exp(-beatFrac * 10.5)
		kFreq := 46.0 + 115.0*math.Exp(-beatFrac*22.0)
		kick := math.Sin(2*math.Pi*kFreq*beatFrac) * kEnv * 0.56
		sampleL += kick
		sampleR += kick

		// 2. Crisp Snare / Clap on beats 1, 3, 5... (excites Snare white ripples)
		if beatIdx%2 == 1 && beatFrac < 0.28 {
			sEnv := math.Exp(-beatFrac * 18.0)
			noise := d.rng.Float64()*2 - 1
			body := math.Sin(2*math.Pi*195.0*beatFrac) * math.Exp(-beatFrac*14.0)
			snare := (noise*0.65 + body*0.35) * sEnv * 0.36
			sampleL += snare * 0.95
			sampleR += snare * 1.05
		}

		// 3. 16th-note Hi-hats + occasional bright bell chime (excites Presence/Brilliance/Air + Meteors)
		sixteenth := math.Mod(beatF*4.0, 1.0) * (beatDur / 4.0)
		hatEnv := math.Exp(-sixteenth * 45.0)
		hat := (d.rng.Float64()*2 - 1) * hatEnv * 0.14
		sampleL += hat * 0.85
		sampleR += hat * 1.15

		if beatIdx%4 == 2 && beatFrac < 0.32 {
			bellEnv := math.Exp(-beatFrac * 9.0)
			bell := (math.Sin(2*math.Pi*3680*beatFrac) + 0.5*math.Sin(2*math.Pi*5520*beatFrac)) * bellEnv * 0.14
			sampleL += bell * 1.1
			sampleR += bell * 0.9
		}

		// 4. Rolling Sub-Bass & Warm Pad (excites LowMid / Mid)
		barIdx := (beatIdx / 4) % len(bassFreqs)
		bFreq := bassFreqs[barIdx]
		bassSig := math.Sin(2*math.Pi*bFreq*tSec) * 0.22
		pad := (math.Sin(2*math.Pi*(bFreq*4)*tSec)*0.5 + math.Sin(2*math.Pi*(bFreq*6)*tSec)*0.35) *
			(0.55 + 0.45*math.Sin(2*math.Pi*tSec/4.0)) * 0.11
		sampleL += bassSig + pad*0.92
		sampleR += bassSig + pad*1.08

		// 5. Melodic Synth Arp (excites HighMid)
		step16 := int(beatF*2.0) % len(arpFreqs)
		stepFrac := math.Mod(beatF*2.0, 1.0) * (beatDur / 2.0)
		arpFreq := arpFreqs[step16]
		arpEnv := math.Exp(-stepFrac * 9.5)
		arp := (math.Sin(2*math.Pi*arpFreq*tSec) + 0.35*math.Sin(4*math.Pi*arpFreq*tSec)) * arpEnv * 0.13
		sampleL += arp * (0.85 + 0.15*math.Sin(tSec*1.3))
		sampleR += arp * (0.85 - 0.15*math.Sin(tSec*1.3))

		outL := float32(max(-0.95, min(0.95, sampleL)))
		outR := float32(max(-0.95, min(0.95, sampleR)))
		buf[f*2] = outL
		buf[f*2+1] = outR
		d.pos++
	}
	return frames * demoChannels, nil
}

// DemoLRC provides synced lyrics for the 16-second procedural Demo loop.
const DemoLRC = `[00:00.00]Sonic frequencies awaken the obsidian grid
[00:04.00]Low-end pulses carve valleys into breathing light
[00:08.00]High harmonics shimmer like constellations overhead
[00:12.00]Sonex native GPU topography · Drop any track to begin
`
