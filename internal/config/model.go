package config

import (
	"math"
	"path/filepath"
	"strings"
)

type ThemeConfig struct {
	ActiveID      string `yaml:"activeId"`
	AutoRotate    bool   `yaml:"autoRotate"`
	RotateSeconds int    `yaml:"rotateSeconds"`
	AdaptiveAlbum bool   `yaml:"adaptiveAlbum"`
	DayNight      string `yaml:"dayNight"` // "night" or "day"
}

type GroundEQConfig struct {
	Bands                  [8]float64 `yaml:"bands"`
	EnabledBands           [8]bool    `yaml:"enabledBands"`
	MotionSpeed            float64    `yaml:"motionSpeed"`
	Amplitude              float64    `yaml:"amplitude"`
	TerrainDensity         float64    `yaml:"terrainDensity"`
	RotationSpeed          float64    `yaml:"rotationSpeed"`
	FloatingBlocksEnabled  bool       `yaml:"floatingBlocksEnabled"`
	FloatingBlockIntensity float64    `yaml:"floatingBlockIntensity"`
	FloatingBlockMinSize   float64    `yaml:"floatingBlockMinSize"`
	FloatingBlockMaxSize   float64    `yaml:"floatingBlockMaxSize"`
	FloatingBlockSpeed     float64    `yaml:"floatingBlockSpeed"`
	FloatingBlockCount     int        `yaml:"floatingBlockCount"`
}

type OpticalConfig struct {
	Enabled        bool    `yaml:"enabled"`
	FOV            float64 `yaml:"fov"`
	TopBlur        float64 `yaml:"topBlur"`
	TopSize        float64 `yaml:"topSize"`
	BottomBlur     float64 `yaml:"bottomBlur"`
	BottomSize     float64 `yaml:"bottomSize"`
	EdgeSoftness   float64 `yaml:"edgeSoftness"`
	Dispersion     float64 `yaml:"dispersion"`
	DispersionZone float64 `yaml:"dispersionZone"`
	Vignette       float64 `yaml:"vignette"`
	Grain          float64 `yaml:"grain"`
}

type CameraConfig struct {
	Yaw      float64 `yaml:"yaw"`
	Pitch    float64 `yaml:"pitch"`
	Distance float64 `yaml:"distance"`
	TargetX  float64 `yaml:"targetX"`
	TargetY  float64 `yaml:"targetY"`
	TargetZ  float64 `yaml:"targetZ"`
}

type LyricsConfig struct {
	Visible        bool    `yaml:"visible"`
	FontSize       float64 `yaml:"fontSize"`
	KaraokeEnabled bool    `yaml:"karaokeEnabled"`
}

type FocusConfig struct {
	ShowClock       bool `yaml:"showClock"`
	PomodoroMinutes int  `yaml:"pomodoroMinutes"`
}

const (
	PlayOrderSequential = "sequential"
	PlayOrderRepeatOne  = "repeat-one"
	PlayOrderShuffle    = "shuffle"
)

type AudioConfig struct {
	Volume          float64  `yaml:"volume"`
	BeatSensitivity float64  `yaml:"beatSensitivity"`
	SourceMode      string   `yaml:"sourceMode"`          // "demo", "file", "mic", "system"
	PlayOrder       string   `yaml:"playOrder,omitempty"` // "sequential", "repeat-one", or "shuffle"
	Playlist        []string `yaml:"playlist,omitempty"`
}

type Config struct {
	SchemaVersion int            `yaml:"schemaVersion"`
	Theme         ThemeConfig    `yaml:"theme"`
	GroundEQ      GroundEQConfig `yaml:"groundEq"`
	Optical       OpticalConfig  `yaml:"optical"`
	Camera        CameraConfig   `yaml:"camera"`
	Lyrics        LyricsConfig   `yaml:"lyrics"`
	Focus         FocusConfig    `yaml:"focus"`
	Audio         AudioConfig    `yaml:"audio"`
}

// DefaultCamera returns the tuned camera state matching sonic-topography.
func DefaultCamera() CameraConfig {
	return CameraConfig{
		Yaw:      -6,
		Pitch:    29,
		Distance: 105.5,
		TargetX:  -0.5,
		TargetY:  -1,
		TargetZ:  2,
	}
}

