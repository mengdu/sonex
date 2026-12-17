package app

import (
	"math"
	"time"

	"sonex/internal/audio"
	"sonex/internal/components/lucide"
	"sonex/internal/config"
	"sonex/internal/visualizer"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) view() {
	a.uiCtx = ui.Current()
	a.registerShortcuts()
	a.wireConfigWatchers()

	bar := a.uiCtx.TitleBar()
	a.frame = ui.OnFrame(a.tick)

	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(4, 7, 13)))).Children(func() {
		// Layer 0: Full-bleed 3D GPU Visualizer
		ui.Box().
			Ref(&a.canvasEl).
			Label("Visualizer Canvas").
			Style(s.Of(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Cursor(s.CursorGrab))).
			Draw(a.drawVisualizer).
			OnPointer(a.onCanvasPointer).
			OnScroll(a.onCanvasScroll)

		// Layer 1: Focus Clock & Pomodoro Overlay (PassThrough)
		ui.Show(a.showClock, func() {
			ui.Column().
				PassThrough(true).
				Style(s.Of(
					s.Position(s.Absolute), s.Top(82), s.Left(0), s.Right(0),
					s.Align(s.Center), s.Gap(4),
				)).
				Children(func() {
					ui.Text(a.clockText).Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						return s.Of(s.FontSize(68), s.FontWeight(s.Bold), s.TextColor(hp.Text))
					}))
					ui.Textf("Pomodoro · %s", a.pomoText).Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						return s.Of(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(hp.Muted))
					}))
				})
		})

		// Layer 1b: 2D Karaoke Lyrics Overlay (PassThrough)
		ui.Show(a.lyricsVisible, func() {
			ui.Box().
				Ref(&a.lyricsEl).
				PassThrough(true).
				Style(s.Of(
					s.Position(s.Absolute), s.Bottom(98), s.Left(48), s.Right(48), s.Height(78),
				)).
				Draw(a.drawLyrics)
		})

		// Layer 2: Top Draggable Title Bar Overlay
		ui.Row().
			PassThrough(true).
			Style(s.Dynamic(func() s.Attr {
				b := bar.Get()
				h := max(b.Height, 42)
				return s.Of(
					s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(h),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
					s.Padding(0, max(14, b.Right+10), 0, max(14, b.Left+8)),
				)
			})).
			Children(func() {
				// Drag region beside the window buttons and About menu.
				ui.Box().DragWindow().Style(s.Of(s.Grow(1), s.Height(36)))
				a.hudIconPill("About Sonex", lucide.IconMenu, "About Sonex", nil, nil).Menu(a.aboutMenu)
			})

		// Layer 3: Compact Bottom Dock Bar
		ui.Row().
			Style(s.Of(
				s.Position(s.Absolute), s.Bottom(18), s.Left(24), s.Right(24),
				s.Justify(s.Center), s.Align(s.Center),
			)).
			PassThrough(true).
			Children(func() {
				a.bottomDockBar()
			})

		// Status Toast Pill (errors / loaded confirmations)
		ui.Show(func() bool { return a.statusMsg.Get() != "" }, func() {
			ui.Row().
				Style(s.Dynamic(func() s.Attr {
					hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
					rightOffset := 20
					if a.drawerOpen.Get() || a.playlistOpen.Get() {
						rightOffset = 382
					}
					return s.Of(
						s.Position(s.Absolute), s.Top(52), s.Right(rightOffset),
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
						s.Padding(6, 12), s.Radius(10),
						s.Background(hp.SurfaceStrong), s.BorderWidth(1), s.BorderColor(hp.Border),
					)
				})).
				Children(func() {
					ui.Text(a.statusMsg).Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						return s.Of(s.FontSize(12), s.TextColor(hp.Text))
					}))
					ui.ButtonBase().Label("Dismiss status").OnClick(func() { a.statusMsg.Set("") }).Children(func() {
						ui.Icon(lucide.IconX).Style(s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted)))
					})
				})
		})

		// Layer 4: Collapsible Right Control Drawer
		ui.Show(a.drawerOpen, func() {
			a.controlDrawer(bar)
		})

		// Layer 4b: Collapsible Right Music Playlist Drawer
		ui.Show(a.playlistOpen, func() {
			a.playlistDrawer(bar)
		})
	})
}

