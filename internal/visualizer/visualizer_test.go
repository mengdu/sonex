package visualizer

import (
	"image"
	"image/color"
	"math"
	"sonex/internal/audio"
	"sonex/internal/config"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

func TestShadersCompileAndRenderPipeline(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.GroundEQ.TerrainDensity = 0 // 96x96
	r := NewRenderer(cfg)
	r.Entities.AddRipple(0, 0, 1.5, false, 0)
	r.Entities.AddMeteor(1.0, 0)
	r.Step(1.0/60.0, audio.AudioData{
		SubBass:      0.8,
		Bass:         0.7,
		LowMid:       0.4,
		Mid:          0.5,
		HighMid:      0.4,
		Presence:     0.6,
		Brilliance:   0.5,
		Air:          0.3,
		Energy:       0.6,
		KickEnvelope: 0.7,
		Smoothness:   0.7,
		Density:      0.5,
	}, cfg, false)

	// Explicitly exercise every shader pass on the CPU Kage interpreter at small resolution
	// to verify uniform types, canvas sampling, DrawInstances, and premultiplied pixel output.
	const fw, fh = 8, 8
	const sw, sh = 16, 12
	fieldCv := ui.NewCanvas(fw, fh)
	sceneCv := ui.NewCanvas(sw, sh)
	blurCv := ui.NewCanvas(sw/2, sh/2)

	eye, right, up, fwd, foc := r.Camera.Axes()
	r.fu.vals.
		Float(r.fu.time, 1.0).
		Float(r.fu.gridSize, float32(fw)).
		Float(r.fu.terrainSize, terrainBaseSize).
		Float(r.fu.maxElev, maxElevation).
		Float(r.fu.subBass, 0.8).
		Float(r.fu.bass, 0.7).
		Float(r.fu.amplitude, 1.2)

	r.tu.vals.
		Float(r.tu.time, 1.0).
		Float(r.tu.gridSize, float32(fw)).
		Float(r.tu.terrainSize, terrainBaseSize).
		Float(r.tu.maxElev, maxElevation).
		Float(r.tu.maxActiveH, 10.0).
		Float(r.tu.platterCos, 1.0).
		Float(r.tu.platterSin, 0.0).
		Vec3(r.tu.eye, eye[0], eye[1], eye[2]).
		Vec3(r.tu.right, right[0], right[1], right[2]).
		Vec3(r.tu.up, up[0], up[1], up[2]).
		Vec3(r.tu.forward, fwd[0], fwd[1], fwd[2]).
		Float(r.tu.focal, foc).
		Vec3(r.tu.fogColor, 0.01, 0.02, 0.04).
		Vec3(r.tu.coolCore, 0.0, 0.3, 1.0).
		Vec3(r.tu.warmCore, 1.0, 0.2, 0.1).
		Vec3(r.tu.rippleColor, 0.2, 0.9, 1.0).
		Float(r.tu.glowIntensity, 1.0)

	r.bu.vals.
		Float(r.bu.time, 1.0).
		Vec2(r.bu.sceneSize, float32(sw), float32(sh)).
		Vec3(r.bu.eye, eye[0], eye[1], eye[2]).
		Vec3(r.bu.right, right[0], right[1], right[2]).
		Vec3(r.bu.up, up[0], up[1], up[2]).
		Vec3(r.bu.forward, fwd[0], fwd[1], fwd[2]).
		Float(r.bu.focal, foc).
		Vec3(r.bu.fogColor, 0.01, 0.02, 0.04).
		Vec3(r.bu.rippleColor, 0.2, 0.9, 1.0).
		Float(r.bu.glowIntensity, 1.0)

	fullRects, _ := r.Entities.BuildBlockInstances(r.Camera, 1280, 800, r.PlatterAngle, r.Elapsed, cfg.GroundEQ)
	if len(fullRects) == 0 {
		t.Fatal("expected non-empty projected floating block instances at 1280x800")
	}

	// Build a close instance right in front of the camera so DrawInstances renders pixels at 16x12.
	closePos := [3]float32{eye[0] + fwd[0]*6, eye[1] + fwd[1]*6, eye[2] + fwd[2]*6}
	instRects := []ui.Rect{{X: 2, Y: 2, W: 12, H: 8}}
	instData := []float32{
		closePos[0], closePos[1], closePos[2],
		1.2, 1.2, 1.2,
		0, 0, 0, 1,
		0, 0.8, 0.42, 18.0,
		2, 2,
	}

	view := func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, bounds ui.Rect) {
			fieldCv.Draw(p, func(cp *ui.Painter) {
				fieldShader.Draw(cp, ui.Rect{W: fw, H: fh}, shader.Options{Values: r.fu.vals})
			})
			sceneCv.Draw(p, func(cp *ui.Painter) {
				terrainShader.Draw(cp, ui.Rect{W: sw, H: sh}, shader.Options{
					Values: r.tu.vals,
					Images: [4]*ui.Bitmap{fieldCv.Bitmap()},
				})
				blocksShader.DrawInstances(cp, shader.Instances{
					Rects:  instRects,
					Data:   instData,
					Stride: 16,
				}, shader.Options{Values: r.bu.vals})
			})
			blurCv.Draw(p, func(cp *ui.Painter) {
				r.lu.vals.Vec2(r.lu.dir, 1, 0)
				blurShader.Draw(cp, ui.Rect{W: sw / 2, H: sh / 2}, shader.Options{
					Values: r.lu.vals,
					Images: [4]*ui.Bitmap{sceneCv.Bitmap()},
				})
			})
			r.pu.vals.
				Float(r.pu.time, 1.0).
				Float(r.pu.opticalEnabled, 1.0).
				Float(r.pu.topZone, 0.4).
				Float(r.pu.bottomZone, 0.4).
				Float(r.pu.topBlurAmt, 0.5).
				Float(r.pu.bottomBlurAmt, 0.5).
				Float(r.pu.edgeSoftness, 0.4).
				Float(r.pu.vignette, 0.2).
				Float(r.pu.grain, 0.03)
			postShader.Draw(p, bounds, shader.Options{
				Values: r.pu.vals,
				Images: [4]*ui.Bitmap{sceneCv.Bitmap(), blurCv.Bitmap()},
			})
			r.DrawKaraokeText(p, bounds.W/2, bounds.H/2, "Hello", 10, 0.5, s.RGB(200, 200, 200), s.RGB(0, 220, 255), true)
		})
	}

	tt := ui.NewTester(view, sw, sh)
	img := tt.Image()
	if img.Bounds().Dx() != sw || img.Bounds().Dy() != sh {
		t.Fatalf("unexpected image size: %v", img.Bounds())
	}
	nonZero := false
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 0 || img.Pix[i+1] > 0 || img.Pix[i+2] > 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		t.Fatal("rendered pipeline produced completely black image")
	}
}