// DefaultGroundEQ returns the tuned ground EQ settings matching sonic-topography.
func DefaultGroundEQ() GroundEQConfig {
	return GroundEQConfig{
		Bands:                  [8]float64{90, 92, 67, 50, 50, 50, 50, 48},
		EnabledBands:           [8]bool{true, true, true, true, true, true, true, true},
		MotionSpeed:            28,
		Amplitude:              58,
		TerrainDensity:         32,
		RotationSpeed:          0.15,
		FloatingBlocksEnabled:  true,
		FloatingBlockIntensity: 55,
		FloatingBlockMinSize:   9,
		FloatingBlockMaxSize:   26,
		FloatingBlockSpeed:     77,
		FloatingBlockCount:     80,
	}
}

// DefaultOptical returns the default optical tilt-shift & prism settings.
func DefaultOptical() OpticalConfig {
	return OpticalConfig{
		Enabled:        true,
		FOV:            50,
		TopBlur:        18,
		TopSize:        42,
		BottomBlur:     18,
		BottomSize:     48,
		EdgeSoftness:   40,
		Dispersion:     55,
		DispersionZone: 85,
		Vignette:       22,
		Grain:          3,
	}
}

// DefaultConfig returns a complete default Sonex configuration.
func DefaultConfig() *Config {
	return &Config{
		SchemaVersion: 1,
		Theme: ThemeConfig{
			ActiveID:      "nocturnal",
			AutoRotate:    false,
			RotateSeconds: 15,
			AdaptiveAlbum: true,
			DayNight:      "night",
		},
		GroundEQ: DefaultGroundEQ(),
		Optical:  DefaultOptical(),
		Camera:   DefaultCamera(),
		Lyrics: LyricsConfig{
			Visible:        true,
			FontSize:       34,
			KaraokeEnabled: true,
		},
		Focus: FocusConfig{
			ShowClock:       false,
			PomodoroMinutes: 25,
		},
		Audio: AudioConfig{
			Volume:          0.85,
			BeatSensitivity: 100,
			SourceMode:      "demo",
			PlayOrder:       PlayOrderSequential,
		},
	}
}