func (a *App) hudIconPill(label string, ico *ui.SVG, tip string, onClick func(), active *ui.Signal[bool]) ui.Element {
	var isActive func() bool
	if active != nil {
		isActive = active.Get
	}
	return a.hudDynamicIconPill(label, func() *ui.SVG { return ico }, func() string { return tip }, onClick, isActive)
}

func (a *App) hudDynamicIconPill(label string, ico func() *ui.SVG, tip func() string, onClick func(), active func() bool) ui.Element {
	return ui.ButtonBase().
		Label(label).
		Tooltip(tip).
		OnClick(onClick).
		Style(s.Dynamic(func() s.Attr {
			hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
			bg := hp.Surface
			border := hp.Border
			if active != nil && active() {
				bg = hp.Accent.Alpha(0.22)
				border = hp.Accent.Alpha(0.55)
			}
			return s.Of(
				s.Width(30), s.Height(30), s.Radius(999),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
				s.Hover(s.Background(hp.SurfaceStrong)),
				s.Cursor(s.CursorPointer),
			)
		})).
		Children(func() {
			ui.Icon(ico).Style(s.Dynamic(func() s.Attr {
				hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
				return s.Of(s.FontSize(14), s.TextColor(hp.Text))
			}))
		})
}

func (a *App) bottomDockBar() {
	ui.Row().
		OnPointer(func(ui.PointerEvent) {}).
		Style(s.Dynamic(func() s.Attr {
			hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
			return s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
				s.Padding(8, 14), s.Radius(16), s.MaxWidth(920), s.Width(s.Fill),
				s.Background(hp.SurfaceStrong), s.BorderWidth(1), s.BorderColor(hp.Border),
				s.Cursor(s.CursorDefault),
			)
		})).
		Children(func() {
			// Play / Pause button
			ui.ButtonBase().
				Label("Play or Pause").
				Tooltip("Play / Pause (Space)").
				OnClick(a.togglePlay).
				Style(s.Dynamic(func() s.Attr {
					hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
					return s.Of(
						s.Width(34), s.Height(34), s.Radius(999), s.NoShrink(true),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(hp.Accent), s.Cursor(s.CursorPointer),
					)
				})).
				Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.playing.Get() {
							return lucide.IconPause
						}
						return lucide.IconPlay
					}).Style(s.Of(s.FontSize(15), s.TextColor(s.RGB(10, 14, 22))))
				})

			// Track & Seek / Live meter column
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(140), s.Gap(4))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Text(a.trackTitle).Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						return s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(hp.Text), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
					}))
					ui.Text(a.timeText).Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						return s.Of(s.FontSize(11), s.TextColor(hp.Muted), s.SingleLine(true), s.NoShrink(true))
					}))
				})

				seekEl := ui.SliderBase(a.seekFrac, 0.0, 1.0).
					Label("Seek").
					Style(s.Of(s.Width(s.Fill), s.Height(10), s.Cursor(s.CursorPointer))).
					OnPointer(func(ev ui.PointerEvent) {
						switch ev.Kind {
						case ui.PointerPress:
							if ev.Button == 0 {
								a.seeking = true
							}
						case ui.PointerRelease:
							if a.seeking {
								a.seeking = false
								dur := a.audioCtrl.Duration()
								if dur > 0 {
									a.audioCtrl.Seek(time.Duration(a.seekFrac.Peek() * float64(dur)))
								}
							}
						case ui.PointerCancel:
							a.seeking = false
						}
					}).
					Draw(func(p *ui.Painter, bounds ui.Rect) {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Peek()))
						trackY := bounds.Y + bounds.H/2 - 2
						p.Fill(ui.Rect{X: bounds.X, Y: trackY, W: bounds.W, H: 4}, hp.Border, 2)
						frac := float32(max(0, min(1, a.seekFrac.Peek())))
						if w := bounds.W * frac; w > 0 {
							p.Fill(ui.Rect{X: bounds.X, Y: trackY, W: w, H: 4}, hp.Accent, 2)
						}
					})
				ui.Effect(func() {
					a.seekFrac.Get()
					a.activeThemeID.Get()
					seekEl.Repaint()
				})
			})

			// Volume icon + slider
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
				ui.ButtonBase().Label("Mute").Tooltip("Mute (M)").OnClick(a.toggleMute).Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.muted.Get() || a.volume.Get() <= 0.01 {
							return lucide.IconVolumeX
						}
						return lucide.IconVolume2
					}).Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						return s.Of(s.FontSize(14), s.TextColor(hp.Muted))
					}))
				})
				ui.Slider(a.volume, 0, 1).Label("Volume").Style(s.Width(76))
			})

			// Right action pills (Play Order, Music Playlist, Reset Camera, Controls)
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
				a.hudDynamicIconPill(
					"Play Order",
					func() *ui.SVG {
						switch a.playOrder.Get() {
						case config.PlayOrderRepeatOne:
							return lucide.IconRepeat1
						case config.PlayOrderShuffle:
							return lucide.IconShuffle
						default:
							return lucide.IconRepeat
						}
					},
					func() string {
						switch a.playOrder.Get() {
						case config.PlayOrderRepeatOne:
							return "Play Order: Repeat One (S)"
						case config.PlayOrderShuffle:
							return "Play Order: Shuffle (S)"
						default:
							return "Play Order: Sequential (S)"
						}
					},
					a.cyclePlayOrder,
					func() bool { return a.playOrder.Get() != config.PlayOrderSequential },
				)
				a.hudIconPill("Playlist", lucide.IconListMusic, "Music Playlist (P)", a.togglePlaylist, a.playlistOpen)
				a.hudIconPill("Reset Camera", lucide.IconRotateCcw, "Reset Camera (R)", a.resetCamera, nil)
				a.hudIconPill("Controls", lucide.IconSettings2, "Toggle Controls (Tab)", func() {
					a.toggleDrawer(-1)
				}, a.drawerOpen)
			})
		})
}

