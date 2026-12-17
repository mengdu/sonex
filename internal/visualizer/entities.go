package visualizer

import (
	"math"
	"math/rand/v2"
	"sonex/internal/config"
	"sort"

	"github.com/egoist/mygo/ui"
)

const (
	MaxRipples   = 10
	MaxMeteors   = 20
	MaxParticles = 200
)

type Ripple struct {
	X, Z      float32
	StartTime float32
	Strength  float32
	Active    bool
	White     bool
}

type FloatingBlock struct {
	X, Y, Z       float32
	BaseScale     float32
	Phase         float32
	RotationSpeed float32
	Rnd           float32
}

type Meteor struct {
	Active   bool
	X, Y, Z  float32
	Speed    float32
	Strength float32
}

type Particle struct {
	Active        bool
	X, Y, Z       float32
	VX, VY, VZ    float32
	Life, MaxLife float32
	Scale         float32
}

// Entities owns ripples, floating blocks, meteors, and impact/trail particles.
type Entities struct {
	Ripples     [MaxRipples]Ripple
	rippleIdx   int
	Blocks      []FloatingBlock
	Meteors     [MaxMeteors]Meteor
	meteorIdx   int
	lastMeteorT float32
	Particles   [MaxParticles]Particle
	particleIdx int
	Pulse       float32
	rng         *rand.Rand
}

func NewEntities(blockCount int) *Entities {
	e := &Entities{
		lastMeteorT: -100,
		rng:         rand.New(rand.NewPCG(1337, 2026)),
	}
	e.EnsureBlockCount(blockCount)
	return e
}

func (e *Entities) EnsureBlockCount(count int) {
	if count < 0 {
		count = 0
	}
	if count > 120 {
		count = 120
	}
	if len(e.Blocks) == count {
		return
	}
	e.Blocks = make([]FloatingBlock, count)
	if count == 0 {
		return
	}
	for i := range count {
		ring := float64(i) / float64(count)
		angle := ring*math.Pi*2*5.0 + math.Sin(float64(i)*12.9898)*0.7
		radius := 14.0 + float64((i*37)%62)
		height := 6.0 + float64((i*17)%19)
		px := float32(math.Cos(angle) * radius)
		pz := float32(math.Sin(angle) * radius)
		rnd := float32(math.Mod(math.Sin(float64(px)*12.9898+float64(pz)*78.233)*43758.5453123, 1))
		if rnd < 0 {
			rnd += 1
		}
		e.Blocks[i] = FloatingBlock{
			X:             px,
			Y:             float32(height),
			Z:             pz,
			BaseScale:     0.75 + float32((i*11)%9)*0.05,
			Phase:         float32(i) * 0.73,
			RotationSpeed: 0.18 + float32((i*7)%10)*0.035,
			Rnd:           rnd,
		}
	}
}

func (e *Entities) AddRipple(x, z, strength float32, white bool, now float32) {
	e.Ripples[e.rippleIdx] = Ripple{
		X:         x,
		Z:         z,
		StartTime: now,
		Strength:  strength,
		Active:    true,
		White:     white,
	}
	e.rippleIdx = (e.rippleIdx + 1) % MaxRipples
}

func (e *Entities) SpawnTriggerRipple(mode string, strength float32, white bool, now float32) {
	angle := e.rng.Float64() * math.Pi * 2
	var dist float64
	if white {
		dist = 10 + e.rng.Float64()*35
	} else if mode == "Kick" {
		dist = e.rng.Float64() * 20
	} else {
		dist = 10 + e.rng.Float64()*25
	}
	e.AddRipple(float32(math.Cos(angle)*dist), float32(math.Sin(angle)*dist), min(strength, 3.0), white, now)
}

func (e *Entities) AddMeteor(strength, now float32) {
	if now-e.lastMeteorT < 2.5 {
		return
	}
	e.lastMeteorT = now
	angle := e.rng.Float64() * math.Pi * 2
	dist := e.rng.Float64() * 25
	e.Meteors[e.meteorIdx] = Meteor{
		Active:   true,
		X:        float32(math.Cos(angle) * dist),
		Z:        float32(math.Sin(angle) * dist),
		Y:        30 + e.rng.Float32()*10,
		Speed:    1.0 + e.rng.Float32()*0.5 + strength*1.5,
		Strength: strength,
	}
	e.meteorIdx = (e.meteorIdx + 1) % MaxMeteors
}

