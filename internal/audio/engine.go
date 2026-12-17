package audio

import (
	"math"
	"sort"
	"sync"
)

// AudioData holds the smoothed 8-band spectrum, timbral metrics, and kick detector state.
type AudioData struct {
	SubBass          float64
	Bass             float64
	LowMid           float64
	Mid              float64
	HighMid          float64
	Presence         float64
	Brilliance       float64
	Air              float64
	OldBass          float64
	OldMid           float64
	Treble           float64
	Energy           float64
	Warmth           float64
	Brightness       float64
	Sharpness        float64
	Smoothness       float64
	Density          float64
	SpectralCentroid float64

	KickLevel      float64
	KickFlux       float64
	KickThreshold  float64
	KickOnset      float64
	KickEnvelope   float64
	KickConfidence float64
}

// TriggerEvent is emitted when Pulse (Kick), Snare, or Meteor triggers fire.
type TriggerEvent struct {
	Action   string // "Pulse", "Snare", "Meteor"
	Strength float32
	IsWhite  bool
}

type TriggerConfig struct {
	Action        string
	Enabled       bool
	AutoTrack     bool
	BandStart     int
	BandEnd       int
	Sensitivity   float64
	Cooldown      int
	PulseStrength float64

	beatHold     int
	fluxHistory  [40]float64
	fluxHistIdx  int
	smoothedFlux float64
	prevFlux     float64
}

func newTrigger(action string) TriggerConfig {
	switch action {
	case "Pulse":
		return TriggerConfig{
			Action:        "Pulse",
			Enabled:       true,
			AutoTrack:     true,
			BandStart:     1,
			BandEnd:       2,
			Sensitivity:   0.85,
			Cooldown:      15,
			PulseStrength: 0.2,
		}
	case "Snare":
		return TriggerConfig{
			Action:        "Snare",
			Enabled:       true,
			BandStart:     47,
			BandEnd:       120,
			Sensitivity:   0.6,
			Cooldown:      30,
			PulseStrength: 0.3,
		}
	default: // Meteor
		return TriggerConfig{
			Action:        "Meteor",
			Enabled:       true,
			BandStart:     159,
			BandEnd:       174,
			Sensitivity:   0.45,
			Cooldown:      120,
			PulseStrength: 0.5,
		}
	}
}

type pulseFrame struct {
	t    float64
	bins [30]uint8
}

// Engine converts raw PCM samples into AudioData and trigger events matching AudioEngine.ts.
type Engine struct {
	mu       sync.Mutex
	analyser *Analyser
	detector *BeatDetector
	bins     [BinCount]uint8
	prevData [BinCount]float64
	prevBr   float64
	smoothed AudioData

	pulseTrigger  TriggerConfig
	snareTrigger  TriggerConfig
	meteorTrigger TriggerConfig

	pulseFrames   []pulseFrame
	elapsed       float64
	lastAutoTrack float64

	OnTrigger func(TriggerEvent)
}

func NewEngine() *Engine {
	return &Engine{
		analyser:      NewAnalyser(),
		detector:      NewBeatDetector(),
		pulseTrigger:  newTrigger("Pulse"),
		snareTrigger:  newTrigger("Snare"),
		meteorTrigger: newTrigger("Meteor"),
	}
}

func (e *Engine) SetBeatSensitivity(s float64) {
	e.mu.Lock()
	e.detector.Sensitivity = clampRange(s, 0, 100)
	e.mu.Unlock()
}

func (e *Engine) RawBins() [BinCount]uint8 {
	e.mu.Lock()
	out := e.bins
	e.mu.Unlock()
	return out
}