func (a *App) cycleTheme() {
	cur := a.activeThemeID.Peek()
	idx := 0
	for i, th := range visualizer.BuiltInThemes {
		if th.ID == cur {
			idx = (i + 1) % len(visualizer.BuiltInThemes)
			break
		}
	}
	a.adaptiveAlbum.Set(false)
	a.activeThemeID.Set(visualizer.BuiltInThemes[idx].ID)
}

func (a *App) tick(f ui.Frame) bool {
	dt := f.Delta.Seconds()
	if dt <= 0 || dt > 0.1 {
		dt = 1.0 / 60.0
	}

	// 1. Sample synced PCM & run FFT + Beat DSP.
	playing := a.audioCtrl.Playing()
	hasPCM := a.audioCtrl.ReadAnalysisSamples(a.pcmScratch)
	data := a.audioEng.Step(a.pcmScratch, playing && hasPCM, dt)

	// 2. Step visual renderer.
	reduce := false
	if a.uiCtx != nil {
		reduce = a.uiCtx.Preferences().ReduceMotion
	}
	a.renderer.Step(dt, data, a.cfg, reduce)

	// 3. Auto-rotate theme if enabled.
	if a.cfg.Theme.AutoRotate {
		if a.lastRotateTime.IsZero() {
			a.lastRotateTime = time.Now()
		} else if time.Since(a.lastRotateTime) >= time.Duration(a.cfg.Theme.RotateSeconds)*time.Second {
			a.lastRotateTime = time.Now()
			a.cycleTheme()
		}
	}

	// 4. Sync playback progress, lyrics, and clock/pomodoro.
	mode := a.audioCtrl.Mode()
	if mode == audio.ModeDemo || mode == audio.ModeFile {
		pos := a.audioCtrl.Position()
		dur := a.audioCtrl.Duration()
		if a.seeking && dur > 0 {
			pos = time.Duration(a.seekFrac.Peek() * float64(dur))
		} else if dur > 0 {
			a.seekFrac.Set(min(1.0, max(0.0, pos.Seconds()/dur.Seconds())))
		} else {
			a.seekFrac.Set(0)
		}
		a.timeText.Set(visualizer.FormatDuration(pos) + " / " + visualizer.FormatDuration(dur))
		lines := a.audioCtrl.Lyrics()
		if len(lines) > 0 {
			_, line, prog := audio.ActiveLyric(lines, pos.Seconds())
			a.activeLyric.Set(line.Text)
			a.activeTrans.Set(line.Translation)
			a.lyricProgress.Set(prog)
		} else {
			a.activeLyric.Set("")
			a.activeTrans.Set("")
		}
	} else {
		a.timeText.Set("LIVE")
		a.seekFrac.Set(0)
		a.activeLyric.Set("")
		a.activeTrans.Set("")
	}
	a.playing.Set(playing)

	if a.showClock.Peek() {
		a.clockText.Set(time.Now().Format("15:04"))
		if a.pomoRunning.Peek() {
			rem := a.pomoRemaining.Peek() - dt
			if rem <= 0 {
				rem = 0
				a.pomoRunning.Set(false)
			}
			a.pomoRemaining.Set(rem)
			a.pomoText.Set(visualizer.FormatDuration(time.Duration(rem) * time.Second))
		}
	}

	a.canvasEl.Repaint()
	if a.lyricsVisible.Peek() {
		a.lyricsEl.Repaint()
	}
	return !a.closed
}

