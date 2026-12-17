package visualizer

import (
	_ "embed"
	"math"
	"sonex/internal/audio"
	"sonex/internal/config"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

var (
	//go:embed shaders/field.kage
	fieldSource string
	//go:embed shaders/terrain.kage
	terrainSource string
	//go:embed shaders/blocks.kage
	blocksSource string
	//go:embed shaders/blur.kage
	blurSource string
	//go:embed shaders/post.kage
	postSource string
	//go:embed shaders/karaoke.kage
	karaokeSource string

	fieldShader   = shader.MustCompile(fieldSource)
	terrainShader = shader.MustCompile(terrainSource)
	blocksShader  = shader.MustCompile(blocksSource)
	blurShader    = shader.MustCompile(blurSource)
	postShader    = shader.MustCompile(postSource)
	karaokeShader = shader.MustCompile(karaokeSource)
)

const (
	terrainBaseSize = float32(168.0)
	maxElevation    = float32(32.0)

	minQuality  = 0.50
	qualityStep = 0.125
	slowFrame   = 1.0 / 50.0
	fastFrame   = 1.0 / 90.0
)

type fieldUniforms struct {
	vals          *shader.Values
	time          shader.Uniform
	gridSize      shader.Uniform
	terrainSize   shader.Uniform
	maxElev       shader.Uniform
	subBass       shader.Uniform
	bass          shader.Uniform
	lowMid        shader.Uniform
	mid           shader.Uniform
	highMid       shader.Uniform
	smoothness    shader.Uniform
	density       shader.Uniform
	energy        shader.Uniform
	amplitude     shader.Uniform
	ripplePosTime shader.Uniform
	rippleMeta    shader.Uniform
}

type terrainUniforms struct {
	vals           *shader.Values
	time           shader.Uniform
	gridSize       shader.Uniform
	terrainSize    shader.Uniform
	maxElev        shader.Uniform
	maxActiveH     shader.Uniform
	platterCos     shader.Uniform
	platterSin     shader.Uniform
	eye            shader.Uniform
	right          shader.Uniform
	up             shader.Uniform
	forward        shader.Uniform
	focal          shader.Uniform
	presence       shader.Uniform
	brilliance     shader.Uniform
	air            shader.Uniform
	warmth         shader.Uniform
	brightness     shader.Uniform
	sharpness      shader.Uniform
	baseColor1     shader.Uniform
	baseColor2     shader.Uniform
	fogColor       shader.Uniform
	coolCore       shader.Uniform
	coolEdge       shader.Uniform
	warmCore       shader.Uniform
	warmEdge       shader.Uniform
	rippleColor    shader.Uniform
	glowIntensity  shader.Uniform
	dispersion     shader.Uniform
	dispersionZone shader.Uniform
	topBlurZone    shader.Uniform
	bottomBlurZone shader.Uniform
	hasCover       shader.Uniform
	coverPulse     shader.Uniform
	ripplePosTime  shader.Uniform
	rippleMeta     shader.Uniform
}

type blocksUniforms struct {
	vals          *shader.Values
	time          shader.Uniform
	sceneSize     shader.Uniform
	eye           shader.Uniform
	right         shader.Uniform
	up            shader.Uniform
	forward       shader.Uniform
	focal         shader.Uniform
	presence      shader.Uniform
	brilliance    shader.Uniform
	air           shader.Uniform
	warmth        shader.Uniform
	brightness    shader.Uniform
	sharpness     shader.Uniform
	baseColor1    shader.Uniform
	baseColor2    shader.Uniform
	fogColor      shader.Uniform
	coolCore      shader.Uniform
	coolEdge      shader.Uniform
	warmCore      shader.Uniform
	warmEdge      shader.Uniform
	rippleColor   shader.Uniform
	glowIntensity shader.Uniform
}

type blurUniforms struct {
	vals *shader.Values
	dir  shader.Uniform
}

type postUniforms struct {
	vals           *shader.Values
	time           shader.Uniform
	opticalEnabled shader.Uniform
	topZone        shader.Uniform
	bottomZone     shader.Uniform
	topBlurAmt     shader.Uniform
	bottomBlurAmt  shader.Uniform
	edgeSoftness   shader.Uniform
	vignette       shader.Uniform
	grain          shader.Uniform
}

type karaokeUniforms struct {
	vals        *shader.Values
	progress    shader.Uniform
	baseColor   shader.Uniform
	activeColor shader.Uniform
}

// Renderer drives the multi-pass GPU topography pipeline.
type Renderer struct {
	Camera       *Camera
	Entities     *Entities
	CurrentTheme ThemeColors
	TargetTheme  ThemeColors
	CoverBitmap  *ui.Bitmap
	CoverPalette *ExtractedAlbumPalette

	PlatterAngle float32
	Elapsed      float32
	SmoothedEQ   [8]float64
	LastAudio    audio.AudioData

	fieldCanvas *ui.Canvas
	sceneCanvas *ui.Canvas
	blurHCanvas *ui.Canvas
	blurCanvas  *ui.Canvas

	quality   float64
	frameTime float64
	slowAccum float64
	fastAccum float64

	fu fieldUniforms
	tu terrainUniforms
	bu blocksUniforms
	lu blurUniforms
	pu postUniforms
	ku karaokeUniforms

	ripPosBuf  [MaxRipples * 4]float32
	ripMetaBuf [MaxRipples * 4]float32

	smoothDispersion float32
	smoothDispZone   float32
	smoothTopZone    float32
	smoothBotZone    float32
}

func NewRenderer(cfg *config.Config) *Renderer {
	theme := ThemeByID(cfg.Theme.ActiveID)
	r := &Renderer{
		Camera:           NewCamera(cfg.Camera, cfg.Optical.FOV),
		Entities:         NewEntities(cfg.GroundEQ.FloatingBlockCount),
		CurrentTheme:     theme,
		TargetTheme:      theme,
		quality:          1.0,
		frameTime:        1.0 / 60.0,
		smoothDispersion: float32(cfg.Optical.Dispersion / 100.0),
		smoothDispZone:   float32(cfg.Optical.DispersionZone / 100.0),
		smoothTopZone:    float32(cfg.Optical.TopSize / 100.0),
		smoothBotZone:    float32(cfg.Optical.BottomSize / 100.0),
	}

	r.fu = fieldUniforms{
		vals:          fieldShader.NewValues(),
		time:          fieldShader.Uniform("Time"),
		gridSize:      fieldShader.Uniform("GridSize"),
		terrainSize:   fieldShader.Uniform("TerrainSize"),
		maxElev:       fieldShader.Uniform("MaxElev"),
		subBass:       fieldShader.Uniform("SubBass"),
		bass:          fieldShader.Uniform("Bass"),
		lowMid:        fieldShader.Uniform("LowMid"),
		mid:           fieldShader.Uniform("Mid"),
		highMid:       fieldShader.Uniform("HighMid"),
		smoothness:    fieldShader.Uniform("Smoothness"),
		density:       fieldShader.Uniform("Density"),
		energy:        fieldShader.Uniform("Energy"),
		amplitude:     fieldShader.Uniform("Amplitude"),
		ripplePosTime: fieldShader.Uniform("RipplePosTime"),
		rippleMeta:    fieldShader.Uniform("RippleMeta"),
	}

	r.tu = terrainUniforms{
		vals:           terrainShader.NewValues(),
		time:           terrainShader.Uniform("Time"),
		gridSize:       terrainShader.Uniform("GridSize"),
		terrainSize:    terrainShader.Uniform("TerrainSize"),
		maxElev:        terrainShader.Uniform("MaxElev"),
		maxActiveH:     terrainShader.Uniform("MaxActiveH"),
		platterCos:     terrainShader.Uniform("PlatterCos"),
		platterSin:     terrainShader.Uniform("PlatterSin"),
		eye:            terrainShader.Uniform("Eye"),
		right:          terrainShader.Uniform("Right"),
		up:             terrainShader.Uniform("Up"),
		forward:        terrainShader.Uniform("Forward"),
		focal:          terrainShader.Uniform("Focal"),
		presence:       terrainShader.Uniform("Presence"),
		brilliance:     terrainShader.Uniform("Brilliance"),
		air:            terrainShader.Uniform("Air"),
		warmth:         terrainShader.Uniform("Warmth"),
		brightness:     terrainShader.Uniform("Brightness"),
		sharpness:      terrainShader.Uniform("Sharpness"),
		baseColor1:     terrainShader.Uniform("BaseColor1"),
		baseColor2:     terrainShader.Uniform("BaseColor2"),
		fogColor:       terrainShader.Uniform("FogColor"),
		coolCore:       terrainShader.Uniform("CoolCore"),
		coolEdge:       terrainShader.Uniform("CoolEdge"),
		warmCore:       terrainShader.Uniform("WarmCore"),
		warmEdge:       terrainShader.Uniform("WarmEdge"),
		rippleColor:    terrainShader.Uniform("RippleColor"),
		glowIntensity:  terrainShader.Uniform("GlowIntensity"),
		dispersion:     terrainShader.Uniform("Dispersion"),
		dispersionZone: terrainShader.Uniform("DispersionZone"),
		topBlurZone:    terrainShader.Uniform("TopBlurZone"),
		bottomBlurZone: terrainShader.Uniform("BottomBlurZone"),
		hasCover:       terrainShader.Uniform("HasCover"),
		coverPulse:     terrainShader.Uniform("CoverPulse"),
		ripplePosTime:  terrainShader.Uniform("RipplePosTime"),
		rippleMeta:     terrainShader.Uniform("RippleMeta"),
	}

	r.bu = blocksUniforms{
		vals:          blocksShader.NewValues(),
		time:          blocksShader.Uniform("Time"),
		sceneSize:     blocksShader.Uniform("SceneSize"),
		eye:           blocksShader.Uniform("Eye"),
		right:         blocksShader.Uniform("Right"),
		up:            blocksShader.Uniform("Up"),
		forward:       blocksShader.Uniform("Forward"),
		focal:         blocksShader.Uniform("Focal"),
		presence:      blocksShader.Uniform("Presence"),
		brilliance:    blocksShader.Uniform("Brilliance"),
		air:           blocksShader.Uniform("Air"),
		warmth:        blocksShader.Uniform("Warmth"),
		brightness:    blocksShader.Uniform("Brightness"),
		sharpness:     blocksShader.Uniform("Sharpness"),
		baseColor1:    blocksShader.Uniform("BaseColor1"),
		baseColor2:    blocksShader.Uniform("BaseColor2"),
		fogColor:      blocksShader.Uniform("FogColor"),
		coolCore:      blocksShader.Uniform("CoolCore"),
		coolEdge:      blocksShader.Uniform("CoolEdge"),
		warmCore:      blocksShader.Uniform("WarmCore"),
		warmEdge:      blocksShader.Uniform("WarmEdge"),
		rippleColor:   blocksShader.Uniform("RippleColor"),
		glowIntensity: blocksShader.Uniform("GlowIntensity"),
	}

	r.lu = blurUniforms{
		vals: blurShader.NewValues(),
		dir:  blurShader.Uniform("Dir"),
	}

	r.pu = postUniforms{
		vals:           postShader.NewValues(),
		time:           postShader.Uniform("Time"),
		opticalEnabled: postShader.Uniform("OpticalEnabled"),
		topZone:        postShader.Uniform("TopZone"),
		bottomZone:     postShader.Uniform("BottomZone"),
		topBlurAmt:     postShader.Uniform("TopBlurAmt"),
		bottomBlurAmt:  postShader.Uniform("BottomBlurAmt"),
		edgeSoftness:   postShader.Uniform("EdgeSoftness"),
		vignette:       postShader.Uniform("Vignette"),
		grain:          postShader.Uniform("Grain"),
	}

	r.ku = karaokeUniforms{
		vals:        karaokeShader.NewValues(),
		progress:    karaokeShader.Uniform("Progress"),
		baseColor:   karaokeShader.Uniform("BaseColor"),
		activeColor: karaokeShader.Uniform("ActiveColor"),
	}

	return r
}

// Quality returns current dynamic resolution scale in [0.5, 1.0].
func (r *Renderer) Quality() float64 { return r.quality }

// Step advances simulation by dt seconds using the latest AudioData and Config.
func (r *Renderer) Step(dt float64, data audio.AudioData, cfg *config.Config, reduceMotion bool) {
	if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
		dt = 1.0 / 60.0
	}
	if dt > 0.1 {
		dt = 0.1
	}

	r.LastAudio = data
	if !reduceMotion {
		r.Elapsed += float32(dt)
		r.PlatterAngle += float32(cfg.GroundEQ.RotationSpeed * dt)
	}
	r.Camera.FOV = cfg.Optical.FOV
	r.Camera.Step(dt)

	if cfg.Theme.AdaptiveAlbum && r.CoverPalette != nil {
		r.TargetTheme = BuildDayNightAlbumTheme(cfg.Theme.DayNight, r.CoverPalette)
	} else {
		r.TargetTheme = ThemeByID(cfg.Theme.ActiveID)
	}
	lerpAlpha := float32(min(1.0, max(0.0, 3.0*dt)))
	LerpTheme(&r.CurrentTheme, r.TargetTheme, lerpAlpha)

	optDisp := float32(0)
	optTop := float32(0)
	optBot := float32(0)
	if cfg.Optical.Enabled {
		optDisp = float32(cfg.Optical.Dispersion / 100.0)
		optTop = float32(cfg.Optical.TopSize / 100.0)
		optBot = float32(cfg.Optical.BottomSize / 100.0)
	}
	optZone := float32(cfg.Optical.DispersionZone / 100.0)
	r.smoothDispersion += (optDisp - r.smoothDispersion) * lerpAlpha
	r.smoothDispZone += (optZone - r.smoothDispZone) * lerpAlpha
	r.smoothTopZone += (optTop - r.smoothTopZone) * lerpAlpha
	r.smoothBotZone += (optBot - r.smoothBotZone) * lerpAlpha

	motionSpeed := max(0.0, min(100.0, cfg.GroundEQ.MotionSpeed))
	respRate := 2.2 + (60.0-2.2)*(motionSpeed/100.0)
	respBlend := 1.0 - math.Exp(-respRate*dt)

	subIn, bassIn := audio.DeriveKickFollowLowBands(
		data.KickEnvelope,
		data.SubBass,
		data.Bass,
		cfg.GroundEQ.Bands,
		cfg.GroundEQ.EnabledBands,
	)
	rawBands := [8]float64{
		subIn,
		bassIn,
		audio.ApplyGroundEQBandValue(data.LowMid, cfg.GroundEQ.Bands[2]),
		audio.ApplyGroundEQBandValue(data.Mid, cfg.GroundEQ.Bands[3]),
		audio.ApplyGroundEQBandValue(data.HighMid, cfg.GroundEQ.Bands[4]),
		audio.ApplyGroundEQBandValue(data.Presence, cfg.GroundEQ.Bands[5]),
		audio.ApplyGroundEQBandValue(data.Brilliance, cfg.GroundEQ.Bands[6]),
		audio.ApplyGroundEQBandValue(data.Air, cfg.GroundEQ.Bands[7]),
	}
	for i := range 8 {
		target := 0.0
		if cfg.GroundEQ.EnabledBands[i] {
			target = rawBands[i]
		}
		r.SmoothedEQ[i] += (target - r.SmoothedEQ[i]) * respBlend
	}

	r.Entities.Step(float32(dt), r.Elapsed, float32(data.KickEnvelope), cfg.GroundEQ)

	// Adaptive resolution controller matching examples/blackhole.
	r.frameTime += (dt - r.frameTime) * 0.1
	if r.frameTime > slowFrame {
		r.slowAccum += dt
	} else {
		r.slowAccum = 0
	}
	if r.frameTime < fastFrame {
		r.fastAccum += dt
	} else {
		r.fastAccum = 0
	}
	switch {
	case r.slowAccum > 0.5 && r.quality > minQuality:
		r.quality = max(minQuality, r.quality-qualityStep)
		r.slowAccum, r.frameTime = 0, fastFrame
	case r.fastAccum > 3.0 && r.quality < 1.0:
		r.quality = min(1.0, r.quality+qualityStep)
		r.fastAccum = 0
	}
}

