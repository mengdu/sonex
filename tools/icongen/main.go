package main

import (
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
)

func currentDir() string {
	_, filename, _, _ := runtime.Caller(1)
	return filepath.Dir(filename)
}

func sampleBilinear(src image.Image, u, v float64) (r, g, b float64) {
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	fx := u*float64(w) - 0.5
	fy := v*float64(h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	dx := fx - float64(x0)
	dy := fy - float64(y0)
	at := func(x, y int) color.NRGBA {
		cx := min(max(x, 0), w-1) + sb.Min.X
		cy := min(max(y, 0), h-1) + sb.Min.Y
		return color.NRGBAModel.Convert(src.At(cx, cy)).(color.NRGBA)
	}
	c00, c10 := at(x0, y0), at(x0+1, y0)
	c01, c11 := at(x0, y0+1), at(x0+1, y0+1)
	lerp := func(a, b uint8, t float64) float64 {
		return float64(a) + (float64(b)-float64(a))*t
	}
	topR, botR := lerp(c00.R, c10.R, dx), lerp(c01.R, c11.R, dx)
	topG, botG := lerp(c00.G, c10.G, dx), lerp(c01.G, c11.G, dx)
	topB, botB := lerp(c00.B, c10.B, dx), lerp(c01.B, c11.B, dx)
	return topR + (botR-topR)*dy, topG + (botG-topG)*dy, topB + (botB-topB)*dy
}

func main() {
	srcPath := filepath.Join(currentDir(), "logo_source.jpg")
	f, err := os.Open(srcPath)
	if err != nil {
		log.Fatalf("open logo source %s: %v", srcPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		log.Fatalf("decode logo source %s: %v", srcPath, err)
	}

	const (
		size   = 1024
		inset  = 100.0
		radius = 185.0
		inner  = size - 2*inset
	)

	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	half := size / 2.0
	boxHalf := half - inset - radius

	for y := range size {
		for x := range size {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			qx := math.Abs(fx-half) - boxHalf
			qy := math.Abs(fy-half) - boxHalf
			d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - radius
			alpha := math.Min(math.Max(0.5-d, 0), 1)
			if alpha <= 0 {
				continue
			}

			u := (fx - inset) / inner
			v := (fy - inset) / inner
			r, g, b := sampleBilinear(src, u, v)

			// Subtle inner luminous glass rim along the outer edge of the squircle.
			if d > -2.5 {
				rim := 0.16 * (1.0 - math.Min(math.Max((-0.5-d)/2.0, 0), 1))
				r = r*(1-rim) + 180*rim
				g = g*(1-rim) + 235*rim
				b = b*(1-rim) + 255*rim
			}

			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(min(max(r, 0), 255))),
				G: uint8(math.Round(min(max(g, 0), 255))),
				B: uint8(math.Round(min(max(b, 0), 255))),
				A: uint8(math.Round(alpha * 255)),
			})
		}
	}

	outPath := filepath.Join(currentDir(), "../../resources/icon.png")
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		log.Fatal(err)
	}
	out, err := os.Create(outPath)
	if err != nil {
		log.Fatal(err)
	}
	defer out.Close()

	if err := png.Encode(out, dst); err != nil {
		log.Fatal(err)
	}
}