func (a *App) drawVisualizer(p *ui.Painter, bounds ui.Rect) {
	a.renderer.Draw(p, bounds, a.cfg)
}

func (a *App) drawLyrics(p *ui.Painter, bounds ui.Rect) {
	text := a.activeLyric.Peek()
	if text == "" {
		return
	}
	prog := a.lyricProgress.Peek()
	fontSize := float32(a.lyricsSize.Peek())
	th := a.renderer.CurrentTheme
	var baseCol, activeCol s.Color
	if th.IsLight {
		baseCol = s.RGBA(24, 30, 42, 0.72)
	} else {
		baseCol = s.RGBA(225, 232, 245, 0.65)
	}
	activeCol = themeSwatchColor(th.RippleColor)
	a.renderer.DrawKaraokeText(p, bounds.X+bounds.W*0.5, bounds.Y+4, text, fontSize, prog, baseCol, activeCol, a.karaokeOn.Peek())

	if trans := a.activeTrans.Peek(); trans != "" {
		l := p.ShapeText(trans, s.Of(s.FontSize(max(13, fontSize*0.52))), 0)
		p.Text(l, bounds.X+(bounds.W-l.Width)*0.5, bounds.Y+fontSize+16, baseCol)
	}
}

func (a *App) onCanvasPointer(ev ui.PointerEvent) {
	now := time.Now()
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		a.renderer.Camera.CancelGlide()
		a.pointerDown = true
		a.pointerMoved = false
		a.downTime = now
		a.downX, a.downY = ev.X, ev.Y
		a.lastX, a.lastY = ev.X, ev.Y
		a.lastMoveTime = now
		a.renderer.Camera.SpinYaw = 0
		a.renderer.Camera.SpinPitch = 0

	case ui.PointerMove:
		if !a.pointerDown {
			return
		}
		dx := ev.X - a.lastX
		dy := ev.Y - a.lastY
		if math.Hypot(float64(ev.X-a.downX), float64(ev.Y-a.downY)) > 4.0 {
			a.pointerMoved = true
		}
		dt := max(now.Sub(a.lastMoveTime).Seconds(), 1.0/240.0)
		dYaw := -float64(dx) * 0.28
		dPitch := float64(dy) * 0.22
		a.renderer.Camera.Yaw += dYaw
		for a.renderer.Camera.Yaw > 180 {
			a.renderer.Camera.Yaw -= 360
		}
		for a.renderer.Camera.Yaw < -180 {
			a.renderer.Camera.Yaw += 360
		}
		a.renderer.Camera.Pitch = max(5, min(82, a.renderer.Camera.Pitch+dPitch))

		k := min(1.0, dt/0.06)
		a.renderer.Camera.SpinYaw += (dYaw/dt - a.renderer.Camera.SpinYaw) * k
		a.renderer.Camera.SpinPitch += (dPitch/dt - a.renderer.Camera.SpinPitch) * k
		a.lastX, a.lastY = ev.X, ev.Y
		a.lastMoveTime = now

	case ui.PointerRelease, ui.PointerCancel:
		if !a.pointerDown {
			return
		}
		a.pointerDown = false
		if !a.pointerMoved && ev.Kind == ui.PointerRelease {
			b := a.canvasEl.Bounds()
			if lx, lz, ok := a.renderer.Camera.ScreenRayToPlatter(ev.X, ev.Y, b.W, b.H, a.renderer.PlatterAngle); ok {
				heldSec := now.Sub(a.downTime).Seconds()
				strength := float32(min(3.0, 0.35+heldSec*2.6))
				a.renderer.Entities.AddRipple(lx, lz, strength, false, a.renderer.Elapsed)
			}
		} else {
			if now.Sub(a.lastMoveTime) > 80*time.Millisecond {
				a.renderer.Camera.SpinYaw = 0
				a.renderer.Camera.SpinPitch = 0
			}
			a.cfg.Camera = a.renderer.Camera.ToConfig()
			a.camYaw.Set(a.cfg.Camera.Yaw)
			a.camPitch.Set(a.cfg.Camera.Pitch)
			a.save()
		}
	}
}

