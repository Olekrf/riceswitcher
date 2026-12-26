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
	"strings"

	_ "golang.org/x/image/webp"
)

const (
	// DynamicDarkID is the canonical theme ID for wallpaper-derived dark themes.
	DynamicDarkID = "dynamic-dark"
	// DynamicLightID is the canonical theme ID for wallpaper-derived light themes.
	DynamicLightID = "dynamic-light"
	// DynamicAlias is the CLI alias for dynamic-dark.
	DynamicAlias = "dynamic"

	defaultDynamicGapsInner   = 4
	defaultDynamicGapsOuter   = 0
	defaultDynamicBorderWidth = 2

	fallbackNeutralHue = 215.0 // Cool slate fallback for purely achromatic images
)

// HSL represents a color in the Hue-Saturation-Lightness space.
// H is in [0, 360), S is in [0, 1], and L is in [0, 1].
type HSL struct {
	H float64
	S float64
	L float64
}

// ColorCluster represents one dominant color cluster extracted via K-Means.
type ColorCluster struct {
	R      uint8
	G      uint8
	B      uint8
	HSL    HSL
	Weight float64
	Count  int
}

// ExtractedPalette holds the dominant color clusters and derived base hues for a wallpaper.
// Caching this struct per wallpaper path allows instant dark/light theme generation.
type ExtractedPalette struct {
	WallpaperPath string
	Clusters      []ColorCluster

	DarkHue      float64
	DarkS        float64
	DarkL        float64
	DomHue       float64
	DomS         float64
	DomL         float64
	AccentHue    float64
	AccentS      float64
	AccentL      float64
	IsMonochrome bool
}

// ParseDynamicMode checks whether name refers to a dynamic theme ("dynamic", "dynamic-dark",
// or "dynamic-light") and returns its normalized mode ("dark" or "light") and canonical ID.
func ParseDynamicMode(name string) (mode string, canonicalID string, ok bool) {
	q := strings.ToLower(strings.TrimSpace(name))
	q = strings.TrimSuffix(q, ".json")
	switch q {
	case DynamicAlias, DynamicDarkID:
		return "dark", DynamicDarkID, true
	case DynamicLightID:
		return "light", DynamicLightID, true
	default:
		return "", "", false
	}
}

// IsDynamic reports whether name identifies one of the virtual dynamic themes.
func IsDynamic(name string) bool {
	_, _, ok := ParseDynamicMode(name)
	return ok
}

// VirtualDynamicThemes returns metadata entries for dynamic-dark and dynamic-light
// suitable for listing alongside static themes.
func VirtualDynamicThemes() []Theme {
	return []Theme{
		{
			ID:          DynamicDarkID,
			Name:        DynamicDarkID,
			GapsInner:   defaultDynamicGapsInner,
			GapsOuter:   defaultDynamicGapsOuter,
			BorderWidth: defaultDynamicBorderWidth,
		},
		{
			ID:          DynamicLightID,
			Name:        DynamicLightID,
			GapsInner:   defaultDynamicGapsInner,
			GapsOuter:   defaultDynamicGapsOuter,
			BorderWidth: defaultDynamicBorderWidth,
		},
	}
}

// IsLightTheme reports whether a theme uses a light background palette.
func IsLightTheme(t Theme) bool {
	if strings.EqualFold(t.ID, DynamicLightID) || strings.EqualFold(t.Name, DynamicLightID) {
		return true
	}
	if strings.EqualFold(t.ID, DynamicDarkID) || strings.EqualFold(t.Name, DynamicDarkID) {
		return false
	}
	r, g, b, err := ParseRGB(t.Colors.Bg)
	if err != nil {
		return false
	}
	return RGBToHSL(r, g, b).L > 0.5
}

