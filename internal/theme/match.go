package theme

import (
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"sort"

	_ "golang.org/x/image/webp"
)

// Lab represents a color in the perceptually uniform CIE L*a*b* color space (D65).
type Lab struct {
	L float64
	A float64
	B float64
}

// Chroma returns the C*ab chromaticity magnitude of a Lab color.
func (c Lab) Chroma() float64 {
	return math.Hypot(c.A, c.B)
}

// RGBToLab converts an 8-bit sRGB color to CIE L*a*b* (D65 illuminant).
func RGBToLab(r, g, b uint8) Lab {
	lr := srgbToLinear(float64(r) / 255.0)
	lg := srgbToLinear(float64(g) / 255.0)
	lb := srgbToLinear(float64(b) / 255.0)

	// sRGB to CIE XYZ (D65)
	x := 0.4124564*lr + 0.3575761*lg + 0.1804375*lb
	y := 0.2126729*lr + 0.7151522*lg + 0.0721750*lb
	z := 0.0193339*lr + 0.1191920*lg + 0.9503041*lb

	// Reference white D65
	fx := labF(x / 0.95047)
	fy := labF(y / 1.00000)
	fz := labF(z / 1.08883)

	return Lab{
		L: 116.0*fy - 16.0,
		A: 500.0 * (fx - fy),
		B: 200.0 * (fy - fz),
	}
}

// HexToLab parses a hex color and converts it to Lab.
func HexToLab(hex string) (Lab, error) {
	r, g, b, err := ParseRGB(hex)
	if err != nil {
		return Lab{}, err
	}
	return RGBToLab(r, g, b), nil
}

// DeltaE computes the Euclidean CIE76 distance between two Lab colors.
func DeltaE(c1, c2 Lab) float64 {
	dL := c1.L - c2.L
	dA := c1.A - c2.A
	dB := c1.B - c2.B
	return math.Sqrt(dL*dL + dA*dA + dB*dB)
}