func sizedCanvas(cv *ui.Canvas, w, h int) *ui.Canvas {
	w = max(1, w)
	h = max(1, h)
	if cv != nil {
		cw, ch := cv.Size()
		if cw == w && ch == h {
			return cv
		}
	}
	return ui.NewCanvas(w, h)
}

// Draw renders the full 3D topography pipeline on GPU or a fast 2D silhouette when software-rendered.
func (r *Renderer) Draw(p *ui.Painter, bounds ui.Rect, cfg *config.Config) {
	if bounds.W <= 0 || bounds.H <= 0 {
		return
	}
	if !p.Accelerated() {
		r.drawSoftwareFallback(p, bounds)
		return
	}

	gridSize := cfg.GroundEQ.GridSize()
	r.fieldCanvas = sizedCanvas(r.fieldCanvas, gridSize, gridSize)

	scale := float64(p.Scale())
	sw := max(1, int(math.Round(float64(bounds.W)*scale*r.quality)))
	sh := max(1, int(math.Round(float64(bounds.H)*scale*r.quality)))
	r.sceneCanvas = sizedCanvas(r.sceneCanvas, sw, sh)

	needBlur := cfg.Optical.Enabled && (cfg.Optical.TopBlur > 0.1 || cfg.Optical.BottomBlur > 0.1)
	if needBlur {
		bw := max(1, sw/4)
		bh := max(1, sh/4)
		r.blurHCanvas = sizedCanvas(r.blurHCanvas, bw, bh)
		r.blurCanvas = sizedCanvas(r.blurCanvas, bw, bh)
	}

	// Pack ripple uniforms.
	var maxRippleLift float32
	for i := range MaxRipples {
		rip := r.Entities.Ripples[i]
		r.ripPosBuf[i*4+0] = rip.X
		r.ripPosBuf[i*4+1] = rip.Z
		r.ripPosBuf[i*4+2] = rip.StartTime
		r.ripPosBuf[i*4+3] = rip.Strength
		var activeF, whiteF float32
		if rip.Active {
			activeF = 1
			if rip.White {
				whiteF = 1
			}
			age := max(float32(0), r.Elapsed-rip.StartTime)
			speed := float32(15.0)
			fadeDist := float32(15.0)
			elevScale := float32(4.0)
			if rip.White {
				speed = 20.0
				fadeDist = 8.0
				elevScale = 1.0
			}
			fade := float32(math.Exp(float64(-age * speed / fadeDist)))
			maxRippleLift += rip.Strength * fade * elevScale
		}
		r.ripMetaBuf[i*4+0] = activeF
		r.ripMetaBuf[i*4+1] = whiteF
		r.ripMetaBuf[i*4+2] = 0
		r.ripMetaBuf[i*4+3] = 0
	}

	amp := cfg.GroundEQ.Amplitude
	var ampMult float64
	if amp <= 50 {
		ampMult = amp / 50.0
	} else {
		t := (amp - 50.0) / 50.0
		ampMult = 1.0 + t*t*14.0
	}
	var eqSum float64
	for _, b := range cfg.GroundEQ.Bands {
		eqSum += b
	}
	eqEnergy := max(0.0, min(1.0, r.LastAudio.Energy*(0.25+(eqSum/8.0/50.0)*0.75)))

	subB := float32(r.SmoothedEQ[0])
	bass := float32(r.SmoothedEQ[1])
	lowM := float32(r.SmoothedEQ[2])
	mid := float32(r.SmoothedEQ[3])
	highM := float32(r.SmoothedEQ[4])
	pres := float32(r.SmoothedEQ[5])
	bril := float32(r.SmoothedEQ[6])
	air := float32(r.SmoothedEQ[7])

	lowSum := subB + bass + lowM + mid
	highSum := pres + bril + air
	denom := max(float32(0.001), lowSum+highSum)
	warmth := min(float32(1), max(float32(0), lowSum/denom))
	brightness := min(float32(1), max(float32(0), highSum/denom))

	// Tight dynamic bounding box top for DDA acceleration.
	estElev := 0.85 + (subB*5.0+bass*4.0+lowM*2.5+mid*3.0+highM*2.5+float32(eqEnergy)*5.0)*float32(ampMult) + maxRippleLift
	maxActiveH := 1.15 + min(maxElevation, max(0.5, estElev))

	// Pass 1: Precompute heightfield into gridSize×gridSize canvas.
	r.fu.vals.
		Float(r.fu.time, r.Elapsed).
		Float(r.fu.gridSize, float32(gridSize)).
		Float(r.fu.terrainSize, terrainBaseSize).
		Float(r.fu.maxElev, maxElevation).
		Float(r.fu.subBass, subB).
		Float(r.fu.bass, bass).
		Float(r.fu.lowMid, lowM).
		Float(r.fu.mid, mid).
		Float(r.fu.highMid, highM).
		Float(r.fu.smoothness, float32(r.LastAudio.Smoothness)).
		Float(r.fu.density, float32(r.LastAudio.Density)).
		Float(r.fu.energy, float32(eqEnergy)).
		Float(r.fu.amplitude, float32(ampMult)).
		Floats(r.fu.ripplePosTime, r.ripPosBuf[:]...).
		Floats(r.fu.rippleMeta, r.ripMetaBuf[:]...)

	r.fieldCanvas.Draw(p, func(cp *ui.Painter) {
		fieldShader.Draw(cp, ui.Rect{W: float32(gridSize), H: float32(gridSize)}, shader.Options{Values: r.fu.vals})
	})

	// Pass 2: 2D Grid DDA Terrain + Ghostly Cover + Instanced Floating Blocks / Meteors / Particles.
	eye, right, up, forward, focal := r.Camera.Axes()
	cosP := float32(math.Cos(float64(r.PlatterAngle)))
	sinP := float32(math.Sin(float64(r.PlatterAngle)))
	th := r.CurrentTheme

	hasCover := float32(0)
	if r.CoverBitmap != nil {
		hasCover = 1
	}

	r.tu.vals.
		Float(r.tu.time, r.Elapsed).
		Float(r.tu.gridSize, float32(gridSize)).
		Float(r.tu.terrainSize, terrainBaseSize).
		Float(r.tu.maxElev, maxElevation).
		Float(r.tu.maxActiveH, maxActiveH).
		Float(r.tu.platterCos, cosP).
		Float(r.tu.platterSin, sinP).
		Vec3(r.tu.eye, eye[0], eye[1], eye[2]).
		Vec3(r.tu.right, right[0], right[1], right[2]).
		Vec3(r.tu.up, up[0], up[1], up[2]).
		Vec3(r.tu.forward, forward[0], forward[1], forward[2]).
		Float(r.tu.focal, focal).
		Float(r.tu.presence, pres).
		Float(r.tu.brilliance, bril).
		Float(r.tu.air, air).
		Float(r.tu.warmth, warmth).
		Float(r.tu.brightness, brightness).
		Float(r.tu.sharpness, float32(r.LastAudio.Sharpness)).
		Vec3(r.tu.baseColor1, th.BaseColor1[0], th.BaseColor1[1], th.BaseColor1[2]).
		Vec3(r.tu.baseColor2, th.BaseColor2[0], th.BaseColor2[1], th.BaseColor2[2]).
		Vec3(r.tu.fogColor, th.FogColor[0], th.FogColor[1], th.FogColor[2]).
		Vec3(r.tu.coolCore, th.CoolCore[0], th.CoolCore[1], th.CoolCore[2]).
		Vec3(r.tu.coolEdge, th.CoolEdge[0], th.CoolEdge[1], th.CoolEdge[2]).
		Vec3(r.tu.warmCore, th.WarmCore[0], th.WarmCore[1], th.WarmCore[2]).
		Vec3(r.tu.warmEdge, th.WarmEdge[0], th.WarmEdge[1], th.WarmEdge[2]).
		Vec3(r.tu.rippleColor, th.RippleColor[0], th.RippleColor[1], th.RippleColor[2]).
		Float(r.tu.glowIntensity, th.GlowIntensity).
		Float(r.tu.dispersion, r.smoothDispersion).
		Float(r.tu.dispersionZone, r.smoothDispZone).
		Float(r.tu.topBlurZone, r.smoothTopZone).
		Float(r.tu.bottomBlurZone, r.smoothBotZone).
		Float(r.tu.hasCover, hasCover).
		Float(r.tu.coverPulse, float32(r.LastAudio.Bass*0.4+r.LastAudio.SubBass*0.2)).
		Floats(r.tu.ripplePosTime, r.ripPosBuf[:]...).
		Floats(r.tu.rippleMeta, r.ripMetaBuf[:]...)

	instRects, instData := r.Entities.BuildBlockInstances(r.Camera, float32(sw), float32(sh), r.PlatterAngle, r.Elapsed, cfg.GroundEQ)
	if len(instRects) > 0 {
		r.bu.vals.
			Float(r.bu.time, r.Elapsed).
			Vec2(r.bu.sceneSize, float32(sw), float32(sh)).
			Vec3(r.bu.eye, eye[0], eye[1], eye[2]).
			Vec3(r.bu.right, right[0], right[1], right[2]).
			Vec3(r.bu.up, up[0], up[1], up[2]).
			Vec3(r.bu.forward, forward[0], forward[1], forward[2]).
			Float(r.bu.focal, focal).
			Float(r.bu.presence, pres).
			Float(r.bu.brilliance, bril).
			Float(r.bu.air, air).
			Float(r.bu.warmth, warmth).
			Float(r.bu.brightness, brightness).
			Float(r.bu.sharpness, float32(r.LastAudio.Sharpness)).
			Vec3(r.bu.baseColor1, th.BaseColor1[0], th.BaseColor1[1], th.BaseColor1[2]).
			Vec3(r.bu.baseColor2, th.BaseColor2[0], th.BaseColor2[1], th.BaseColor2[2]).
			Vec3(r.bu.fogColor, th.FogColor[0], th.FogColor[1], th.FogColor[2]).
			Vec3(r.bu.coolCore, th.CoolCore[0], th.CoolCore[1], th.CoolCore[2]).
			Vec3(r.bu.coolEdge, th.CoolEdge[0], th.CoolEdge[1], th.CoolEdge[2]).
			Vec3(r.bu.warmCore, th.WarmCore[0], th.WarmCore[1], th.WarmCore[2]).
			Vec3(r.bu.warmEdge, th.WarmEdge[0], th.WarmEdge[1], th.WarmEdge[2]).
			Vec3(r.bu.rippleColor, th.RippleColor[0], th.RippleColor[1], th.RippleColor[2]).
			Float(r.bu.glowIntensity, th.GlowIntensity)
	}

	r.sceneCanvas.Draw(p, func(cp *ui.Painter) {
		terrainShader.Draw(cp, ui.Rect{W: float32(sw), H: float32(sh)}, shader.Options{
			Values: r.tu.vals,
			Images: [4]*ui.Bitmap{r.fieldCanvas.Bitmap(), r.CoverBitmap},
		})
		if len(instRects) > 0 {
			blocksShader.DrawInstances(cp, shader.Instances{
				Rects:  instRects,
				Data:   instData,
				Stride: 16,
			}, shader.Options{Values: r.bu.vals})
		}
	})

	// Pass 3: Optional Tilt-Shift Separable Blur + Optical Post-Process.
	blurImg := r.sceneCanvas.Bitmap()
	if needBlur {
		bw, bh := r.blurHCanvas.Size()
		blurScale := float32(max(cfg.Optical.TopBlur, cfg.Optical.BottomBlur) / 14.0)
		if blurScale < 0.5 {
			blurScale = 0.5
		}
		r.blurHCanvas.Draw(p, func(cp *ui.Painter) {
			r.lu.vals.Vec2(r.lu.dir, blurScale, 0)
			blurShader.Draw(cp, ui.Rect{W: float32(bw), H: float32(bh)}, shader.Options{
				Values: r.lu.vals,
				Images: [4]*ui.Bitmap{r.sceneCanvas.Bitmap()},
			})
		})
		r.blurCanvas.Draw(p, func(cp *ui.Painter) {
			r.lu.vals.Vec2(r.lu.dir, 0, blurScale)
			blurShader.Draw(cp, ui.Rect{W: float32(bw), H: float32(bh)}, shader.Options{
				Values: r.lu.vals,
				Images: [4]*ui.Bitmap{r.blurHCanvas.Bitmap()},
			})
		})
		blurImg = r.blurCanvas.Bitmap()
	}

	optOn := float32(0)
	if cfg.Optical.Enabled {
		optOn = 1
	}
	r.pu.vals.
		Float(r.pu.time, r.Elapsed).
		Float(r.pu.opticalEnabled, optOn).
		Float(r.pu.topZone, float32(cfg.Optical.TopSize/100.0)).
		Float(r.pu.bottomZone, float32(cfg.Optical.BottomSize/100.0)).
		Float(r.pu.topBlurAmt, float32(min(1.0, cfg.Optical.TopBlur/24.0))).
		Float(r.pu.bottomBlurAmt, float32(min(1.0, cfg.Optical.BottomBlur/24.0))).
		Float(r.pu.edgeSoftness, float32(cfg.Optical.EdgeSoftness/100.0)).
		Float(r.pu.vignette, float32(cfg.Optical.Vignette/100.0)).
		Float(r.pu.grain, float32(cfg.Optical.Grain/100.0))

	postShader.Draw(p, bounds, shader.Options{
		Values: r.pu.vals,
		Images: [4]*ui.Bitmap{r.sceneCanvas.Bitmap(), blurImg},
	})
}