func (e *Engine) Step(samples []float32, playing bool, dt float64) AudioData {
	if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
		dt = 1.0 / 60.0
	}
	if dt > 0.25 {
		dt = 0.25
	}

	e.mu.Lock()
	e.elapsed += dt

	var energySum, centroidNum, centroidDen float64
	var subBassSum, bassSum, lowMidSum, midSum float64
	var highMidSum, presenceSum, brillianceSum, airSum float64
	var jumpVolSum float64
	var fluxPulse, fluxSnare, fluxMeteor float64
	var events []TriggerEvent

	if playing && len(samples) > 0 {
		e.analyser.Process(samples, &e.bins)
		e.trackAutoPulse()

		for i := range BinCount {
			val := float64(e.bins[i]) / 255.0
			energySum += val
			centroidNum += float64(i) * val
			centroidDen += val

			prevVal := e.prevData[i]
			jumpVolSum += math.Abs(val - prevVal)

			if i >= e.pulseTrigger.BandStart && i <= e.pulseTrigger.BandEnd {
				if diff := val - prevVal; diff > 0.01 {
					fluxPulse += diff
				}
			}
			if i >= e.snareTrigger.BandStart && i <= e.snareTrigger.BandEnd {
				if diff := val - prevVal; diff > 0.01 {
					fluxSnare += diff
				}
			}
			if i >= e.meteorTrigger.BandStart && i <= e.meteorTrigger.BandEnd {
				if diff := val - prevVal; diff > 0.01 {
					fluxMeteor += diff
				}
			}
			e.prevData[i] = val

			switch {
			case i <= 1:
				subBassSum += val
			case i <= 3:
				bassSum += val
			case i <= 7:
				lowMidSum += val
			case i <= 18:
				midSum += val
			case i <= 46:
				highMidSum += val
			case i <= 93:
				presenceSum += val
			case i <= 186:
				brillianceSum += val
			case i <= 372:
				airSum += val
			}
		}

		pulseBins := float64(max(1, e.pulseTrigger.BandEnd-e.pulseTrigger.BandStart+1))
		if ev, ok := evalTrigger(&e.pulseTrigger, fluxPulse/pulseBins); ok {
			events = append(events, ev)
		}
		snareBins := float64(max(1, e.snareTrigger.BandEnd-e.snareTrigger.BandStart+1))
		if ev, ok := evalTrigger(&e.snareTrigger, fluxSnare/snareBins); ok {
			events = append(events, ev)
		}
		meteorBins := float64(max(1, e.meteorTrigger.BandEnd-e.meteorTrigger.BandStart+1))
		if ev, ok := evalTrigger(&e.meteorTrigger, fluxMeteor/meteorBins); ok {
			events = append(events, ev)
		}
	} else {
		e.analyser.Decay(0.92, &e.bins)
		for i := range BinCount {
			e.prevData[i] = 0
		}
	}

	beatOut := e.detector.Step(&e.bins, dt)

	energy := energySum / float64(BinCount)
	subBass := subBassSum / 2.0
	bass := bassSum / 2.0
	lowMid := lowMidSum / 4.0
	mid := midSum / 11.0
	highMid := highMidSum / 28.0
	presence := presenceSum / 47.0
	brilliance := brillianceSum / 93.0
	air := airSum / 186.0

	oldBass := (subBassSum + bassSum + lowMidSum) / 8.0
	oldMid := (midSum + highMidSum) / 39.0
	oldTreble := (presenceSum + brillianceSum + airSum) / 326.0

	var warmth, brightness float64
	if energySum > 0 {
		warmth = (subBassSum + bassSum + lowMidSum + midSum) / energySum
		brightness = (presenceSum + brillianceSum + airSum) / energySum
	}
	sharpness := max(0, brightness-e.prevBr) * 10.0
	e.prevBr = brightness
	smoothness := max(0, 1.0-(jumpVolSum/float64(BinCount))*2.0)

	activeThresh := energy * 1.5
	activeBands := 0
	for _, b := range [8]float64{subBass, bass, lowMid, mid, highMid, presence, brilliance, air} {
		if b > activeThresh {
			activeBands++
		}
	}
	density := float64(activeBands) / 8.0
	var centroid float64
	if centroidDen > 0 {
		centroid = centroidNum / centroidDen
	}

	alpha := 0.08
	if playing && energySum > 0 {
		alpha = 0.15
	} else if !playing {
		alpha = 0.05
	}
	// Scale smoothing smoothly with dt relative to 60Hz.
	k := 1.0 - math.Pow(1.0-alpha, dt*60.0)

	e.smoothed.OldBass += (oldBass - e.smoothed.OldBass) * k
	e.smoothed.OldMid += (oldMid - e.smoothed.OldMid) * k
	e.smoothed.Treble += (oldTreble - e.smoothed.Treble) * k
	e.smoothed.Energy += (energy - e.smoothed.Energy) * k

	e.smoothed.SubBass += (subBass - e.smoothed.SubBass) * k
	e.smoothed.Bass += (bass - e.smoothed.Bass) * k
	e.smoothed.LowMid += (lowMid - e.smoothed.LowMid) * k
	e.smoothed.Mid += (mid - e.smoothed.Mid) * k
	e.smoothed.HighMid += (highMid - e.smoothed.HighMid) * k
	e.smoothed.Presence += (presence - e.smoothed.Presence) * k
	e.smoothed.Brilliance += (brilliance - e.smoothed.Brilliance) * k
	e.smoothed.Air += (air - e.smoothed.Air) * k

	e.smoothed.Warmth += (warmth - e.smoothed.Warmth) * k
	e.smoothed.Brightness += (brightness - e.smoothed.Brightness) * k
	e.smoothed.Sharpness += (sharpness - e.smoothed.Sharpness) * k
	e.smoothed.Smoothness += (smoothness - e.smoothed.Smoothness) * k
	e.smoothed.Density += (density - e.smoothed.Density) * k
	e.smoothed.SpectralCentroid += (centroid - e.smoothed.SpectralCentroid) * k

	e.smoothed.KickLevel = beatOut.KickLevel
	e.smoothed.KickFlux = beatOut.KickFlux
	e.smoothed.KickThreshold = beatOut.KickThreshold
	e.smoothed.KickOnset = beatOut.KickOnset
	e.smoothed.KickEnvelope = beatOut.KickEnvelope
	e.smoothed.KickConfidence = beatOut.KickConfidence

	snap := e.smoothed
	cb := e.OnTrigger
	e.mu.Unlock()

	if cb != nil {
		for _, ev := range events {
			cb(ev)
		}
	}
	return snap
}