func weightedLabDist(c1, c2 Lab, lWeight, cWeight float64) float64 {
	dL := (c1.L - c2.L) * lWeight
	dA := (c1.A - c2.A) * cWeight
	dB := (c1.B - c2.B) * cWeight
	return math.Sqrt(dL*dL + dA*dA + dB*dB)
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func labF(t float64) float64 {
	const delta = 6.0 / 29.0
	if t > delta*delta*delta {
		return math.Cbrt(t)
	}
	return t/(3.0*delta*delta) + 4.0/29.0
}

// ImageProfile summarizes the color characteristics extracted from a wallpaper.
type ImageProfile struct {
	Width        int
	Height       int
	AvgLab       Lab
	AvgHex       string
	DarkLab      Lab
	DarkHex      string
	DominantLab  Lab
	DominantHex  string
	Palette      []string // Up to 4 representative hex swatches
	MeanChroma   float64
	IsMonochrome bool
}

// MatchResult contains the best-matching theme and diagnostic info from wallpaper analysis.
type MatchResult struct {
	Theme    Theme
	Distance float64
	Profile  ImageProfile
}

type colorBucket struct {
	count int
	sumR  float64
	sumG  float64
	sumB  float64
}

type bucketSample struct {
	lab   Lab
	hex   string
	count int
	score float64
}

// AnalyzeImage decodes an image and computes its average, dark-tone, and dominant colors.
func AnalyzeImage(path string) (ImageProfile, error) {
	f, err := os.Open(path)
	if err != nil {
		return ImageProfile{}, fmt.Errorf("open image %s: %w", path, err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return ImageProfile{}, fmt.Errorf("decode image %s: %w", path, err)
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return ImageProfile{}, fmt.Errorf("image %s has invalid dimensions %dx%d", path, w, h)
	}

	// Stride down to roughly 128x128 samples for fast, low-memory analysis.
	stepX := maxInt(1, w/128)
	stepY := maxInt(1, h/128)

	var buckets [16 * 16 * 16]colorBucket
	var (
		totalCount int
		sumR       float64
		sumG       float64
		sumB       float64
		sumChroma  float64
		chromHigh  int
	)

	type darkCandidate struct {
		l float64
		r uint8
		g uint8
		b uint8
	}
	samples := make([]darkCandidate, 0, (w/stepX+1)*(h/stepY+1))

	for y := bounds.Min.Y; y < bounds.Max.Y; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X; x += stepX {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0x1000 {
				continue
			}
			r := uint8(r16 >> 8)
			g := uint8(g16 >> 8)
			b := uint8(b16 >> 8)

			lab := RGBToLab(r, g, b)
			chroma := lab.Chroma()

			totalCount++
			sumR += float64(r)
			sumG += float64(g)
			sumB += float64(b)
			sumChroma += chroma
			if chroma >= 14.0 {
				chromHigh++
			}

			idx := (int(r>>4) << 8) | (int(g>>4) << 4) | int(b>>4)
			bk := &buckets[idx]
			bk.count++
			bk.sumR += float64(r)
			bk.sumG += float64(g)
			bk.sumB += float64(b)

			samples = append(samples, darkCandidate{l: lab.L, r: r, g: g, b: b})
		}
	}

	if totalCount == 0 {
		return ImageProfile{}, fmt.Errorf("image %s contains no opaque pixels", path)
	}

	avgR := clampU8(sumR / float64(totalCount))
	avgG := clampU8(sumG / float64(totalCount))
	avgB := clampU8(sumB / float64(totalCount))
	avgLab := RGBToLab(avgR, avgG, avgB)
	avgHex := fmt.Sprintf("#%02x%02x%02x", avgR, avgG, avgB)

	// Compute the average color of the darker half of pixels for background mood matching.
	sort.Slice(samples, func(i, j int) bool {
		return samples[i].l < samples[j].l
	})
	darkN := maxInt(1, len(samples)/2)
	var dSumR, dSumG, dSumB float64
	for i := 0; i < darkN; i++ {
		dSumR += float64(samples[i].r)
		dSumG += float64(samples[i].g)
		dSumB += float64(samples[i].b)
	}
	darkR := clampU8(dSumR / float64(darkN))
	darkG := clampU8(dSumG / float64(darkN))
	darkB := clampU8(dSumB / float64(darkN))
	darkLab := RGBToLab(darkR, darkG, darkB)
	darkHex := fmt.Sprintf("#%02x%02x%02x", darkR, darkG, darkB)

	meanChroma := sumChroma / float64(totalCount)
	chromRatio := float64(chromHigh) / float64(totalCount)
	isMono := meanChroma < 8.5 && chromRatio < 0.08

	// Rank quantized buckets by chroma-boosted prominence for dominant color & swatch extraction.
	var ranked []bucketSample
	for i := range buckets {
		bk := &buckets[i]
		if bk.count == 0 {
			continue
		}
		r := clampU8(bk.sumR / float64(bk.count))
		g := clampU8(bk.sumG / float64(bk.count))
		b := clampU8(bk.sumB / float64(bk.count))
		lab := RGBToLab(r, g, b)
		hex := fmt.Sprintf("#%02x%02x%02x", r, g, b)

		pop := float64(bk.count) / float64(totalCount)
		chroma := lab.Chroma()
		var score float64
		if isMono {
			score = pop
		} else {
			// Favor visually prominent, reasonably chromatic colors that aren't pure black/white.
			lFactor := 1.0
			if lab.L < 12 || lab.L > 92 {
				lFactor = 0.35
			}
			score = math.Pow(pop, 0.75) * math.Pow(chroma+2.0, 1.35) * lFactor
		}
		ranked = append(ranked, bucketSample{
			lab:   lab,
			hex:   hex,
			count: bk.count,
			score: score,
		})
	}

	sort.Slice(ranked, func(i, j int) bool {
		return ranked[i].score > ranked[j].score
	})

	domLab := avgLab
	domHex := avgHex
	if len(ranked) > 0 {
		domLab = ranked[0].lab
		domHex = ranked[0].hex
	}

	// Pick up to 4 visually distinct swatches for UI preview.
	palette := make([]string, 0, 4)
	pickedLabs := make([]Lab, 0, 4)
	for _, cand := range ranked {
		if len(palette) >= 4 {
			break
		}
		distinct := true
		for _, prev := range pickedLabs {
			if DeltaE(cand.lab, prev) < 16.0 {
				distinct = false
				break
			}
		}
		if distinct {
			palette = append(palette, cand.hex)
			pickedLabs = append(pickedLabs, cand.lab)
		}
	}
	if len(palette) == 0 {
		palette = append(palette, avgHex)
	}

	return ImageProfile{
		Width:        w,
		Height:       h,
		AvgLab:       avgLab,
		AvgHex:       avgHex,
		DarkLab:      darkLab,
		DarkHex:      darkHex,
		DominantLab:  domLab,
		DominantHex:  domHex,
		Palette:      palette,
		MeanChroma:   meanChroma,
		IsMonochrome: isMono,
	}, nil
}

// MatchTheme analyzes imgPath and selects the closest theme from themes using CIELAB distance.
func MatchTheme(imgPath string, themes []Theme) (MatchResult, error) {
	if len(themes) == 0 {
		return MatchResult{}, errors.New("no themes available to match against")
	}

	profile, err := AnalyzeImage(imgPath)
	if err != nil {
		return MatchResult{}, err
	}

	bestIdx := 0
	bestDist := math.MaxFloat64

	for i, t := range themes {
		d := scoreThemeAgainstProfile(t, profile)
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}

	return MatchResult{
		Theme:    themes[bestIdx],
		Distance: bestDist,
		Profile:  profile,
	}, nil
}

func scoreThemeAgainstProfile(t Theme, p ImageProfile) float64 {
	bgLab, _ := HexToLab(t.Colors.Bg)
	bgAltLab, _ := HexToLab(t.Colors.BgAlt)
	accentLab, _ := HexToLab(t.Colors.Accent)
	borderLab, _ := HexToLab(t.Colors.BorderActive)

	// Blend darker wallpaper tones with overall average for background mood matching.
	moodLab := Lab{
		L: 0.7*p.DarkLab.L + 0.3*p.AvgLab.L,
		A: 0.7*p.DarkLab.A + 0.3*p.AvgLab.A,
		B: 0.7*p.DarkLab.B + 0.3*p.AvgLab.B,
	}

	bgDist := math.Min(
		weightedLabDist(moodLab, bgLab, 0.45, 1.15),
		weightedLabDist(moodLab, bgAltLab, 0.45, 1.15),
	)

	// Gather theme chromatic ANSI slots (1..6 regular and 9..14 bright).
	ansiLabs := make([]Lab, 0, 12)
	for _, idx := range []int{1, 2, 3, 4, 5, 6, 9, 10, 11, 12, 13, 14} {
		if idx < len(t.Colors.ANSI) {
			if l, err := HexToLab(t.Colors.ANSI[idx]); err == nil {
				ansiLabs = append(ansiLabs, l)
			}
		}
	}

	if p.IsMonochrome {
		// For grayscale/monochrome wallpapers, reward themes with low-chroma accents & ANSI palette.
		var ansiChromaSum float64
		for _, l := range ansiLabs {
			ansiChromaSum += l.Chroma()
		}
		meanAnsiChroma := 0.0
		if len(ansiLabs) > 0 {
			meanAnsiChroma = ansiChromaSum / float64(len(ansiLabs))
		}
		accentChroma := math.Min(accentLab.Chroma(), borderLab.Chroma())
		chromaPenalty := 0.6*accentChroma + 0.4*meanAnsiChroma
		return 0.4*bgDist + 0.6*chromaPenalty
	}

	// For chromatic wallpapers, compare dominant wallpaper color to theme accent and ANSI palette.
	primaryAccentDist := math.Min(
		weightedLabDist(p.DominantLab, accentLab, 0.40, 1.25),
		weightedLabDist(p.DominantLab, borderLab, 0.40, 1.25),
	)

	bestAnsiDist := primaryAccentDist
	for _, l := range ansiLabs {
		d := weightedLabDist(p.DominantLab, l, 0.40, 1.25)
		if d < bestAnsiDist {
			bestAnsiDist = d
		}
	}

	accentScore := 0.70*primaryAccentDist + 0.30*bestAnsiDist
	return 0.30*bgDist + 0.70*accentScore
}

func clampU8(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