func (r *Renderer) drawSoftwareFallback(p *ui.Painter, bounds ui.Rect) {
	th := r.CurrentTheme
	bg := s.RGB(uint8(th.FogColor[0]*255), uint8(th.FogColor[1]*255), uint8(th.FogColor[2]*255))
	p.Fill(bounds, bg, 0)

	// Lightweight 2D topography bars so software rendering / ui.Tester stays instant.
	barCount := 32
	barW := (bounds.W * 0.7) / float32(barCount)
	startX := bounds.X + bounds.W*0.15
	baseY := bounds.Y + bounds.H*0.68
	for i := range barCount {
		band := r.SmoothedEQ[i%8]
		wave := 0.2 + 0.8*math.Abs(math.Sin(float64(r.Elapsed)*1.4+float64(i)*0.35))
		h := float32(12 + (band*140+18)*wave)
		t := float32(min(1.0, float64(h)/160.0))
		c := lerp3(th.CoolCore, th.WarmCore, t)
		col := s.RGB(uint8(c[0]*255), uint8(c[1]*255), uint8(c[2]*255))
		p.Fill(ui.Rect{
			X: startX + float32(i)*barW + 1,
			Y: baseY - h,
			W: max(2, barW-2),
			H: h,
		}, col, 2)
	}
}