func (e *Entities) spawnParticle(x, y, z, speedMult float32) {
	e.Particles[e.particleIdx] = Particle{
		Active:  true,
		X:       x + (e.rng.Float32()-0.5)*1.5,
		Y:       y + (e.rng.Float32()-0.5)*1.5,
		Z:       z + (e.rng.Float32()-0.5)*1.5,
		VX:      (e.rng.Float32() - 0.5) * 2.0,
		VY:      e.rng.Float32()*2.0 + speedMult*10.0,
		VZ:      (e.rng.Float32() - 0.5) * 2.0,
		Life:    0,
		MaxLife: 0.5 + e.rng.Float32()*0.5,
		Scale:   e.rng.Float32()*0.6 + 0.2,
	}
	e.particleIdx = (e.particleIdx + 1) % MaxParticles
}

func (e *Entities) Step(dt, now, kickEnvelope float32, cfg config.GroundEQConfig) {
	e.EnsureBlockCount(cfg.FloatingBlockCount)

	speedRate := 3.0 + (36.0-3.0)*float32(cfg.FloatingBlockSpeed)/100.0
	blend := float32(1.0 - math.Exp(float64(-speedRate*dt)))
	rawPulse := max(0, min(1, kickEnvelope))
	e.Pulse += (rawPulse - e.Pulse) * blend

	for i := range e.Meteors {
		m := &e.Meteors[i]
		if !m.Active {
			continue
		}
		m.Y -= m.Speed * 60.0 * dt
		if m.Y <= 0 {
			m.Active = false
			e.AddRipple(m.X, m.Z, min(m.Strength, 1.2), true, now)
			for range 10 {
				e.spawnParticle(m.X, 0.5, m.Z, m.Speed*1.5)
			}
		} else if e.rng.Float32() > 0.3 {
			e.spawnParticle(m.X, m.Y, m.Z, m.Speed*0.2)
		}
	}

	for i := range e.Particles {
		p := &e.Particles[i]
		if !p.Active {
			continue
		}
		p.Life += dt
		if p.Life >= p.MaxLife {
			p.Active = false
			continue
		}
		p.X += p.VX * dt * 10
		p.Y += p.VY * dt * 10
		p.Z += p.VZ * dt * 10
	}
}

type projectedInstance struct {
	depth float32
	rect  ui.Rect
	data  [16]float32
}

