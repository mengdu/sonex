package audio

import (
	"math"
)

// BeatWindow defines a competing low-frequency bin window for kick isolation.
type BeatWindow struct {
	Name  string
	Start int
	End   int
}

var BeatWindows = [4]BeatWindow{
	{Name: "Deep", Start: 0, End: 2},
	{Name: "Classic", Start: 1, End: 4},
	{Name: "Punch", Start: 2, End: 6},
	{Name: "Wide", Start: 0, End: 7},
}

const (
	fluxHistorySize       = 90
	windowScoreDecay      = 0.965
	fluxSmoothing         = 0.35
	beatCooldownSeconds   = 0.12
	noiseFloorAttackRate  = 1.15
	noiseFloorReleaseRate = 0.35
	kickLevelGate         = 0.025
	kickBreathGain        = 0.18
	kickMaxBreath         = 0.11
	onsetMinImpulse       = 0.48
	onsetGain             = 0.95
	envelopeAttackRate    = 42.0
	envelopeReleaseRate   = 11.5

	maxKickDeform    = 0.75
	maxShaderSubBass = 1.2
	maxShaderBass    = 1.15
	kickSubBassGain  = 1.28
	kickBassGain     = 1.15
	baseSubBassGain  = 0.22
	baseBassGain     = 0.20
)

type KickEnvelope struct {
	NoiseFloor   float64
	KickLevel    float64
	KickOnset    float64
	KickEnvelope float64
}

func (k *KickEnvelope) Step(rawKickLevel float64, onset bool, dt float64) {
	safeRaw := clamp01(rawKickLevel)
	floorRate := noiseFloorReleaseRate
	if safeRaw > k.NoiseFloor {
		floorRate = noiseFloorAttackRate
	}
	k.NoiseFloor += (safeRaw - k.NoiseFloor) * blendForRate(floorRate, dt)
	k.KickLevel = clamp01(safeRaw - k.NoiseFloor - kickLevelGate)
	breathTarget := min(kickMaxBreath, k.KickLevel*kickBreathGain)
	var onsetTarget float64
	if onset {
		onsetTarget = max(onsetMinImpulse, k.KickLevel*onsetGain)
	}
	targetEnv := max(breathTarget, onsetTarget)
	envRate := envelopeReleaseRate
	if targetEnv > k.KickEnvelope {
		envRate = envelopeAttackRate
	}
	nextEnv := k.KickEnvelope + (targetEnv-k.KickEnvelope)*blendForRate(envRate, dt)
	k.KickEnvelope = clamp01(max(breathTarget, nextEnv))
	if onset {
		k.KickOnset = 1
	} else {
		k.KickOnset = 0
	}
}

type BeatDetector struct {
	Sensitivity         float64 // 0..100
	ActiveWindowIndex   int
	WindowScores        [4]float64
	PreviousWindowLevel [4]float64
	FluxHistory         [fluxHistorySize]float64
	FluxHistoryIndex    int
	SmoothedFlux        float64
	PreviousFlux        float64
	CooldownRemaining   float64
	Envelope            KickEnvelope
}

type BeatOutput struct {
	KickLevel      float64
	KickFlux       float64
	KickThreshold  float64
	KickOnset      float64
	KickEnvelope   float64
	KickConfidence float64
	ActiveWindow   BeatWindow
}

func NewBeatDetector() *BeatDetector {
	return &BeatDetector{
		Sensitivity:       100,
		ActiveWindowIndex: 1,
	}
}

type beatParams struct {
	stdDevGain float64
	floor      float64
	minFlux    float64
}

func deriveBeatParams(sensitivity float64) beatParams {
	s := clampRange(sensitivity, 0, 100)
	var lower, upper float64
	if s <= 50 {
		lower = s / 50.0
	} else {
		lower = 1
		upper = (s - 50.0) / 50.0
	}
	midStd := lerp(2.6, 1.8, lower)
	midFloor := lerp(0.05, 0.028, lower)
	midMin := lerp(0.07, 0.045, lower)
	return beatParams{
		stdDevGain: lerp(midStd, 1.1, upper),
		floor:      lerp(midFloor, 0.016, upper),
		minFlux:    lerp(midMin, 0.025, upper),
	}
}

func readWindowLevel(bins *[BinCount]uint8, w BeatWindow) float64 {
	var weighted, weightTotal float64
	center := float64(w.Start+w.End) / 2.0
	halfWidth := max(1.0, float64(w.End-w.Start+1)/2.0)
	for bin := w.Start; bin <= w.End && bin < BinCount; bin++ {
		dist := math.Abs(float64(bin) - center)
		weight := 0.35 + 0.65*(1.0-min(1.0, dist/halfWidth))
		weighted += (float64(bins[bin]) / 255.0) * weight
		weightTotal += weight
	}
	if weightTotal <= 0 {
		return 0
	}
	return weighted / weightTotal
}