func TestCameraDollyZoomAndRayHit(t *testing.T) {
	cfg := config.DefaultCamera()
	cam := NewCamera(cfg, 45)
	baseEye, _, _, _, baseFoc := cam.Axes()
	baseDist := math.Hypot(float64(baseEye[0])-cfg.TargetX, math.Hypot(float64(baseEye[1])-cfg.TargetY, float64(baseEye[2])-cfg.TargetZ))

	cam.FOV = 25
	zoomEye, _, _, _, zoomFoc := cam.Axes()
	zoomDist := math.Hypot(float64(zoomEye[0])-cfg.TargetX, math.Hypot(float64(zoomEye[1])-cfg.TargetY, float64(zoomEye[2])-cfg.TargetZ))

	if zoomDist <= baseDist || zoomFoc <= baseFoc {
		t.Fatalf("expected Dolly-Zoom at narrower FOV to pull camera back and increase focal: dist %v->%v, foc %v->%v", baseDist, zoomDist, baseFoc, zoomFoc)
	}

	lx, lz, ok := cam.ScreenRayToPlatter(640, 400, 1280, 800, 0)
	if !ok || math.Abs(float64(lx)) > 30 || math.Abs(float64(lz)) > 30 {
		t.Fatalf("center click ray hit = (%v, %v, ok=%v), expected near platter center", lx, lz, ok)
	}
}

func TestAlbumPaletteExtraction(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			if x < 48 {
				img.Set(x, y, color.RGBA{R: 25, G: 110, B: 235, A: 255}) // dominant blue
			} else {
				img.Set(x, y, color.RGBA{R: 245, G: 130, B: 30, A: 255}) // contrasting orange
			}
		}
	}
	pal := ExtractAlbumPalette(img)
	if pal == nil || pal.IsMonochromeTerrain {
		t.Fatalf("expected chromatic album palette, got %+v", pal)
	}
	day := BuildDayNightAlbumTheme("day", pal)
	night := BuildDayNightAlbumTheme("night", pal)
	if !day.IsLight || night.IsLight {
		t.Fatalf("expected day.IsLight=true and night.IsLight=false, got day=%v night=%v", day.IsLight, night.IsLight)
	}
}