// DrawKaraokeText renders a single lyric line with drop shadow and GPU horizontal wipe.
func (r *Renderer) DrawKaraokeText(p *ui.Painter, centerX, y float32, text string, size, progress float32, baseCol, activeCol s.Color, karaoke bool) {
	if text == "" {
		return
	}
	layout := p.ShapeText(text, s.Of(s.FontSize(size), s.FontWeight(s.Bold)), 0)
	x := centerX - layout.Width*0.5
	box := ui.Rect{X: x, Y: y, W: layout.Width, H: layout.Height}

	// Subtle legibility shadow
	p.Text(layout, x, y+2, s.RGBA(0, 0, 0, 0.55))

	if !karaoke {
		p.Text(layout, x, y, baseCol)
		return
	}

	r.ku.vals.
		Float(r.ku.progress, progress).
		Color(r.ku.baseColor, baseCol).
		Color(r.ku.activeColor, activeCol)

	karaokeShader.Fill(p, box, shader.Options{Values: r.ku.vals}, func() {
		p.Text(layout, x, y, s.RGB(255, 255, 255))
	})
}

// FormatDuration formats d as mm:ss.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	m := total / 60
	sec := total % 60
	return twoDigit(m) + ":" + twoDigit(sec)
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	if n < 100 {
		return string(rune('0'+n/10)) + string(rune('0'+n%10))
	}
	var digits [10]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}