// RGBToHSL converts 8-bit sRGB to HSL (H in [0, 360), S and L in [0, 1]).
func RGBToHSL(r, g, b uint8) HSL {
	rf := float64(r) / 255.0
	gf := float64(g) / 255.0
	bf := float64(b) / 255.0

	maxC := math.Max(rf, math.Max(gf, bf))
	minC := math.Min(rf, math.Min(gf, bf))
	l := (maxC + minC) / 2.0
	d := maxC - minC

	if d == 0 {
		return HSL{H: 0, S: 0, L: l}
	}

	var s float64
	if l <= 0.5 {
		s = d / (maxC + minC)
	} else {
		s = d / (2.0 - maxC - minC)
	}

	var h float64
	switch maxC {
	case rf:
		h = (gf - bf) / d
		if gf < bf {
			h += 6.0
		}
	case gf:
		h = (bf-rf)/d + 2.0
	default:
		h = (rf-gf)/d + 4.0
	}
	h *= 60.0

	return HSL{
		H: normalizeHue(h),
		S: clampFloat(s, 0, 1),
		L: clampFloat(l, 0, 1),
	}
}

// HSLToRGB converts HSL (H in degrees, S and L in [0, 1]) to 8-bit sRGB.
func HSLToRGB(c HSL) (uint8, uint8, uint8) {
	h := normalizeHue(c.H)
	s := clampFloat(c.S, 0, 1)
	l := clampFloat(c.L, 0, 1)

	chroma := (1.0 - math.Abs(2.0*l-1.0)) * s
	hp := h / 60.0
	x := chroma * (1.0 - math.Abs(math.Mod(hp, 2.0)-1.0))

	var r1, g1, b1 float64
	switch {
	case hp < 1:
		r1, g1, b1 = chroma, x, 0
	case hp < 2:
		r1, g1, b1 = x, chroma, 0
	case hp < 3:
		r1, g1, b1 = 0, chroma, x
	case hp < 4:
		r1, g1, b1 = 0, x, chroma
	case hp < 5:
		r1, g1, b1 = x, 0, chroma
	default:
		r1, g1, b1 = chroma, 0, x
	}

	m := l - chroma/2.0
	return clampU8((r1 + m) * 255.0), clampU8((g1 + m) * 255.0), clampU8((b1 + m) * 255.0)
}