func clampF(v, lo, hi, fallback float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Normalize clamps all configuration values to safe valid ranges.
func (c *Config) Normalize() {
	def := DefaultConfig()
	if c.SchemaVersion <= 0 {
		c.SchemaVersion = 1
	}

	if c.Theme.ActiveID == "" {
		c.Theme.ActiveID = def.Theme.ActiveID
	}
	if c.Theme.RotateSeconds == 0 {
		c.Theme.RotateSeconds = def.Theme.RotateSeconds
	} else {
		c.Theme.RotateSeconds = clampI(c.Theme.RotateSeconds, 3, 300)
	}
	if c.Theme.DayNight != "day" && c.Theme.DayNight != "night" {
		c.Theme.DayNight = def.Theme.DayNight
	}

	for i := range c.GroundEQ.Bands {
		c.GroundEQ.Bands[i] = clampF(c.GroundEQ.Bands[i], 0, 100, def.GroundEQ.Bands[i])
	}
	c.GroundEQ.MotionSpeed = clampF(c.GroundEQ.MotionSpeed, 0, 100, def.GroundEQ.MotionSpeed)
	c.GroundEQ.Amplitude = clampF(c.GroundEQ.Amplitude, 0, 100, def.GroundEQ.Amplitude)
	c.GroundEQ.TerrainDensity = clampF(c.GroundEQ.TerrainDensity, 0, 100, def.GroundEQ.TerrainDensity)
	c.GroundEQ.RotationSpeed = clampF(c.GroundEQ.RotationSpeed, -1.0, 1.5, def.GroundEQ.RotationSpeed)
	c.GroundEQ.FloatingBlockIntensity = clampF(c.GroundEQ.FloatingBlockIntensity, 0, 100, def.GroundEQ.FloatingBlockIntensity)
	c.GroundEQ.FloatingBlockMinSize = clampF(c.GroundEQ.FloatingBlockMinSize, 0, 100, def.GroundEQ.FloatingBlockMinSize)
	c.GroundEQ.FloatingBlockMaxSize = clampF(c.GroundEQ.FloatingBlockMaxSize, c.GroundEQ.FloatingBlockMinSize, 100, def.GroundEQ.FloatingBlockMaxSize)
	c.GroundEQ.FloatingBlockSpeed = clampF(c.GroundEQ.FloatingBlockSpeed, 0, 100, def.GroundEQ.FloatingBlockSpeed)
	if c.GroundEQ.FloatingBlockCount <= 0 {
		c.GroundEQ.FloatingBlockCount = def.GroundEQ.FloatingBlockCount
	} else {
		c.GroundEQ.FloatingBlockCount = clampI(c.GroundEQ.FloatingBlockCount, 0, 120)
	}

	c.Optical.FOV = clampF(c.Optical.FOV, 20, 55, def.Optical.FOV)
	c.Optical.TopBlur = clampF(c.Optical.TopBlur, 0, 24, def.Optical.TopBlur)
	c.Optical.TopSize = clampF(c.Optical.TopSize, 0, 90, def.Optical.TopSize)
	c.Optical.BottomBlur = clampF(c.Optical.BottomBlur, 0, 24, def.Optical.BottomBlur)
	c.Optical.BottomSize = clampF(c.Optical.BottomSize, 0, 90, def.Optical.BottomSize)
	c.Optical.EdgeSoftness = clampF(c.Optical.EdgeSoftness, 10, 100, def.Optical.EdgeSoftness)
	c.Optical.Dispersion = clampF(c.Optical.Dispersion, 0, 100, def.Optical.Dispersion)
	c.Optical.DispersionZone = clampF(c.Optical.DispersionZone, 5, 85, def.Optical.DispersionZone)
	c.Optical.Vignette = clampF(c.Optical.Vignette, 0, 80, def.Optical.Vignette)
	c.Optical.Grain = clampF(c.Optical.Grain, 0, 15, def.Optical.Grain)

	c.Camera.Yaw = clampF(c.Camera.Yaw, -180, 180, def.Camera.Yaw)
	c.Camera.Pitch = clampF(c.Camera.Pitch, 5, 82, def.Camera.Pitch)
	c.Camera.Distance = clampF(c.Camera.Distance, 15, 220, def.Camera.Distance)
	c.Camera.TargetX = clampF(c.Camera.TargetX, -40, 40, def.Camera.TargetX)
	c.Camera.TargetY = clampF(c.Camera.TargetY, -25, 25, def.Camera.TargetY)
	c.Camera.TargetZ = clampF(c.Camera.TargetZ, -40, 40, def.Camera.TargetZ)

	c.Lyrics.FontSize = clampF(c.Lyrics.FontSize, 16, 72, def.Lyrics.FontSize)
	if c.Focus.PomodoroMinutes <= 0 {
		c.Focus.PomodoroMinutes = def.Focus.PomodoroMinutes
	} else {
		c.Focus.PomodoroMinutes = clampI(c.Focus.PomodoroMinutes, 1, 120)
	}

	c.Audio.Volume = clampF(c.Audio.Volume, 0, 1, def.Audio.Volume)
	c.Audio.BeatSensitivity = clampF(c.Audio.BeatSensitivity, 0, 100, def.Audio.BeatSensitivity)
	switch c.Audio.SourceMode {
	case "demo", "file", "mic", "system":
	default:
		c.Audio.SourceMode = def.Audio.SourceMode
	}
	switch c.Audio.PlayOrder {
	case PlayOrderSequential, PlayOrderRepeatOne, PlayOrderShuffle:
	default:
		c.Audio.PlayOrder = def.Audio.PlayOrder
	}
	if len(c.Audio.Playlist) > 0 {
		seen := make(map[string]struct{}, len(c.Audio.Playlist))
		cleaned := make([]string, 0, len(c.Audio.Playlist))
		for _, p := range c.Audio.Playlist {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			p = filepath.Clean(p)
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			cleaned = append(cleaned, p)
		}
		c.Audio.Playlist = cleaned
	}
}

// GridSize derives the N×N terrain grid resolution from TerrainDensity [0..100].
func (g GroundEQConfig) GridSize() int {
	d := clampF(g.TerrainDensity, 0, 100, 32)
	return int(math.Round(96 + (224-96)*d/100))
}
