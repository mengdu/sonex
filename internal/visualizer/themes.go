package visualizer

import (
	"image"
	"math"
	"strconv"
	"strings"
)

// ThemeColors mirrors sonic-topography's ThemeColors shader uniform set.
type ThemeColors struct {
	ID            string
	Name          string
	BaseColor1    [3]float32
	BaseColor2    [3]float32
	FogColor      [3]float32
	CoolCore      [3]float32
	CoolEdge      [3]float32
	WarmCore      [3]float32
	WarmEdge      [3]float32
	RippleColor   [3]float32
	GlowIntensity float32
	IsLight       bool
}

func rgb(r, g, b float32) [3]float32 { return [3]float32{r, g, b} }

func lerp3(a, b [3]float32, t float32) [3]float32 {
	return [3]float32{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func luma3(c [3]float32) float32 {
	return c[0]*0.299 + c[1]*0.587 + c[2]*0.114
}

func hexRGB(h string) [3]float32 {
	h = strings.TrimPrefix(strings.TrimSpace(h), "#")
	if len(h) != 6 {
		return rgb(0, 0, 0)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return rgb(0, 0, 0)
	}
	return rgb(
		float32((v>>16)&0xff)/255.0,
		float32((v>>8)&0xff)/255.0,
		float32(v&0xff)/255.0,
	)
}

func hslToRGB(h, s, l float64) [3]float32 {
	h = math.Mod(math.Mod(h, 1)+1, 1)
	if s <= 0 {
		v := float32(l)
		return rgb(v, v, v)
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	hue2rgb := func(t float64) float32 {
		t = math.Mod(math.Mod(t, 1)+1, 1)
		switch {
		case t < 1.0/6.0:
			return float32(p + (q-p)*6*t)
		case t < 0.5:
			return float32(q)
		case t < 2.0/3.0:
			return float32(p + (q-p)*(2.0/3.0-t)*6)
		default:
			return float32(p)
		}
	}
	return rgb(hue2rgb(h+1.0/3.0), hue2rgb(h), hue2rgb(h-1.0/3.0))
}

func makeBuiltInTheme(id, name, bgHex, fogHex, coolHex, warmHex, accentHex string, glow float32) ThemeColors {
	base := hexRGB(bgHex)
	fog := hexRGB(fogHex)
	cool := hexRGB(coolHex)
	warm := hexRGB(warmHex)
	accent := hexRGB(accentHex)
	return ThemeColors{
		ID:            id,
		Name:          name,
		BaseColor1:    base,
		BaseColor2:    lerp3(base, rgb(1, 1, 1), 0.12),
		FogColor:      fog,
		CoolCore:      cool,
		CoolEdge:      lerp3(cool, base, 0.35),
		WarmCore:      warm,
		WarmEdge:      lerp3(warm, base, 0.35),
		RippleColor:   accent,
		GlowIntensity: glow,
		IsLight:       luma3(fog) > 0.52,
	}
}

// BuiltInThemes preserves all 13 curated themes from sonic-topography.
var BuiltInThemes = []ThemeColors{
	{
		ID:            "nocturnal",
		Name:          "Nocturnal",
		BaseColor1:    rgb(0.01, 0.02, 0.04),
		BaseColor2:    rgb(0.03, 0.05, 0.09),
		FogColor:      rgb(0.01, 0.02, 0.04),
		CoolCore:      rgb(0.0, 0.3, 1.0),
		CoolEdge:      rgb(0.6, 0.2, 1.0),
		WarmCore:      rgb(1.0, 0.2, 0.1),
		WarmEdge:      rgb(1.0, 0.6, 0.0),
		RippleColor:   rgb(0.2, 0.9, 1.0),
		GlowIntensity: 1.0,
	},
	{
		ID:            "neon-tokyo",
		Name:          "Neon Tokyo",
		BaseColor1:    rgb(0.01, 0.005, 0.02),
		BaseColor2:    rgb(0.04, 0.01, 0.06),
		FogColor:      rgb(0.01, 0.005, 0.02),
		CoolCore:      rgb(1.0, 0.1, 0.6),
		CoolEdge:      rgb(0.6, 0.1, 1.0),
		WarmCore:      rgb(0.1, 1.0, 0.8),
		WarmEdge:      rgb(0.1, 0.4, 1.0),
		RippleColor:   rgb(1.0, 1.0, 1.0),
		GlowIntensity: 1.5,
	},
	{
		ID:            "cyber-forest",
		Name:          "Cyber Forest",
		BaseColor1:    rgb(0.01, 0.02, 0.01),
		BaseColor2:    rgb(0.02, 0.05, 0.02),
		FogColor:      rgb(0.01, 0.02, 0.01),
		CoolCore:      rgb(0.1, 1.0, 0.5),
		CoolEdge:      rgb(0.05, 0.5, 0.3),
		WarmCore:      rgb(0.8, 1.0, 0.1),
		WarmEdge:      rgb(0.9, 0.5, 0.1),
		RippleColor:   rgb(0.6, 1.0, 0.3),
		GlowIntensity: 1.3,
	},
	{
		ID:            "minimal-monochrome",
		Name:          "Minimal Monochrome",
		BaseColor1:    rgb(0.02, 0.02, 0.02),
		BaseColor2:    rgb(0.06, 0.06, 0.06),
		FogColor:      rgb(0.02, 0.02, 0.02),
		CoolCore:      rgb(0.9, 0.9, 0.9),
		CoolEdge:      rgb(0.4, 0.4, 0.4),
		WarmCore:      rgb(1.0, 1.0, 1.0),
		WarmEdge:      rgb(0.7, 0.7, 0.7),
		RippleColor:   rgb(1.0, 1.0, 1.0),
		GlowIntensity: 0.8,
	},
	{
		ID:            "ink-wash",
		Name:          "Ink Wash",
		BaseColor1:    rgb(1.0, 1.0, 1.0),
		BaseColor2:    rgb(1.0, 1.0, 1.0),
		FogColor:      rgb(1.0, 1.0, 1.0),
		CoolCore:      rgb(0.0, 0.0, 0.0),
		CoolEdge:      rgb(0.35, 0.35, 0.35),
		WarmCore:      rgb(0.0, 0.0, 0.0),
		WarmEdge:      rgb(0.35, 0.35, 0.35),
		RippleColor:   rgb(0.66, 0.74, 0.76),
		GlowIntensity: 1.1,
		IsLight:       true,
	},
	makeBuiltInTheme("glacier-day", "Glacier Day", "#D8E6EA", "#E5EEF0", "#2D8EA3", "#D96F4D", "#2F5963", 0.82),
	makeBuiltInTheme("koi-pond", "Koi Pond", "#123A36", "#0F2C2A", "#55D6B2", "#F2A65A", "#C8EEE4", 1.12),
	makeBuiltInTheme("coral-reef", "Coral Reef", "#40252A", "#2F2024", "#5FCAD0", "#E8705F", "#F0B7A4", 1.08),
	makeBuiltInTheme("moss-glass", "Moss Glass", "#2E3A24", "#24301E", "#88C8A3", "#D6C36D", "#DDE8B3", 0.98),
	makeBuiltInTheme("blue-hour", "Blue Hour", "#273C55", "#1D3148", "#8BC5E7", "#F28C72", "#CFE7F4", 1.05),
	makeBuiltInTheme("porcelain-teal", "Porcelain Teal", "#DDE8E4", "#EEF4F1", "#24786F", "#B85D4D", "#4F706A", 0.78),
	makeBuiltInTheme("wine-signal", "Wine Signal", "#3A2430", "#2F202A", "#83C5BE", "#D95D73", "#F0CBD3", 1.06),
	makeBuiltInTheme("daybreak-lime", "Daybreak Lime", "#D9E7C8", "#E6EFD9", "#2A7C72", "#C65B47", "#5C6F42", 0.80),
}

// ThemeByID looks up a built-in theme by ID, falling back to Nocturnal.
func ThemeByID(id string) ThemeColors {
	for _, t := range BuiltInThemes {
		if t.ID == id {
			return t
		}
	}
	return BuiltInThemes[0]
}

// LerpTheme smoothly interpolates cur toward target.
func LerpTheme(cur *ThemeColors, target ThemeColors, alpha float32) {
	if alpha <= 0 {
		return
	}
	if alpha >= 1 {
		*cur = target
		return
	}
	cur.ID = target.ID
	cur.Name = target.Name
	cur.IsLight = target.IsLight
	cur.BaseColor1 = lerp3(cur.BaseColor1, target.BaseColor1, alpha)
	cur.BaseColor2 = lerp3(cur.BaseColor2, target.BaseColor2, alpha)
	cur.FogColor = lerp3(cur.FogColor, target.FogColor, alpha)
	cur.CoolCore = lerp3(cur.CoolCore, target.CoolCore, alpha)
	cur.CoolEdge = lerp3(cur.CoolEdge, target.CoolEdge, alpha)
	cur.WarmCore = lerp3(cur.WarmCore, target.WarmCore, alpha)
	cur.WarmEdge = lerp3(cur.WarmEdge, target.WarmEdge, alpha)
	cur.RippleColor = lerp3(cur.RippleColor, target.RippleColor, alpha)
	cur.GlowIntensity += (target.GlowIntensity - cur.GlowIntensity) * alpha
}

// ExtractedAlbumPalette mirrors albumColorTheme.ts palette extraction.
type ExtractedAlbumPalette struct {
	IsMonochromeTerrain bool
	PrimaryH            float64
	PrimaryS            float64
	PrimaryL            float64
	AccentH             float64
	AccentS             float64
	AccentL             float64
}

func rgbToHSL(r, g, b uint8) (h, s, l float64) {
	rn, gn, bn := float64(r)/255, float64(g)/255, float64(b)/255
	mx := max(rn, gn, bn)
	mn := min(rn, gn, bn)
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case rn:
		h = (gn - bn) / d
		if gn < bn {
			h += 6
		}
	case gn:
		h = (bn-rn)/d + 2
	default:
		h = (rn-gn)/d + 4
	}
	h /= 6
	return h, s, l
}

func hueDistance(h1, h2 float64) float64 {
	d := math.Abs(h1 - h2)
	return min(d, 1-d)
}

// ExtractAlbumPalette extracts dominant primary and contrasting accent hues from an image.
func ExtractAlbumPalette(img image.Image) *ExtractedAlbumPalette {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	if b.Empty() {
		return nil
	}

	const sampleSize = 48
	const bucketCount = 36
	type bucket struct {
		areaWeight float64
		pixelCount int
		sinH       float64
		cosH       float64
		sumS       float64
		sumL       float64
	}
	var buckets [bucketCount]bucket
	var totalOpaque, vividColorful int

	for sy := range sampleSize {
		py := b.Min.Y + (sy*b.Dy())/sampleSize
		for sx := range sampleSize {
			px := b.Min.X + (sx*b.Dx())/sampleSize
			r32, g32, b32, a32 := img.At(px, py).RGBA()
			if uint8(a32>>8) < 128 {
				continue
			}
			totalOpaque++
			h, s, l := rgbToHSL(uint8(r32>>8), uint8(g32>>8), uint8(b32>>8))
			if l < 0.08 || l > 0.92 || s < 0.16 {
				continue
			}
			if s >= 0.22 && l >= 0.10 && l <= 0.88 {
				vividColorful++
			}
			idx := min(bucketCount-1, int(h*bucketCount))
			skinPenalty := 1.0
			if h >= 0.038 && h <= 0.12 && s < 0.48 {
				skinPenalty = 0.45
			}
			weight := (0.7 + s*0.6) * (1 - math.Abs(l-0.48)*0.65) * skinPenalty
			ang := h * math.Pi * 2
			bk := &buckets[idx]
			bk.areaWeight += weight
			bk.pixelCount++
			bk.sinH += math.Sin(ang) * weight
			bk.cosH += math.Cos(ang) * weight
			bk.sumS += s * weight
			bk.sumL += l * weight
		}
	}

	if totalOpaque == 0 {
		return nil
	}

	findDominant := func() (h, s, l, weight float64, ok bool) {
		bestScore := 0.0
		bestCenter := 0
		for i := range bucketCount {
			prev := buckets[(i-1+bucketCount)%bucketCount]
			curr := buckets[i]
			next := buckets[(i+1)%bucketCount]
			score := curr.areaWeight + (prev.areaWeight+next.areaWeight)*0.55
			if score > bestScore {
				bestScore = score
				bestCenter = i
			}
		}
		if bestScore < 1.0 {
			return 0, 0, 0, 0, false
		}
		win := [3]int{
			(bestCenter - 1 + bucketCount) % bucketCount,
			bestCenter,
			(bestCenter + 1) % bucketCount,
		}
		var w, sH, cH, sS, sL float64
		for _, idx := range win {
			bk := buckets[idx]
			w += bk.areaWeight
			sH += bk.sinH
			cH += bk.cosH
			sS += bk.sumS
			sL += bk.sumL
		}
		ang := math.Atan2(sH, cH) / (math.Pi * 2)
		if ang < 0 {
			ang += 1
		}
		return ang, sS / w, sL / w, w, true
	}

	if float64(vividColorful)/float64(totalOpaque) < 0.18 {
		if float64(vividColorful)/float64(totalOpaque) >= 0.012 {
			h, s, l, _, ok := findDominant()
			if ok {
				return &ExtractedAlbumPalette{
					IsMonochromeTerrain: true,
					PrimaryH:            h,
					PrimaryL:            0.5,
					AccentH:             h,
					AccentS:             s,
					AccentL:             l,
				}
			}
		}
		return nil
	}

	ph, ps, pl, pw, ok := findDominant()
	if !ok || pw < 2.0 {
		return nil
	}

	offsets := []float64{120, -120, 150, -150, 180}
	const candWin = 20.0 / 360.0
	type accentCand struct {
		pixels  int
		h, s, l float64
	}
	var best *accentCand

	for _, off := range offsets {
		targetH := math.Mod(math.Mod(ph+off/360.0, 1)+1, 1)
		var cPixels int
		var cWeight, cSin, cCos, cS, cL float64
		for i := range bucketCount {
			bk := buckets[i]
			if bk.areaWeight <= 0 {
				continue
			}
			centerH := (float64(i) + 0.5) / bucketCount
			if hueDistance(centerH, targetH) <= candWin {
				cPixels += bk.pixelCount
				cWeight += bk.areaWeight
				cSin += bk.sinH
				cCos += bk.cosH
				cS += bk.sumS
				cL += bk.sumL
			}
		}
		if cPixels > 0 && cWeight > 0 {
			avgH := math.Atan2(cSin, cCos) / (math.Pi * 2)
			if avgH < 0 {
				avgH += 1
			}
			if best == nil || cPixels > best.pixels {
				best = &accentCand{pixels: cPixels, h: avgH, s: cS / cWeight, l: cL / cWeight}
			}
		}
	}

	accentH := math.Mod(ph+150.0/360.0, 1)
	accentS := min(max(ps*0.95, 0.58), 0.86)
	accentL := 0.50
	if best != nil && best.pixels >= max(4, int(float64(vividColorful)*0.02)) {
		accentH = best.h
		accentS = best.s
		accentL = best.l
	}

	return &ExtractedAlbumPalette{
		PrimaryH: ph,
		PrimaryS: ps,
		PrimaryL: pl,
		AccentH:  accentH,
		AccentS:  accentS,
		AccentL:  accentL,
	}
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// BuildDayNightAlbumTheme constructs a Day (Porcelain) or Night (Obsidian) ThemeColors from an album palette.
func BuildDayNightAlbumTheme(mode string, pal *ExtractedAlbumPalette) ThemeColors {
	if mode == "day" {
		if pal == nil || pal.IsMonochromeTerrain {
			base := hexRGB("#f7f9fb")
			warm := hexRGB("#181c22")
			cool := hexRGB("#475261")
			accent := hexRGB("#d93829")
			if pal != nil {
				l := clampF64(pal.AccentL, 0.38, 0.50)
				if pal.AccentH > 0.11 && pal.AccentH < 0.24 {
					l = 0.42
				}
				accent = hslToRGB(pal.AccentH, clampF64(pal.AccentS*1.1, 0.62, 0.88), l)
			}
			return ThemeColors{
				ID:            "adaptive-day",
				Name:          "Album Day",
				BaseColor1:    base,
				BaseColor2:    hexRGB("#edf1f5"),
				FogColor:      base,
				CoolCore:      cool,
				CoolEdge:      lerp3(cool, base, 0.45),
				WarmCore:      warm,
				WarmEdge:      lerp3(warm, base, 0.35),
				RippleColor:   accent,
				GlowIntensity: 1.0,
				IsLight:       true,
			}
		}

		base := hslToRGB(pal.PrimaryH, 0.12, 0.985)
		base2 := hslToRGB(pal.PrimaryH, 0.12, 0.955)
		peakL := clampF64(pal.PrimaryL*0.85, 0.30, 0.44)
		if pal.PrimaryH > 0.11 && pal.PrimaryH < 0.24 {
			peakL = clampF64(pal.PrimaryL*0.65, 0.28, 0.36)
		}
		peakS := clampF64(pal.PrimaryS*1.05, 0.54, 0.84)
		warm := hslToRGB(pal.PrimaryH, peakS, peakL)
		cool := hslToRGB(math.Mod(pal.PrimaryH+4.0/360.0, 1), clampF64(peakS*0.68, 0.32, 0.56), clampF64(peakL+0.18, 0.48, 0.64))
		accentL := clampF64(pal.AccentL*0.9, 0.36, 0.48)
		if pal.AccentH > 0.11 && pal.AccentH < 0.24 {
			accentL = 0.38
		}
		accent := hslToRGB(pal.AccentH, clampF64(pal.AccentS*1.05, 0.56, 0.84), accentL)
		return ThemeColors{
			ID:            "adaptive-day",
			Name:          "Album Day",
			BaseColor1:    base,
			BaseColor2:    base2,
			FogColor:      base,
			CoolCore:      cool,
			CoolEdge:      lerp3(cool, base, 0.42),
			WarmCore:      warm,
			WarmEdge:      lerp3(warm, base, 0.32),
			RippleColor:   accent,
			GlowIntensity: 1.04,
			IsLight:       true,
		}
	}

	if pal == nil || pal.IsMonochromeTerrain {
		base := hexRGB("#06080d")
		base2 := hexRGB("#0d121c")
		warm := hexRGB("#eef2f7")
		cool := hexRGB("#8896a8")
		accent := hexRGB("#f43f5e")
		if pal != nil {
			accent = hslToRGB(pal.AccentH, clampF64(pal.AccentS*1.05, 0.64, 0.90), 0.64)
		}
		return ThemeColors{
			ID:            "adaptive-night",
			Name:          "Album Night",
			BaseColor1:    base,
			BaseColor2:    base2,
			FogColor:      base,
			CoolCore:      cool,
			CoolEdge:      lerp3(cool, base, 0.45),
			WarmCore:      warm,
			WarmEdge:      hexRGB("#a0aec0"),
			RippleColor:   accent,
			GlowIntensity: 1.08,
		}
	}

	base := hslToRGB(pal.PrimaryH, 0.28, 0.032)
	base2 := hslToRGB(pal.PrimaryH, 0.30, 0.068)
	peakS := clampF64(pal.PrimaryS*1.08, 0.64, 0.90)
	peakL := clampF64(pal.PrimaryL, 0.50, 0.62)
	warm := hslToRGB(pal.PrimaryH, peakS, peakL)
	cool := hslToRGB(math.Mod(pal.PrimaryH+4.0/360.0, 1), clampF64(peakS*0.85, 0.48, 0.76), clampF64(peakL-0.14, 0.34, 0.48))
	accent := hslToRGB(pal.AccentH, clampF64(pal.AccentS*0.95, 0.56, 0.84), 0.68)
	return ThemeColors{
		ID:            "adaptive-night",
		Name:          "Album Night",
		BaseColor1:    base,
		BaseColor2:    base2,
		FogColor:      base,
		CoolCore:      cool,
		CoolEdge:      lerp3(cool, base, 0.42),
		WarmCore:      warm,
		WarmEdge:      lerp3(warm, base, 0.32),
		RippleColor:   accent,
		GlowIntensity: 1.15,
	}
}