func (e *Engine) trackAutoPulse() {
	if !e.pulseTrigger.AutoTrack {
		return
	}
	var pf pulseFrame
	pf.t = e.elapsed
	copy(pf.bins[:], e.bins[:30])
	e.pulseFrames = append(e.pulseFrames, pf)
	for len(e.pulseFrames) > 0 && e.elapsed-e.pulseFrames[0].t > 3.0 {
		e.pulseFrames = e.pulseFrames[1:]
	}
	if e.elapsed-e.lastAutoTrack > 1.0 {
		e.lastAutoTrack = e.elapsed
		e.evaluateAutoPulse()
	}
}

func (e *Engine) evaluateAutoPulse() {
	frames := e.pulseFrames
	if len(frames) < 30 {
		return
	}
	type binScore struct {
		bin     int
		maxDiff float64
	}
	scores := make([]binScore, 30)
	for b := range 30 {
		scores[b].bin = b
	}
	for f := 1; f < len(frames); f++ {
		for b := range 30 {
			val := float64(frames[f].bins[b]) / 255.0
			prev := float64(frames[f-1].bins[b]) / 255.0
			if diff := val - prev; diff > 0.01 && diff > scores[b].maxDiff {
				scores[b].maxDiff = diff
			}
		}
	}
	sort.Slice(scores, func(i, j int) bool { return scores[i].maxDiff > scores[j].maxDiff })
	if scores[0].maxDiff < 0.15 {
		return
	}
	start := min(scores[0].bin, scores[1].bin)
	end := max(scores[0].bin, scores[1].bin)
	e.pulseTrigger.BandStart = start
	e.pulseTrigger.BandEnd = end
	e.pulseTrigger.Sensitivity = 0.85
}

func evalTrigger(cfg *TriggerConfig, fluxScore float64) (TriggerEvent, bool) {
	if !cfg.Enabled {
		return TriggerEvent{}, false
	}
	cfg.smoothedFlux += (fluxScore - cfg.smoothedFlux) * 0.4
	cfg.fluxHistory[cfg.fluxHistIdx] = cfg.smoothedFlux
	cfg.fluxHistIdx = (cfg.fluxHistIdx + 1) % len(cfg.fluxHistory)

	var avg, variance float64
	for _, v := range cfg.fluxHistory {
		avg += v
	}
	avg /= float64(len(cfg.fluxHistory))
	for _, v := range cfg.fluxHistory {
		d := v - avg
		variance += d * d
	}
	stdDev := math.Sqrt(variance / float64(len(cfg.fluxHistory)))
	threshMult := max(0.1, 5.0-cfg.Sensitivity*4.0)
	adaptiveThresh := max(0.01, avg+stdDev*threshMult)

	isPeak := cfg.prevFlux > adaptiveThresh && cfg.prevFlux >= cfg.smoothedFlux
	var ev TriggerEvent
	var fired bool
	if cfg.beatHold > 0 {
		cfg.beatHold--
	} else if isPeak && cfg.prevFlux-cfg.smoothedFlux > 0.0001 {
		strength := float32(cfg.prevFlux * 30.0 * cfg.PulseStrength)
		if cfg.Action == "Snare" {
			strength = float32(min(doubleMax(strength*3.0), 3.0))
			ev = TriggerEvent{Action: "Snare", Strength: strength, IsWhite: true}
		} else if cfg.Action == "Meteor" {
			ev = TriggerEvent{Action: "Meteor", Strength: strength}
		} else {
			strength = float32(min(doubleMax(strength*2.0), 3.0))
			ev = TriggerEvent{Action: "Pulse", Strength: strength}
		}
		fired = true
		cfg.beatHold = cfg.Cooldown
	}
	cfg.prevFlux = cfg.smoothedFlux
	return ev, fired
}

func doubleMax(v float32) float64 {
	return float64(v)
}
