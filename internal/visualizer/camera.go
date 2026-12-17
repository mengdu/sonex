package visualizer

import (
	"math"
	"sonex/internal/config"
)

// Camera manages spherical orbit, inertial throw, Dolly-Zoom FOV compensation, and smooth reset glide.
type Camera struct {
	Yaw      float64 // -180..180 deg
	Pitch    float64 // 5..82 deg
	Distance float64 // 15..220 (referenced at 45 deg FOV)
	Target   [3]float64
	FOV      float64 // 20..55 deg

	SpinYaw   float64
	SpinPitch float64

	glideActive   bool
	glideElapsed  float64
	glideDuration float64
	startYaw      float64
	startPitch    float64
	startDist     float64
	startTarget   [3]float64
	goalYaw       float64
	goalPitch     float64
	goalDist      float64
	goalTarget    [3]float64
}

func NewCamera(cfg config.CameraConfig, fov float64) *Camera {
	return &Camera{
		Yaw:      cfg.Yaw,
		Pitch:    cfg.Pitch,
		Distance: cfg.Distance,
		Target:   [3]float64{cfg.TargetX, cfg.TargetY, cfg.TargetZ},
		FOV:      clampF64(fov, 20, 55),
	}
}

func (c *Camera) ApplyConfig(cfg config.CameraConfig, fov float64) {
	c.Yaw = clampF64(cfg.Yaw, -180, 180)
	c.Pitch = clampF64(cfg.Pitch, 5, 82)
	c.Distance = clampF64(cfg.Distance, 15, 220)
	c.Target = [3]float64{
		clampF64(cfg.TargetX, -40, 40),
		clampF64(cfg.TargetY, -25, 25),
		clampF64(cfg.TargetZ, -40, 40),
	}
	c.FOV = clampF64(fov, 20, 55)
}

func (c *Camera) ToConfig() config.CameraConfig {
	return config.CameraConfig{
		Yaw:      c.Yaw,
		Pitch:    c.Pitch,
		Distance: c.Distance,
		TargetX:  c.Target[0],
		TargetY:  c.Target[1],
		TargetZ:  c.Target[2],
	}
}

// StartGlide smoothly animates the camera toward goal over 680ms using cubic ease-out.
func (c *Camera) StartGlide(goal config.CameraConfig) {
	c.glideActive = true
	c.glideElapsed = 0
	c.glideDuration = 0.68
	c.SpinYaw = 0
	c.SpinPitch = 0
	c.startYaw = c.Yaw
	c.startPitch = c.Pitch
	c.startDist = c.Distance
	c.startTarget = c.Target
	c.goalYaw = clampF64(goal.Yaw, -180, 180)
	c.goalPitch = clampF64(goal.Pitch, 5, 82)
	c.goalDist = clampF64(goal.Distance, 15, 220)
	c.goalTarget = [3]float64{goal.TargetX, goal.TargetY, goal.TargetZ}
}

func (c *Camera) CancelGlide() {
	c.glideActive = false
}

// IsGliding reports whether the camera is currently animating a reset glide.
func (c *Camera) IsGliding() bool {
	return c.glideActive
}

func (c *Camera) Step(dt float64) bool {
	if dt <= 0 {
		return false
	}
	changed := false
	if c.glideActive {
		c.glideElapsed += dt
		rawT := min(1.0, c.glideElapsed/c.glideDuration)
		ease := 1.0 - math.Pow(1.0-rawT, 3)

		dYaw := c.goalYaw - c.startYaw
		for dYaw > 180 {
			dYaw -= 360
		}
		for dYaw < -180 {
			dYaw += 360
		}
		c.Yaw = wrapAngleDeg(c.startYaw + dYaw*ease)
		c.Pitch = c.startPitch + (c.goalPitch-c.startPitch)*ease
		c.Distance = c.startDist + (c.goalDist-c.startDist)*ease
		for i := range 3 {
			c.Target[i] = c.startTarget[i] + (c.goalTarget[i]-c.startTarget[i])*ease
		}
		if rawT >= 1 {
			c.glideActive = false
		}
		return true
	}

	if math.Abs(c.SpinYaw) > 0.05 || math.Abs(c.SpinPitch) > 0.05 {
		c.Yaw = wrapAngleDeg(c.Yaw + c.SpinYaw*dt)
		c.Pitch = clampF64(c.Pitch+c.SpinPitch*dt, 5, 82)
		decay := math.Exp(-dt * 4.5)
		c.SpinYaw *= decay
		c.SpinPitch *= decay
		changed = true
	} else {
		c.SpinYaw = 0
		c.SpinPitch = 0
	}
	return changed
}

