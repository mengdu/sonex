package app

import (
	"sonex/internal/visualizer"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type hudPalette struct {
	Surface       s.Color
	SurfaceStrong s.Color
	Border        s.Color
	Text          s.Color
	Muted         s.Color
	Accent        s.Color
	IsLight       bool
}

func resolveHUDPalette(th visualizer.ThemeColors) hudPalette {
	accent := s.RGB(
		uint8(min(255, max(0, th.RippleColor[0]*255))),
		uint8(min(255, max(0, th.RippleColor[1]*255))),
		uint8(min(255, max(0, th.RippleColor[2]*255))),
	)
	if th.IsLight {
		return hudPalette{
			Surface:       s.RGBA(255, 255, 255, 0.78),
			SurfaceStrong: s.RGBA(248, 250, 252, 0.92),
			Border:        s.RGBA(15, 23, 42, 0.14),
			Text:          s.RGB(20, 26, 36),
			Muted:         s.RGBA(51, 65, 85, 0.78),
			Accent:        accent,
			IsLight:       true,
		}
	}
	return hudPalette{
		Surface:       s.RGBA(12, 16, 26, 0.74),
		SurfaceStrong: s.RGBA(14, 19, 30, 0.90),
		Border:        s.RGBA(255, 255, 255, 0.12),
		Text:          s.RGB(238, 244, 252),
		Muted:         s.RGBA(175, 190, 212, 0.76),
		Accent:        accent,
		IsLight:       false,
	}
}

func themeSwatchColor(c [3]float32) s.Color {
	return s.RGB(
		uint8(min(255, max(0, c[0]*255))),
		uint8(min(255, max(0, c[1]*255))),
		uint8(min(255, max(0, c[2]*255))),
	)
}

func syncWindowTheme(isLight bool) {
	if isLight {
		ui.Current().SetTheme(ui.LightTheme())
	} else {
		ui.Current().SetTheme(ui.DarkTheme())
	}
}
