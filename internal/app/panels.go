package app

import (
	"fmt"
	"math"
	"time"

	"sonex/internal/components/lucide"
	"sonex/internal/visualizer"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var bandNames = [8]string{
	"Sub Bass · Center",
	"Bass · Weight",
	"Low Mid · Waves",
	"Mid · River Flow",
	"High Mid · Spikes",
	"Presence · Flash",
	"Brilliance · Rim",
	"Air · Sparkle",
}

func (a *App) controlDrawer(bar ui.Reader[ui.TitleBar]) {
	ui.Column().
		OnPointer(func(ui.PointerEvent) {}).
		Style(s.Dynamic(func() s.Attr {
			hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
			topPad := max(48, bar.Get().Bottom+8)
			return s.Of(
				s.Position(s.Absolute), s.Top(topPad), s.Right(14), s.Bottom(86), s.Width(356),
				s.Radius(14), s.Padding(12), s.Gap(10),
				s.Background(hp.SurfaceStrong), s.BorderWidth(1), s.BorderColor(hp.Border),
				s.Cursor(s.CursorDefault),
			)
		})).
		Children(func() {
			// Drawer Header
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
				ui.Text("Studio Controls").Style(s.Dynamic(func() s.Attr {
					hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
					return s.Of(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(hp.Text))
				}))
				ui.ButtonBase().Label("Close drawer").OnClick(func() { a.drawerOpen.Set(false) }).
					Style(s.Of(s.Width(24), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center))).
					Children(func() {
						ui.Icon(lucide.IconX).Style(s.Of(s.FontSize(14), s.TextColor(s.Palette.TextMuted)))
					})
			})

			ui.Tabs(a.drawerTab, "Audio", "EQ", "Themes", "Optical", "Focus")

			ui.ScrollView().
				Label("Controls scroll").
				ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 10, ThumbWidth: 4}).
				Style(s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(0, 14, 0, 0))).
				Children(func() {
					ui.TabPanels(a.drawerTab, a.audioTab, a.eqTab, a.themesTab, a.opticalTab, a.focusTab)
				})
		})
}

func (a *App) sectionLabel(title string) {
	ui.Text(title).Style(s.Of(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted)))
}

func (a *App) sliderRow(label string, sig *ui.Signal[float64], lo, hi float64, format string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.SpaceBetween), s.Align(s.Center))).Children(func() {
			ui.Text(label).Style(s.Of(s.FontSize(12)))
			ui.Text(func() string { return fmt.Sprintf(format, sig.Get()) }).
				Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted)))
		})
		ui.Slider(sig, lo, hi).Label(label).Style(s.Width(s.Fill))
	})
}

func (a *App) audioTab() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 2))).Children(func() {
		a.sectionLabel("INPUT SOURCE")
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
			ui.Button("Built-in Demo").OnClick(func() { a.selectDemo(true) })
			ui.Button("Open Audio…").OnClick(a.pickAudioFile)
			ui.Button("System Audio").OnClick(func() { a.selectCapture(true) })
			ui.Button("Microphone").OnClick(func() { a.selectCapture(false) })
		})

		a.sectionLabel("LYRICS & COVER ART")
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
			ui.Button("Load Lyrics (.lrc)…").OnClick(a.pickLyricsFile)
			ui.Button("Load Cover Art…").OnClick(a.pickCoverFile)
		})

		a.sectionLabel("DETECTOR & LEVEL")
		a.sliderRow("Beat Sensitivity", a.beatSens, 0, 100, "%.0f%%")
		a.sliderRow("Master Volume", a.volume, 0, 1, "%.0f%%")

		// Live 8-band mini spectrum meter
		a.sectionLabel("LIVE 8-BAND SPECTRUM")
		ui.Box().
			Style(s.Of(s.Width(s.Fill), s.Height(76), s.Radius(8), s.Background(s.RGBA(0, 0, 0, 0.25)), s.BorderWidth(1), s.BorderColor(s.Palette.Border))).
			Draw(func(p *ui.Painter, bounds ui.Rect) {
				pad := float32(8)
				w := (bounds.W - pad*2) / 8
				maxH := bounds.H - pad*2
				ac := themeSwatchColor(a.renderer.CurrentTheme.RippleColor)
				for i := range 8 {
					val := float32(min(1.0, max(0.0, a.renderer.SmoothedEQ[i])))
					h := max(3, val*maxH)
					p.Fill(ui.Rect{
						X: bounds.X + pad + float32(i)*w + 3,
						Y: bounds.Y + bounds.H - pad - h,
						W: max(4, w-6),
						H: h,
					}, ac, 3)
				}
			})
	})
}

func (a *App) eqTab() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Padding(4, 2))).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.SpaceBetween), s.Align(s.Center))).Children(func() {
			a.sectionLabel("GROUND EQ BANDS")
			ui.Button("Reset EQ").OnClick(a.resetGroundEQ)
		})

		for idx := range 8 {
			i := idx
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(3))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.SpaceBetween), s.Align(s.Center))).Children(func() {
					ui.Switch(a.eqEnabled[i], bandNames[i])
					ui.Text(func() string { return fmt.Sprintf("%.0f", a.eqBands[i].Get()) }).
						Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted)))
				})
				ui.Slider(a.eqBands[i], 0, 100).Label(bandNames[i]).
					Disabled(func() bool { return !a.eqEnabled[i].Get() }).
					Style(s.Width(s.Fill))
			})
		}

		a.sectionLabel("TERRAIN & FLOATING BLOCKS")
		a.sliderRow("Motion Speed", a.motionSpeed, 0, 100, "%.0f")
		a.sliderRow("Amplitude", a.amplitude, 0, 100, "%.0f")
		a.sliderRow("Terrain Density", a.density, 0, 100, "%.0f")
		a.sliderRow("Platter Rotation", a.rotSpeed, -1.0, 1.5, "%.2f rad/s")
		ui.Switch(a.blocksEnabled, "Floating Crystal Blocks")
		a.sliderRow("Blocks Intensity", a.blocksInten, 0, 100, "%.0f")
		a.sliderRow("Blocks Count", a.blocksCount, 0, 120, "%.0f")
		a.sliderRow("Blocks Speed", a.blocksSpeed, 0, 100, "%.0f")
	})
}