func (b *BeatDetector) Step(bins *[BinCount]uint8, dt float64) BeatOutput {
	if dt < 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
		dt = 0
	}
	params := deriveBeatParams(b.Sensitivity)
	var levels [4]float64
	for i, w := range BeatWindows {
		levels[i] = readWindowLevel(bins, w)
		flux := max(0, levels[i]-b.PreviousWindowLevel[i])
		width := float64(w.End - w.Start + 1)
		focusBonus := 1.0 / math.Sqrt(width)
		b.WindowScores[i] = b.WindowScores[i]*windowScoreDecay + flux*focusBonus
	}

	for i := range b.WindowScores {
		if b.WindowScores[i] > b.WindowScores[b.ActiveWindowIndex]*1.03 {
			b.ActiveWindowIndex = i
		}
	}

	rawFlux := max(0, levels[b.ActiveWindowIndex]-b.PreviousWindowLevel[b.ActiveWindowIndex])
	b.SmoothedFlux += (rawFlux - b.SmoothedFlux) * fluxSmoothing

	var sum, variance float64
	for _, v := range b.FluxHistory {
		sum += v
	}
	avg := sum / float64(len(b.FluxHistory))
	for _, v := range b.FluxHistory {
		d := v - avg
		variance += d * d
	}
	stdDev := math.Sqrt(variance / float64(len(b.FluxHistory)))
	threshold := max(params.floor, avg+stdDev*params.stdDevGain)

	b.CooldownRemaining = max(0, b.CooldownRemaining-dt)
	isPeak := b.PreviousFlux > threshold && b.PreviousFlux >= b.SmoothedFlux && b.PreviousFlux >= params.minFlux
	onset := b.CooldownRemaining <= 0 && isPeak
	displayedFlux := b.SmoothedFlux
	if onset {
		displayedFlux = b.PreviousFlux
		b.CooldownRemaining = beatCooldownSeconds
	}

	b.FluxHistory[b.FluxHistoryIndex] = b.SmoothedFlux
	b.FluxHistoryIndex = (b.FluxHistoryIndex + 1) % len(b.FluxHistory)
	b.PreviousFlux = b.SmoothedFlux
	b.PreviousWindowLevel = levels

	stepDt := dt
	if stepDt <= 0 {
		stepDt = 1.0 / 60.0
	}
	b.Envelope.Step(levels[b.ActiveWindowIndex], onset, stepDt)
	confidence := clamp01(displayedFlux / max(0.001, threshold*2.2))

	return BeatOutput{
		KickLevel:      b.Envelope.KickLevel,
		KickFlux:       displayedFlux,
		KickThreshold:  threshold,
		KickOnset:      b.Envelope.KickOnset,
		KickEnvelope:   b.Envelope.KickEnvelope,
		KickConfidence: confidence,
		ActiveWindow:   BeatWindows[b.ActiveWindowIndex],
	}
}

// ApplyGroundEQBandValue scales a [0..1] band energy by an EQ slider [0..100].
func ApplyGroundEQBandValue(value float64, eq float64) float64 {
	return applyBandWithMax(value, eq, 1.0)
}

func applyBandWithMax(value, eq, maxOut float64) float64 {
	delta := (clampRange(eq, 0, 100) - 50.0) / 50.0
	if delta >= 0 {
		return clampRange(value*(1+delta*1.8), 0, maxOut)
	}
	dullness := math.Abs(delta)
	return clampRange(max(0, value-dullness*0.35)*(1-dullness*0.35), 0, maxOut)
}

// DeriveKickFollowLowBands computes kick-driven SubBass and Bass values matching terrainResponse.ts.
func DeriveKickFollowLowBands(kickEnvelope, subBassEnergy, bassEnergy float64, bands [8]float64, enabled [8]bool) (subBass, bass float64) {
	safeKick := clampRange(kickEnvelope, 0, maxKickDeform)
	normKick := safeKick / maxKickDeform
	subIn := clamp01(subBassEnergy)*baseSubBassGain + normKick*kickSubBassGain
	bassIn := clamp01(bassEnergy)*baseBassGain + normKick*kickBassGain
	if enabled[0] {
		subBass = applyBandWithMax(subIn, bands[0], maxShaderSubBass)
	}
	if enabled[1] {
		bass = applyBandWithMax(bassIn, bands[1], maxShaderBass)
	}
	return subBass, bass
}

func blendForRate(rate, dt float64) float64 {
	if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
		return 0
	}
	return clamp01(1 - math.Exp(-rate*dt))
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return clampRange(v, 0, 1)
}

func clampRange(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}