// BuildBlockInstances projects floating blocks, meteors, and particles into screen-space
// rects + 16-float instance payloads sorted back-to-front for DrawInstances.
func (e *Entities) BuildBlockInstances(cam *Camera, sceneW, sceneH, platterAngle, now float32, cfg config.GroundEQConfig) (rects []ui.Rect, data []float32) {
	if sceneW <= 0 || sceneH <= 0 {
		return nil, nil
	}
	eye, right, up, forward, focal := cam.Axes()
	cosP := float32(math.Cos(float64(platterAngle)))
	sinP := float32(math.Sin(float64(platterAngle)))

	intensity := float32(cfg.FloatingBlockIntensity) / 100.0
	minVis := 0.12 + (0.75-0.12)*float32(cfg.FloatingBlockMinSize)/100.0
	maxVis := max(minVis+0.05, 0.45+(3.2-0.45)*float32(cfg.FloatingBlockMaxSize)/100.0)
	sizeMix := max(0, min(1, e.Pulse*(0.5+intensity*1.7)))
	pulseScale := minVis + (maxVis-minVis)*sizeMix

	var items []projectedInstance
	projectBox := func(lx, ly, lz, hx, hy, hz float32, q [4]float32, kind, pulseOrAlpha, rnd float32) {
		// Rotate local position around Y by platterAngle (matching world->local inverse)
		wx := lx*cosP + lz*sinP
		wz := -lx*sinP + lz*cosP
		wy := ly

		relX := wx - eye[0]
		relY := wy - eye[1]
		relZ := wz - eye[2]
		cz := relX*forward[0] + relY*forward[1] + relZ*forward[2]
		if cz <= 1.2 {
			return
		}
		cx := relX*right[0] + relY*right[1] + relZ*right[2]
		cy := relX*up[0] + relY*up[1] + relZ*up[2]

		sx := 0.5*sceneW + (cx/cz)*focal*sceneH
		sy := 0.5*sceneH - (cy/cz)*focal*sceneH

		rad := float32(math.Sqrt(float64(hx*hx + hy*hy + hz*hz)))
		pxRad := (rad / max(0.5, cz-rad)) * focal * sceneH * 1.12
		if pxRad < 1.2 {
			return
		}

		x0 := max(0, sx-pxRad)
		y0 := max(0, sy-pxRad)
		x1 := min(sceneW, sx+pxRad)
		y1 := min(sceneH, sy+pxRad)
		if x1 <= x0 || y1 <= y0 {
			return
		}

		// Rotate quaternion by platter Y rotation: qWorld = qY * qLocal
		halfP := platterAngle * 0.5
		qy := [4]float32{0, float32(math.Sin(float64(halfP))), 0, float32(math.Cos(float64(halfP)))}
		qw := quatMul(qy, q)
		centerDist := float32(math.Hypot(float64(lx), float64(lz)))

		items = append(items, projectedInstance{
			depth: cz,
			rect:  ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0},
			data: [16]float32{
				wx, wy, wz,
				hx, hy, hz,
				qw[0], qw[1], qw[2], qw[3],
				kind,
				pulseOrAlpha,
				rnd,
				centerDist,
				x0, y0,
			},
		})
	}

	if cfg.FloatingBlocksEnabled {
		for _, b := range e.Blocks {
			bob := float32(math.Sin(float64(now*(0.55+b.RotationSpeed)+b.Phase))) * 0.45
			y := b.Y + bob + e.Pulse*intensity*1.4
			sc := b.BaseScale * pulseScale
			if sc <= 0.02 {
				continue
			}
			half := sc * 0.5
			rx := now*b.RotationSpeed + b.Phase
			ry := now*b.RotationSpeed*0.7 + b.Phase
			rz := now * b.RotationSpeed * 0.45
			q := eulerXYZToQuat(rx, ry, rz)
			projectBox(b.X, y, b.Z, half, half, half, q, 0, sizeMix, b.Rnd)
		}
	}

	for _, m := range e.Meteors {
		if !m.Active {
			continue
		}
		projectBox(m.X, max(0, m.Y), m.Z, 0.30, 0.90, 0.30, [4]float32{0, 0, 0, 1}, 1, 1.0, 0.5)
	}

	for _, p := range e.Particles {
		if !p.Active {
			continue
		}
		fade := 1.0 - p.Life/max(0.01, p.MaxLife)
		s := p.Scale * fade * 0.4
		if s <= 0.01 {
			continue
		}
		projectBox(p.X, p.Y, p.Z, s, s, s, [4]float32{0, 0, 0, 1}, 2, fade*0.6, 0.5)
	}

	if len(items) == 0 {
		return nil, nil
	}

	// Back-to-front sort for clean alpha blending.
	sort.Slice(items, func(i, j int) bool { return items[i].depth > items[j].depth })

	rects = make([]ui.Rect, len(items))
	data = make([]float32, len(items)*16)
	for i, it := range items {
		rects[i] = it.rect
		copy(data[i*16:], it.data[:])
	}
	return rects, data
}

func eulerXYZToQuat(rx, ry, rz float32) [4]float32 {
	cx, sx := math.Cos(float64(rx)*0.5), math.Sin(float64(rx)*0.5)
	cy, sy := math.Cos(float64(ry)*0.5), math.Sin(float64(ry)*0.5)
	cz, sz := math.Cos(float64(rz)*0.5), math.Sin(float64(rz)*0.5)
	return [4]float32{
		float32(sx*cy*cz + cx*sy*sz),
		float32(cx*sy*cz - sx*cy*sz),
		float32(cx*cy*sz + sx*sy*cz),
		float32(cx*cy*cz - sx*sy*sz),
	}
}

func quatMul(a, b [4]float32) [4]float32 {
	return [4]float32{
		a[3]*b[0] + a[0]*b[3] + a[1]*b[2] - a[2]*b[1],
		a[3]*b[1] - a[0]*b[2] + a[1]*b[3] + a[2]*b[0],
		a[3]*b[2] + a[0]*b[1] - a[1]*b[0] + a[2]*b[3],
		a[3]*b[3] - a[0]*b[0] - a[1]*b[1] - a[2]*b[2],
	}
}