// HSLToHex formats an HSL color as lowercase "#rrggbb".
func HSLToHex(c HSL) string {
	r, g, b := HSLToRGB(c)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// HexToHSL parses a hex color and returns its HSL representation.
func HexToHSL(hex string) (HSL, error) {
	r, g, b, err := ParseRGB(hex)
	if err != nil {
		return HSL{}, err
	}
	return RGBToHSL(r, g, b), nil
}

// RelativeLuminance computes WCAG 2.1 relative luminance in [0, 1] for a hex color.
func RelativeLuminance(hex string) float64 {
	r, g, b, err := ParseRGB(hex)
	if err != nil {
		return 0
	}
	lr := srgbToLinear(float64(r) / 255.0)
	lg := srgbToLinear(float64(g) / 255.0)
	lb := srgbToLinear(float64(b) / 255.0)
	return 0.2126*lr + 0.7152*lg + 0.0722*lb
}

// ContrastRatio computes the WCAG 2.1 contrast ratio between two hex colors.
func ContrastRatio(hex1, hex2 string) float64 {
	l1 := RelativeLuminance(hex1)
	l2 := RelativeLuminance(hex2)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// BestContrastHex returns whichever of candA or candB has higher WCAG contrast against bgHex.
func BestContrastHex(bgHex, candA, candB string) string {
	if ContrastRatio(bgHex, candA) >= ContrastRatio(bgHex, candB) {
		return candA
	}
	return candB
}

type weightedRGB struct {
	r     float64
	g     float64
	b     float64
	count int
}

// ExtractPalette decodes wallpaperPath, samples it to at most a 64x64 grid, and extracts
// 8-12 dominant color clusters via deterministic K-Means clustering.
func ExtractPalette(wallpaperPath string) (ExtractedPalette, error) {
	if strings.TrimSpace(wallpaperPath) == "" {
		return ExtractedPalette{}, errors.New("wallpaper path is empty")
	}

	f, err := os.Open(wallpaperPath)
	if err != nil {
		return ExtractedPalette{}, fmt.Errorf("open wallpaper %s: %w", wallpaperPath, err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return ExtractedPalette{}, fmt.Errorf("decode wallpaper %s: %w", wallpaperPath, err)
	}

	return extractPaletteFromImage(wallpaperPath, img)
}

func extractPaletteFromImage(wallpaperPath string, img image.Image) (ExtractedPalette, error) {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return ExtractedPalette{}, fmt.Errorf("wallpaper %s has invalid dimensions %dx%d", wallpaperPath, w, h)
	}

	gridW := minInt(w, 64)
	gridH := minInt(h, 64)

	points := make([]weightedRGB, 0, minInt(gridW*gridH, 1024))
	index := make(map[uint32]int, minInt(gridW*gridH, 1024))
	totalPixels := 0

	for gy := 0; gy < gridH; gy++ {
		y := bounds.Min.Y + (gy*h+h/2)/gridH
		if y >= bounds.Max.Y {
			y = bounds.Max.Y - 1
		}
		for gx := 0; gx < gridW; gx++ {
			x := bounds.Min.X + (gx*w+w/2)/gridW
			if x >= bounds.Max.X {
				x = bounds.Max.X - 1
			}
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0x1000 {
				continue
			}
			r := uint8(r16 >> 8)
			g := uint8(g16 >> 8)
			b := uint8(b16 >> 8)
			totalPixels++

			key := (uint32(r) << 16) | (uint32(g) << 8) | uint32(b)
			if idx, exists := index[key]; exists {
				points[idx].count++
			} else {
				index[key] = len(points)
				points = append(points, weightedRGB{
					r:     float64(r),
					g:     float64(g),
					b:     float64(b),
					count: 1,
				})
			}
		}
	}

	if totalPixels == 0 || len(points) == 0 {
		return ExtractedPalette{}, fmt.Errorf("wallpaper %s contains no opaque pixels", wallpaperPath)
	}

	k := 10
	if len(points) < k {
		k = len(points)
	}

	clusters := runKMeans(points, totalPixels, k, 20)
	return buildExtractedPalette(wallpaperPath, clusters), nil
}

func runKMeans(points []weightedRGB, totalPixels, k, maxIter int) []ColorCluster {
	type centroid struct {
		r, g, b float64
	}

	centroids := make([]centroid, 0, k)

	// Deterministic initialization: first centroid is the highest-weight sample.
	firstIdx := 0
	for i := 1; i < len(points); i++ {
		if points[i].count > points[firstIdx].count {
			firstIdx = i
		}
	}
	centroids = append(centroids, centroid{
		r: points[firstIdx].r,
		g: points[firstIdx].g,
		b: points[firstIdx].b,
	})

	// Remaining centroids via deterministic weighted farthest-point selection.
	minDistSq := make([]float64, len(points))
	for i := range points {
		minDistSq[i] = math.MaxFloat64
	}

	for c := 1; c < k; c++ {
		last := centroids[c-1]
		bestIdx := -1
		bestScore := -1.0

		for i, p := range points {
			d := rgbDistSq(p.r, p.g, p.b, last.r, last.g, last.b)
			if d < minDistSq[i] {
				minDistSq[i] = d
			}
			score := minDistSq[i] * math.Pow(float64(p.count), 0.25)
			if score > bestScore {
				bestScore = score
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		centroids = append(centroids, centroid{
			r: points[bestIdx].r,
			g: points[bestIdx].g,
			b: points[bestIdx].b,
		})
	}

	k = len(centroids)
	assign := make([]int, len(points))
	sumR := make([]float64, k)
	sumG := make([]float64, k)
	sumB := make([]float64, k)
	counts := make([]int, k)

	for iter := 0; iter < maxIter; iter++ {
		for j := 0; j < k; j++ {
			sumR[j], sumG[j], sumB[j] = 0, 0, 0
			counts[j] = 0
		}

		changed := false
		for i, p := range points {
			bestC := 0
			bestD := rgbDistSq(p.r, p.g, p.b, centroids[0].r, centroids[0].g, centroids[0].b)
			for j := 1; j < k; j++ {
				d := rgbDistSq(p.r, p.g, p.b, centroids[j].r, centroids[j].g, centroids[j].b)
				if d < bestD {
					bestD = d
					bestC = j
				}
			}
			if iter == 0 || assign[i] != bestC {
				assign[i] = bestC
				changed = true
			}
			w := float64(p.count)
			sumR[bestC] += p.r * w
			sumG[bestC] += p.g * w
			sumB[bestC] += p.b * w
			counts[bestC] += p.count
		}

		maxShiftSq := 0.0
		for j := 0; j < k; j++ {
			if counts[j] == 0 {
				// Re-seed empty cluster to the point farthest from its assigned centroid.
				farIdx := 0
				farD := -1.0
				for i, p := range points {
					cur := centroids[assign[i]]
					d := rgbDistSq(p.r, p.g, p.b, cur.r, cur.g, cur.b)
					if d > farD {
						farD = d
						farIdx = i
					}
				}
				centroids[j] = centroid{r: points[farIdx].r, g: points[farIdx].g, b: points[farIdx].b}
				changed = true
				continue
			}

			inv := 1.0 / float64(counts[j])
			nr := sumR[j] * inv
			ng := sumG[j] * inv
			nb := sumB[j] * inv
			shift := rgbDistSq(nr, ng, nb, centroids[j].r, centroids[j].g, centroids[j].b)
			if shift > maxShiftSq {
				maxShiftSq = shift
			}
			centroids[j] = centroid{r: nr, g: ng, b: nb}
		}

		if !changed || maxShiftSq < 0.25 {
			break
		}
	}

	// Final assignment counts for accurate cluster weights.
	for j := 0; j < k; j++ {
		sumR[j], sumG[j], sumB[j] = 0, 0, 0
		counts[j] = 0
	}
	for _, p := range points {
		bestC := 0
		bestD := rgbDistSq(p.r, p.g, p.b, centroids[0].r, centroids[0].g, centroids[0].b)
		for j := 1; j < k; j++ {
			d := rgbDistSq(p.r, p.g, p.b, centroids[j].r, centroids[j].g, centroids[j].b)
			if d < bestD {
				bestD = d
				bestC = j
			}
		}
		w := float64(p.count)
		sumR[bestC] += p.r * w
		sumG[bestC] += p.g * w
		sumB[bestC] += p.b * w
		counts[bestC] += p.count
	}

	clusters := make([]ColorCluster, 0, k)
	for j := 0; j < k; j++ {
		if counts[j] == 0 {
			continue
		}
		inv := 1.0 / float64(counts[j])
		r := clampU8(sumR[j] * inv)
		g := clampU8(sumG[j] * inv)
		b := clampU8(sumB[j] * inv)
		clusters = append(clusters, ColorCluster{
			R:      r,
			G:      g,
			B:      b,
			HSL:    RGBToHSL(r, g, b),
			Weight: float64(counts[j]) / float64(totalPixels),
			Count:  counts[j],
		})
	}

	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].Count != clusters[j].Count {
			return clusters[i].Count > clusters[j].Count
		}
		ki := (uint32(clusters[i].R) << 16) | (uint32(clusters[i].G) << 8) | uint32(clusters[i].B)
		kj := (uint32(clusters[j].R) << 16) | (uint32(clusters[j].G) << 8) | uint32(clusters[j].B)
		return ki < kj
	})

	return clusters
}

func buildExtractedPalette(wallpaperPath string, clusters []ColorCluster) ExtractedPalette {
	p := ExtractedPalette{
		WallpaperPath: wallpaperPath,
		Clusters:      clusters,
		DarkHue:       fallbackNeutralHue,
		DomHue:        fallbackNeutralHue,
		AccentHue:     fallbackNeutralHue,
	}
	if len(clusters) == 0 {
		return p
	}

	weightedSat := 0.0
	maxMeaningfulSat := 0.0
	hasMeaningful := false
	for _, c := range clusters {
		weightedSat += c.Weight * c.HSL.S
		if c.Weight >= 0.01 {
			hasMeaningful = true
			if c.HSL.S > maxMeaningfulSat {
				maxMeaningfulSat = c.HSL.S
			}
		}
	}
	if !hasMeaningful {
		for _, c := range clusters {
			if c.HSL.S > maxMeaningfulSat {
				maxMeaningfulSat = c.HSL.S
			}
		}
	}
	p.IsMonochrome = weightedSat < 0.06 && maxMeaningfulSat < 0.12

	// 1. Dominant hue (for light mode bg and dark mode fg tint).
	dom := pickDominantCluster(clusters)
	p.DomL = dom.HSL.L
	p.DomS = dom.HSL.S
	if !p.IsMonochrome && dom.HSL.S >= 0.05 {
		p.DomHue = dom.HSL.H
	}

	// 2. Darkest dominant hue (for dark mode bg).
	dark := pickDarkDominantCluster(clusters)
	p.DarkL = dark.HSL.L
	p.DarkS = dark.HSL.S
	if !p.IsMonochrome && dark.HSL.S >= 0.05 {
		p.DarkHue = dark.HSL.H
	} else {
		p.DarkHue = p.DomHue
	}

	// 3. Most vibrant non-dark cluster (for accent & border_active).
	accent := pickAccentCluster(clusters)
	p.AccentL = accent.HSL.L
	p.AccentS = accent.HSL.S
	if !p.IsMonochrome && accent.HSL.S >= 0.05 {
		p.AccentHue = accent.HSL.H
	} else {
		p.AccentHue = p.DomHue
	}

	return p
}

func pickDominantCluster(clusters []ColorCluster) ColorCluster {
	best := clusters[0]
	bestScore := -1.0

	// Prefer chromatic clusters with meaningful coverage.
	for _, c := range clusters {
		if c.Weight < 0.02 || c.HSL.S < 0.06 {
			continue
		}
		score := c.Weight * (0.30 + 0.70*math.Min(1.0, c.HSL.S/0.25))
		if score > bestScore {
			bestScore = score
			best = c
		}
	}
	if bestScore >= 0 {
		return best
	}

	// Fallback: any chromatic cluster.
	for _, c := range clusters {
		if c.HSL.S < 0.05 {
			continue
		}
		score := c.Weight * (0.30 + 0.70*c.HSL.S)
		if score > bestScore {
			bestScore = score
			best = c
		}
	}
	if bestScore >= 0 {
		return best
	}

	return clusters[0]
}

func pickDarkDominantCluster(clusters []ColorCluster) ColorCluster {
	best := clusters[0]
	bestScore := -1.0

	// Prefer dark, dominant clusters that still carry a real hue (avoid pure black shadows hijacking hue).
	for _, c := range clusters {
		if c.Weight < 0.02 || c.HSL.S < 0.06 {
			continue
		}
		darkness := math.Pow(1.0-c.HSL.L, 1.5)
		score := darkness * math.Pow(c.Weight, 0.35) * (0.40 + 0.60*math.Min(1.0, c.HSL.S/0.25))
		if score > bestScore {
			bestScore = score
			best = c
		}
	}
	if bestScore >= 0 {
		return best
	}

	// Relax weight threshold if all dark chromatic clusters are small.
	for _, c := range clusters {
		if c.HSL.S < 0.05 {
			continue
		}
		darkness := math.Pow(1.0-c.HSL.L, 1.5)
		score := darkness * math.Pow(c.Weight, 0.35)
		if score > bestScore {
			bestScore = score
			best = c
		}
	}
	if bestScore >= 0 {
		return best
	}

	// Monochrome fallback: darkest dominant cluster.
	for _, c := range clusters {
		score := (1.0 - c.HSL.L) * math.Pow(c.Weight, 0.35)
		if score > bestScore {
			bestScore = score
			best = c
		}
	}
	return best
}

func pickAccentCluster(clusters []ColorCluster) ColorCluster {
	pick := func(minL, maxL, minWeight float64) (ColorCluster, bool) {
		var best ColorCluster
		bestScore := -1.0
		for _, c := range clusters {
			if c.HSL.L < minL || c.HSL.L > maxL || c.Weight < minWeight {
				continue
			}
			chroma := (1.0 - math.Abs(2.0*c.HSL.L-1.0)) * c.HSL.S
			score := chroma * math.Pow(c.Weight, 0.25)
			if score > bestScore {
				bestScore = score
				best = c
			}
		}
		return best, bestScore >= 0
	}

	if c, ok := pick(0.16, 0.90, 0.005); ok && c.HSL.S >= 0.06 {
		return c
	}
	if c, ok := pick(0.10, 0.94, 0.0); ok && c.HSL.S >= 0.05 {
		return c
	}
	if c, ok := pick(0.0, 1.0, 0.0); ok {
		return c
	}
	return clusters[0]
}

// Generate extracts a wallpaper palette and produces a complete, validated Theme
// for the requested mode ("dark" or "light").
func Generate(wallpaperPath string, mode string) (Theme, error) {
	p, err := ExtractPalette(wallpaperPath)
	if err != nil {
		return Theme{}, err
	}
	return p.ToTheme(mode)
}

// ToTheme builds a dark or light Theme from an already-extracted wallpaper palette.
func (p ExtractedPalette) ToTheme(mode string) (Theme, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "dark", DynamicDarkID, DynamicAlias:
		return p.buildDarkTheme()
	case "light", DynamicLightID:
		return p.buildLightTheme()
	default:
		return Theme{}, fmt.Errorf("unsupported dynamic theme mode %q (expected \"dark\" or \"light\")", mode)
	}
}