func (a *App) onCanvasScroll(ev ui.ScrollEvent) bool {
	_, dy := ev.Distance()
	if dy == 0 {
		return false
	}
	a.renderer.Camera.CancelGlide()
	a.renderer.Camera.Distance = max(15, min(220, a.renderer.Camera.Distance*math.Exp(float64(dy)*0.0025)))
	a.cfg.Camera.Distance = a.renderer.Camera.Distance
	a.camDist.Set(a.cfg.Camera.Distance)
	a.save()
	return true
}

func (a *App) wireConfigWatchers() {
	ui.Watch(func() string { return a.activeThemeID.Get() }, func(v, _ string) {
		a.cfg.Theme.ActiveID = v
		syncWindowTheme(visualizer.ThemeByID(v).IsLight)
		a.save()
	})
	ui.Watch(func() bool { return a.adaptiveAlbum.Get() }, func(v, _ bool) {
		a.cfg.Theme.AdaptiveAlbum = v
		a.save()
	})
	ui.Watch(func() string { return a.dayNight.Get() }, func(v, _ string) {
		a.cfg.Theme.DayNight = v
		a.save()
	})
	ui.Watch(func() bool { return a.autoRotate.Get() }, func(v, _ bool) {
		a.cfg.Theme.AutoRotate = v
		a.lastRotateTime = time.Now()
		a.save()
	})
	ui.Watch(func() float64 { return a.rotateSeconds.Get() }, func(v, _ float64) {
		a.cfg.Theme.RotateSeconds = int(math.Round(v))
		a.save()
	})

	for idx := range 8 {
		i := idx
		ui.Watch(func() float64 { return a.eqBands[i].Get() }, func(v, _ float64) {
			a.cfg.GroundEQ.Bands[i] = v
			a.save()
		})
		ui.Watch(func() bool { return a.eqEnabled[i].Get() }, func(v, _ bool) {
			a.cfg.GroundEQ.EnabledBands[i] = v
			a.save()
		})
	}

	ui.Watch(func() float64 { return a.motionSpeed.Get() }, func(v, _ float64) { a.cfg.GroundEQ.MotionSpeed = v; a.save() })
	ui.Watch(func() float64 { return a.amplitude.Get() }, func(v, _ float64) { a.cfg.GroundEQ.Amplitude = v; a.save() })
	ui.Watch(func() float64 { return a.density.Get() }, func(v, _ float64) { a.cfg.GroundEQ.TerrainDensity = v; a.save() })
	ui.Watch(func() float64 { return a.rotSpeed.Get() }, func(v, _ float64) { a.cfg.GroundEQ.RotationSpeed = v; a.save() })
	ui.Watch(func() bool { return a.blocksEnabled.Get() }, func(v, _ bool) { a.cfg.GroundEQ.FloatingBlocksEnabled = v; a.save() })
	ui.Watch(func() float64 { return a.blocksInten.Get() }, func(v, _ float64) { a.cfg.GroundEQ.FloatingBlockIntensity = v; a.save() })
	ui.Watch(func() float64 { return a.blocksCount.Get() }, func(v, _ float64) { a.cfg.GroundEQ.FloatingBlockCount = int(math.Round(v)); a.save() })
	ui.Watch(func() float64 { return a.blocksSpeed.Get() }, func(v, _ float64) { a.cfg.GroundEQ.FloatingBlockSpeed = v; a.save() })

	ui.Watch(func() bool { return a.opticalOn.Get() }, func(v, _ bool) { a.cfg.Optical.Enabled = v; a.save() })
	ui.Watch(func() float64 { return a.fov.Get() }, func(v, _ float64) { a.cfg.Optical.FOV = v; a.save() })
	ui.Watch(func() float64 { return a.topBlur.Get() }, func(v, _ float64) { a.cfg.Optical.TopBlur = v; a.save() })
	ui.Watch(func() float64 { return a.topSize.Get() }, func(v, _ float64) { a.cfg.Optical.TopSize = v; a.save() })
	ui.Watch(func() float64 { return a.bottomBlur.Get() }, func(v, _ float64) { a.cfg.Optical.BottomBlur = v; a.save() })
	ui.Watch(func() float64 { return a.bottomSize.Get() }, func(v, _ float64) { a.cfg.Optical.BottomSize = v; a.save() })
	ui.Watch(func() float64 { return a.edgeSoftness.Get() }, func(v, _ float64) { a.cfg.Optical.EdgeSoftness = v; a.save() })
	ui.Watch(func() float64 { return a.dispersion.Get() }, func(v, _ float64) { a.cfg.Optical.Dispersion = v; a.save() })
	ui.Watch(func() float64 { return a.dispZone.Get() }, func(v, _ float64) { a.cfg.Optical.DispersionZone = v; a.save() })
	ui.Watch(func() float64 { return a.vignette.Get() }, func(v, _ float64) { a.cfg.Optical.Vignette = v; a.save() })
	ui.Watch(func() float64 { return a.grain.Get() }, func(v, _ float64) { a.cfg.Optical.Grain = v; a.save() })

	ui.Watch(func() float64 { return a.camYaw.Get() }, func(v, _ float64) {
		a.cfg.Camera.Yaw = v
		if !a.renderer.Camera.IsGliding() {
			a.renderer.Camera.Yaw = v
		}
		a.save()
	})
	ui.Watch(func() float64 { return a.camPitch.Get() }, func(v, _ float64) {
		a.cfg.Camera.Pitch = v
		if !a.renderer.Camera.IsGliding() {
			a.renderer.Camera.Pitch = v
		}
		a.save()
	})
	ui.Watch(func() float64 { return a.camDist.Get() }, func(v, _ float64) {
		a.cfg.Camera.Distance = v
		if !a.renderer.Camera.IsGliding() {
			a.renderer.Camera.Distance = v
		}
		a.save()
	})

	ui.Watch(func() float64 { return a.volume.Get() }, func(v, _ float64) {
		a.cfg.Audio.Volume = v
		a.audioCtrl.SetVolume(v)
		a.muted.Set(v <= 0.01)
		a.save()
	})
	ui.Watch(func() float64 { return a.beatSens.Get() }, func(v, _ float64) {
		a.cfg.Audio.BeatSensitivity = v
		a.audioEng.SetBeatSensitivity(v)
		a.save()
	})
	ui.Watch(func() bool { return a.lyricsVisible.Get() }, func(v, _ bool) { a.cfg.Lyrics.Visible = v; a.save() })
	ui.Watch(func() float64 { return a.lyricsSize.Get() }, func(v, _ float64) { a.cfg.Lyrics.FontSize = v; a.save() })
	ui.Watch(func() bool { return a.karaokeOn.Get() }, func(v, _ bool) { a.cfg.Lyrics.KaraokeEnabled = v; a.save() })
	ui.Watch(func() bool { return a.showClock.Get() }, func(v, _ bool) { a.cfg.Focus.ShowClock = v; a.save() })
}