func (a *App) themesTab() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Padding(4, 2))).Children(func() {
		a.sectionLabel("ADAPTIVE & ROTATION")
		ui.Switch(a.adaptiveAlbum, "Adaptive Album Cover Palette")
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
			ui.Button("Night Mode").OnClick(func() {
				a.dayNight.Set("night")
				a.adaptiveAlbum.Set(true)
			})
			ui.Button("Day Mode").OnClick(func() {
				a.dayNight.Set("day")
				a.adaptiveAlbum.Set(true)
			})
		})
		ui.Switch(a.autoRotate, "Auto-Rotate Themes")
		a.sliderRow("Rotation Interval (s)", a.rotateSeconds, 3, 120, "%.0f s")

		a.sectionLabel("BUILT-IN PALETTES")
		ui.Box().Style(s.Of(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8), s.Width(s.Fill))).Children(func() {
			for _, th := range visualizer.BuiltInThemes {
				theme := th
				ui.ButtonBase().
					Label(theme.Name).
					OnClick(func() {
						a.adaptiveAlbum.Set(false)
						a.activeThemeID.Set(theme.ID)
					}).
					Style(s.Dynamic(func() s.Attr {
						selected := !a.adaptiveAlbum.Get() && a.activeThemeID.Get() == theme.ID
						border := s.Palette.Border
						if selected {
							border = s.Palette.Accent
						}
						return s.Of(
							s.Padding(8, 10), s.Radius(8), s.Gap(6),
							s.Background(s.Palette.Surface), s.BorderWidth(1.5), s.BorderColor(border),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
							s.Cursor(s.CursorPointer),
						)
					})).
					Children(func() {
						ui.Text(theme.Name).Style(s.Of(s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true)))
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(4))).Children(func() {
							swatch(themeSwatchColor(theme.BaseColor1))
							swatch(themeSwatchColor(theme.CoolCore))
							swatch(themeSwatchColor(theme.WarmCore))
							swatch(themeSwatchColor(theme.RippleColor))
						})
					})
			}
		})
	})
}

func swatch(c s.Color) {
	ui.Box().Style(s.Of(s.Width(14), s.Height(14), s.Radius(4), s.Background(c), s.BorderWidth(0.5), s.BorderColor(s.RGBA(255, 255, 255, 0.25))))
}

func (a *App) opticalTab() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Padding(4, 2))).Children(func() {
		a.sectionLabel("OPTICAL TUNER")
		ui.Switch(a.opticalOn, "Enable Tilt-Shift & Prism")
		a.sliderRow("Dolly-Zoom FOV", a.fov, 20, 55, "%.0f°")
		a.sliderRow("Top Blur", a.topBlur, 0, 24, "%.1f px")
		a.sliderRow("Top Zone", a.topSize, 0, 90, "%.0f%%")
		a.sliderRow("Bottom Blur", a.bottomBlur, 0, 24, "%.1f px")
		a.sliderRow("Bottom Zone", a.bottomSize, 0, 90, "%.0f%%")
		a.sliderRow("Edge Softness", a.edgeSoftness, 10, 100, "%.0f%%")
		a.sliderRow("RGB Prism Dispersion", a.dispersion, 0, 100, "%.0f%%")
		a.sliderRow("Dispersion Zone", a.dispZone, 5, 85, "%.0f%%")
		a.sliderRow("Vignette", a.vignette, 0, 80, "%.0f%%")
		a.sliderRow("Film Grain", a.grain, 0, 15, "%.1f%%")

		a.sectionLabel("CAMERA PERSPECTIVE")
		a.sliderRow("Orbit Yaw", a.camYaw, -180, 180, "%.1f°")
		a.sliderRow("Orbit Pitch", a.camPitch, 5, 82, "%.1f°")
		a.sliderRow("Distance", a.camDist, 15, 220, "%.1f")
		ui.Button("Reset Camera").OnClick(a.resetCamera)
	})
}

func (a *App) focusTab() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Padding(4, 2))).Children(func() {
		a.sectionLabel("LYRICS DISPLAY")
		ui.Switch(a.lyricsVisible, "Show Lyrics")
		ui.Switch(a.karaokeOn, "Karaoke Wipe")
		a.sliderRow("Lyrics Font Size", a.lyricsSize, 16, 72, "%.0f px")

		a.sectionLabel("FOCUS CLOCK & POMODORO")
		ui.Switch(a.showClock, "Show Focus Clock")
		ui.Textf("Timer: %s", a.pomoText).Style(s.Of(s.FontSize(14), s.FontWeight(s.Bold)))
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
			ui.PrimaryButton(func() string {
				if a.pomoRunning.Get() {
					return "Pause Timer"
				}
				return "Start Timer"
			}).OnClick(func() {
				if !a.showClock.Peek() {
					a.showClock.Set(true)
				}
				a.pomoRunning.Set(!a.pomoRunning.Peek())
			})
			ui.Button("Reset 25m").OnClick(func() {
				a.pomoRunning.Set(false)
				sec := float64(a.cfg.Focus.PomodoroMinutes * 60)
				a.pomoRemaining.Set(sec)
				a.pomoText.Set(visualizer.FormatDuration(time.Duration(math.Round(sec)) * time.Second))
			})
		})
	})
}