func (p ExtractedPalette) buildDarkTheme() (Theme, error) {
	// Keep slight margin inside [0.09, 0.13] and [0.15, 0.28] so 8-bit RGB quantization stays in-bounds.
	bgH := p.DarkHue
	bgL := clampFloat(p.DarkL, 0.098, 0.124)
	bgS := clampFloat(p.DarkS, 0.18, 0.265)

	bg := HSL{H: bgH, S: bgS, L: bgL}
	bgAlt := HSL{H: bgH, S: bgS, L: bgL + 0.05}
	borderInactive := HSL{H: bgH, S: bgS, L: bgL + 0.10}

	// High-contrast off-white with subtle tint of the dominant hue.
	fgH := p.DomHue
	fgS := clampFloat(p.DomS*0.25, 0.095, 0.135)
	fgL := 0.86
	fg := HSL{H: fgH, S: fgS, L: fgL}
	fgDim := HSL{H: fgH, S: clampFloat(fgS*0.92, 0.08, 0.14), L: 0.53}

	// Vibrant readable accent from wallpaper.
	accH := p.AccentHue
	accS := clampFloat(p.AccentS, 0.42, 0.74)
	accL := clampFloat(p.AccentL, 0.59, 0.69)
	accent := HSL{H: accH, S: accS, L: accL}

	// Warm red/coral urgent harmonized toward accent.
	urgentH := harmonizeHue(4.0, accH, 0.15, -12.0, 14.0)
	urgentS := clampFloat(accS*0.95, 0.56, 0.76)
	urgent := HSL{H: urgentH, S: urgentS, L: 0.64}

	// 16 harmonized ANSI colors: regular L in 0.58-0.68, bright L in 0.70-0.80.
	ansiBaseHues := [6]float64{3.0, 118.0, 42.0, 214.0, 308.0, 182.0}
	regLightness := [6]float64{0.63, 0.60, 0.62, 0.66, 0.65, 0.60}
	brightLightness := [6]float64{0.73, 0.72, 0.74, 0.77, 0.76, 0.72}
	regSat := clampFloat(0.42+accS*0.34, 0.44, 0.70)
	brightSat := clampFloat(regSat+0.06, 0.50, 0.76)

	ansi := make([]string, 16)
	ansi[0] = HSLToHex(HSL{H: bgH, S: bgS, L: bgL + 0.03})
	for i := 0; i < 6; i++ {
		h := harmonizeANSIHue(ansiBaseHues[i], accH)
		ansi[i+1] = HSLToHex(HSL{H: h, S: regSat, L: regLightness[i]})
		ansi[i+9] = HSLToHex(HSL{H: h, S: brightSat, L: brightLightness[i]})
	}
	ansi[7] = HSLToHex(HSL{H: fgH, S: fgS, L: 0.78})
	ansi[8] = HSLToHex(HSL{H: bgH, S: clampFloat(bgS*0.85, 0.09, 0.22), L: 0.38})
	ansi[15] = HSLToHex(HSL{H: fgH, S: clampFloat(fgS*0.80, 0.06, 0.12), L: 0.90})

	accentHex := HSLToHex(accent)
	t := Theme{
		ID:          DynamicDarkID,
		Name:        DynamicDarkID,
		GapsInner:   defaultDynamicGapsInner,
		GapsOuter:   defaultDynamicGapsOuter,
		BorderWidth: defaultDynamicBorderWidth,
		Colors: Colors{
			Bg:             HSLToHex(bg),
			BgAlt:          HSLToHex(bgAlt),
			Fg:             HSLToHex(fg),
			FgDim:          HSLToHex(fgDim),
			Accent:         accentHex,
			Urgent:         HSLToHex(urgent),
			BorderActive:   accentHex,
			BorderInactive: HSLToHex(borderInactive),
			ANSI:           ansi,
		},
	}
	if err := t.Validate(); err != nil {
		return Theme{}, err
	}
	return t, nil
}