func wrapAngleDeg(a float64) float64 {
	for a > 180 {
		a -= 360
	}
	for a < -180 {
		a += 360
	}
	return a
}

// EffectiveDistance returns Dolly-Zoom compensated world distance from Target.
func (c *Camera) EffectiveDistance() float64 {
	refTan := math.Tan((45.0 * math.Pi / 180.0) / 2.0)
	curTan := math.Tan((clampF64(c.FOV, 20, 55) * math.Pi / 180.0) / 2.0)
	return c.Distance * (refTan / curTan)
}

// Axes computes camera eye position, orthonormal camera basis, and vertical focal length.
func (c *Camera) Axes() (eye, right, up, forward [3]float32, focal float32) {
	phi := (90.0 - clampF64(c.Pitch, 5, 82)) * math.Pi / 180.0
	theta := c.Yaw * math.Pi / 180.0
	r := c.EffectiveDistance()

	sinPhi := math.Sin(phi)
	ex := c.Target[0] + r*sinPhi*math.Sin(theta)
	ey := c.Target[1] + r*math.Cos(phi)
	ez := c.Target[2] + r*sinPhi*math.Cos(theta)

	fx, fy, fz := c.Target[0]-ex, c.Target[1]-ey, c.Target[2]-ez
	fLen := math.Sqrt(fx*fx + fy*fy + fz*fz)
	if fLen < 1e-6 {
		fLen = 1
	}
	fx, fy, fz = fx/fLen, fy/fLen, fz/fLen

	// right = normalize(cross(forward, worldUp(0,1,0)))
	rx, ry, rz := -fz, 0.0, fx
	rLen := math.Sqrt(rx*rx + rz*rz)
	if rLen < 1e-6 {
		rx, rz, rLen = 1, 0, 1
	}
	rx, ry, rz = rx/rLen, 0, rz/rLen

	// up = cross(right, forward)
	ux := ry*fz - rz*fy
	uy := rz*fx - rx*fz
	uz := rx*fy - ry*fx

	halfFov := (clampF64(c.FOV, 20, 55) * math.Pi / 180.0) / 2.0
	foc := 0.5 / math.Tan(halfFov)

	return [3]float32{float32(ex), float32(ey), float32(ez)},
		[3]float32{float32(rx), float32(ry), float32(rz)},
		[3]float32{float32(ux), float32(uy), float32(uz)},
		[3]float32{float32(fx), float32(fy), float32(fz)},
		float32(foc)
}

// ScreenRayToPlatter intersects a screen click (px, py in DIPs inside viewW×viewH)
// with the terrain ground plane y=1.0 and transforms into platter-local (lx, lz).
func (c *Camera) ScreenRayToPlatter(px, py, viewW, viewH, platterAngle float32) (lx, lz float32, ok bool) {
	if viewW <= 0 || viewH <= 0 {
		return 0, 0, false
	}
	eye, right, up, forward, focal := c.Axes()
	uvx := (px - 0.5*viewW) / viewH
	uvy := (py - 0.5*viewH) / viewH

	dx := forward[0]*focal + right[0]*uvx - up[0]*uvy
	dy := forward[1]*focal + right[1]*uvx - up[1]*uvy
	dz := forward[2]*focal + right[2]*uvx - up[2]*uvy
	inv := float32(1.0 / math.Sqrt(float64(dx*dx+dy*dy+dz*dz)))
	dx, dy, dz = dx*inv, dy*inv, dz*inv

	if math.Abs(float64(dy)) < 1e-4 {
		return 0, 0, false
	}
	t := (1.0 - eye[1]) / dy
	if t <= 0 {
		return 0, 0, false
	}
	wx := eye[0] + dx*t
	wz := eye[2] + dz*t

	cosA := float32(math.Cos(float64(platterAngle)))
	sinA := float32(math.Sin(float64(platterAngle)))
	lx = wx*cosA - wz*sinA
	lz = wx*sinA + wz*cosA
	if math.Abs(float64(lx)) > 84 || math.Abs(float64(lz)) > 84 {
		return 0, 0, false
	}
	return lx, lz, true
}