func (p ExtractedPalette) buildLightTheme() (Theme, error) {
	// Soft tinted paper background, never harsh #ffffff.
	// Keep slight margin inside [0.91, 0.95] and [0.10, 0.22] for 8-bit RGB quantization.
	bgH := p.DomHue
	bgL := clampFloat(0.918+0.024*p.DomL, 0.918, 0.942)
	bgS := clampFloat(p.DomS*0.35, 0.13, 0.20)

	bg := HSL{H: bgH, S: bgS, L: bgL}
	bgAlt := HSL{H: bgH, S: bgS, L: bgL - 0.05}
	borderInactive := HSL{H: bgH, S: bgS, L: bgL - 0.12}

	// Deep high-contrast ink and muted ink.
	fgH := bgH
	fgS := clampFloat(bgS*0.95, 0.115, 0.185)
	fg := HSL{H: fgH, S: fgS, L: 0.19}
	fgDim := HSL{H: fgH, S: clampFloat(fgS*0.85, 0.09, 0.18), L: 0.45}

	// Vibrant cluster darkened for crisp contrast on light paper.
	accH := p.AccentHue
	accS := clampFloat(p.AccentS, 0.46, 0.74)
	accL := clampFloat(p.AccentL, 0.37, 0.47)
	// Perceptually bright yellow/green hues get extra darkening within [0.37, 0.42] for crisp legibility.
	if accH >= 40 && accH <= 155 && accL > 0.42 {
		accL = 0.41
	}
	accent := HSL{H: accH, S: accS, L: accL}

	// Deep crimson/terracotta urgent harmonized toward accent.
	urgentH := harmonizeHue(4.0, accH, 0.15, -10.0, 14.0)
	urgentS := clampFloat(accS*0.95, 0.56, 0.76)
	urgent := HSL{H: urgentH, S: urgentS, L: 0.44}

	// 16 darkened ANSI colors: regular L in 0.34-0.46, bright L in 0.46-0.56.
	ansiBaseHues := [6]float64{3.0, 118.0, 42.0, 214.0, 308.0, 182.0}
	regLightness := [6]float64{0.42, 0.37, 0.38, 0.43, 0.42, 0.37}
	brightLightness := [6]float64{0.50, 0.48, 0.48, 0.52, 0.51, 0.48}
	regSat := clampFloat(0.46+accS*0.30, 0.48, 0.72)
	brightSat := clampFloat(regSat+0.05, 0.52, 0.76)

	ansi := make([]string, 16)
	ansi[0] = HSLToHex(HSL{H: fgH, S: fgS, L: 0.18})
	for i := 0; i < 6; i++ {
		h := harmonizeANSIHue(ansiBaseHues[i], accH)
		ansi[i+1] = HSLToHex(HSL{H: h, S: regSat, L: regLightness[i]})
		ansi[i+9] = HSLToHex(HSL{H: h, S: brightSat, L: brightLightness[i]})
	}
	ansi[7] = HSLToHex(HSL{H: bgH, S: clampFloat(bgS*0.80, 0.08, 0.16), L: 0.80})
	ansi[8] = HSLToHex(HSL{H: fgH, S: clampFloat(fgS*0.85, 0.08, 0.18), L: 0.46})
	ansi[15] = HSLToHex(HSL{H: bgH, S: clampFloat(bgS*0.70, 0.07, 0.14), L: 0.90})

	accentHex := HSLToHex(accent)
	t := Theme{
		ID:          DynamicLightID,
		Name:        DynamicLightID,
		GapsInner:   defaultDynamicGapsInner,
		GapsOuter:   defaultDynamicGapsOuter,
		BorderWidth: defaultDynamicBorderWidth,
		Colors: Colors{
			Bg:             HSLToHex(bg),
			BgAlt:          HSLToHex(bgAlt),
			Fg:             HSLToHex(fg),
			FgDim:          HSLToHex(fgDim),
			Accent:         accentHex,
			Urgent:         HSLToHex(urgent),
			BorderActive:   accentHex,
			BorderInactive: HSLToHex(borderInactive),
			ANSI:           ansi,
		},
	}
	if err := t.Validate(); err != nil {
		return Theme{}, err
	}
	return t, nil
}

func harmonizeHue(baseH, targetH, factor, minShift, maxShift float64) float64 {
	delta := shortestHueDelta(baseH, targetH)
	shift := clampFloat(delta*factor, minShift, maxShift)
	return normalizeHue(baseH + shift)
}

func harmonizeANSIHue(baseH, accentH float64) float64 {
	delta := shortestHueDelta(baseH, accentH)
	factor := 0.18
	if math.Abs(delta) <= 30.0 {
		factor = 0.35
	}
	shift := clampFloat(delta*factor, -18.0, 18.0)
	return normalizeHue(baseH + shift)
}

func shortestHueDelta(fromH, toH float64) float64 {
	d := math.Mod(toH-fromH+540.0, 360.0) - 180.0
	if d < -180.0 {
		d += 360.0
	}
	return d
}

func normalizeHue(h float64) float64 {
	h = math.Mod(h, 360.0)
	if h < 0 {
		h += 360.0
	}
	if h >= 360.0 {
		h = 0
	}
	return h
}

func rgbDistSq(r1, g1, b1, r2, g2, b2 float64) float64 {
	dr := r1 - r2
	dg := g1 - g2
	db := b1 - b2
	return dr*dr + dg*dg + db*db
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
