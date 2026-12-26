package theme

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseDynamicMode(t *testing.T) {
	cases := []struct {
		in      string
		wantM   string
		wantID  string
		wantOK  bool
	}{
		{"dynamic", "dark", DynamicDarkID, true},
		{"dynamic-dark", "dark", DynamicDarkID, true},
		{"DYNAMIC-DARK", "dark", DynamicDarkID, true},
		{" dynamic-light ", "light", DynamicLightID, true},
		{"dynamic-light.json", "light", DynamicLightID, true},
		{"gruvbox-dark", "", "", false},
		{"", "", "", false},
	}

	for _, tc := range cases {
		m, id, ok := ParseDynamicMode(tc.in)
		if m != tc.wantM || id != tc.wantID || ok != tc.wantOK {
			t.Fatalf("ParseDynamicMode(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.in, m, id, ok, tc.wantM, tc.wantID, tc.wantOK)
		}
	}
}

func TestHSLRoundTrip(t *testing.T) {
	samples := [][3]uint8{
		{0, 0, 0},
		{255, 255, 255},
		{255, 0, 0},
		{0, 255, 0},
		{0, 0, 255},
		{40, 40, 40},
		{215, 153, 33},
		{136, 192, 208},
		{235, 219, 178},
	}
	for _, s := range samples {
		hsl := RGBToHSL(s[0], s[1], s[2])
		r, g, b := HSLToRGB(hsl)
		if absDiffU8(r, s[0]) > 1 || absDiffU8(g, s[1]) > 1 || absDiffU8(b, s[2]) > 1 {
			t.Fatalf("RGB(%d,%d,%d) -> HSL%+v -> RGB(%d,%d,%d)", s[0], s[1], s[2], hsl, r, g, b)
		}
	}
}

func absDiffU8(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

func writeSolidOrGradientImage(t *testing.T, path string, w, h int, fn func(x, y int) color.RGBA, asJPEG bool) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, fn(x, y))
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create test image %s: %v", path, err)
	}
	defer f.Close()
	if asJPEG {
		if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 88}); err != nil {
			t.Fatalf("encode jpeg: %v", err)
		}
		return
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}

func assertHSLRange(t *testing.T, label, hex string, minL, maxL, minS, maxS float64) HSL {
	t.Helper()
	hsl, err := HexToHSL(hex)
	if err != nil {
		t.Fatalf("%s: invalid hex %q: %v", label, hex, err)
	}
	if hsl.L < minL-0.005 || hsl.L > maxL+0.005 {
		t.Fatalf("%s (%s): L=%.4f outside [%.2f, %.2f]", label, hex, hsl.L, minL, maxL)
	}
	if minS >= 0 && (hsl.S < minS-0.005 || hsl.S > maxS+0.005) {
		t.Fatalf("%s (%s): S=%.4f outside [%.2f, %.2f]", label, hex, hsl.S, minS, maxS)
	}
	return hsl
}

func TestGenerateDarkAndLightSpecsAcrossWallpapers(t *testing.T) {
	dir := t.TempDir()

	wallpapers := []struct {
		name string
		w, h int
		jpeg bool
		fn   func(x, y int) color.RGBA
	}{
		{
			name: "sunset_purple_orange.png",
			w:    320, h: 180,
			fn: func(x, y int) color.RGBA {
				if y < 90 && x > 100 && x < 220 {
					return color.RGBA{0xf2, 0x79, 0x24, 0xff} // vibrant orange sun
				}
				return color.RGBA{0x22, 0x16, 0x33, 0xff} // deep purple sky/mountains
			},
		},
		{
			name: "arctic_ocean.jpg",
			w:    320, h: 180,
			jpeg: true,
			fn: func(x, y int) color.RGBA {
				if (x+y)%5 == 0 {
					return color.RGBA{0x42, 0xc8, 0xe8, 0xff} // bright cyan highlights
				}
				return color.RGBA{0x12, 0x25, 0x3b, 0xff} // deep ocean blue
			},
		},
		{
			name: "bright_pastel_sky.png",
			w:    200, h: 120,
			fn: func(x, y int) color.RGBA {
				if y > 80 {
					return color.RGBA{0x78, 0xc9, 0x72, 0xff} // fresh meadow green
				}
				return color.RGBA{0xd4, 0xe9, 0xf7, 0xff} // airy pastel sky
			},
		},
		{
			name: "grayscale_mono.png",
			w:    160, h: 100,
			fn: func(x, y int) color.RGBA {
				if x > 80 {
					return color.RGBA{0xd0, 0xd0, 0xd0, 0xff}
				}
				return color.RGBA{0x18, 0x18, 0x18, 0xff}
			},
		},
		{
			name: "solid_tiny.png",
			w:    8, h: 8,
			fn: func(x, y int) color.RGBA {
				return color.RGBA{0x2b, 0x5c, 0x45, 0xff}
			},
		},
	}

	for _, wp := range wallpapers {
		imgPath := filepath.Join(dir, wp.name)
		writeSolidOrGradientImage(t, imgPath, wp.w, wp.h, wp.fn, wp.jpeg)

		t.Run("dark/"+wp.name, func(t *testing.T) {
			th, err := Generate(imgPath, "dark")
			if err != nil {
				t.Fatalf("Generate(dark) error: %v", err)
			}
			if th.ID != DynamicDarkID || th.Name != DynamicDarkID {
				t.Fatalf("ID/Name = (%q, %q), want %q", th.ID, th.Name, DynamicDarkID)
			}
			if IsLightTheme(th) {
				t.Fatalf("IsLightTheme returned true for dynamic-dark")
			}

			bg := assertHSLRange(t, "bg", th.Colors.Bg, 0.09, 0.13, 0.15, 0.28)
			bgAlt := assertHSLRange(t, "bg_alt", th.Colors.BgAlt, bg.L+0.035, bg.L+0.065, -1, -1)
			_ = bgAlt
			assertHSLRange(t, "border_inactive", th.Colors.BorderInactive, bg.L+0.085, bg.L+0.115, -1, -1)
			assertHSLRange(t, "fg", th.Colors.Fg, 0.84, 0.88, 0.08, 0.15)
			assertHSLRange(t, "fg_dim", th.Colors.FgDim, 0.50, 0.56, -1, -1)
			assertHSLRange(t, "accent", th.Colors.Accent, 0.58, 0.70, 0.40, 0.75)
			if th.Colors.BorderActive != th.Colors.Accent {
				t.Fatalf("border_active (%s) != accent (%s)", th.Colors.BorderActive, th.Colors.Accent)
			}
			urg := assertHSLRange(t, "urgent", th.Colors.Urgent, 0.60, 0.68, -1, -1)
			if urg.H > 26 && urg.H < 344 {
				t.Fatalf("urgent hue %.1f is not warm red/coral", urg.H)
			}

			// ANSI checks
			assertHSLRange(t, "ansi[0]", th.Colors.ANSI[0], 0.08, 0.22, -1, -1)
			assertHSLRange(t, "ansi[7]", th.Colors.ANSI[7], 0.70, 0.88, -1, -1)
			for i := 1; i <= 6; i++ {
				assertHSLRange(t, "ansi regular", th.Colors.ANSI[i], 0.58, 0.68, -1, -1)
			}
			for i := 9; i <= 14; i++ {
				assertHSLRange(t, "ansi bright", th.Colors.ANSI[i], 0.70, 0.80, -1, -1)
			}

			if cr := ContrastRatio(th.Colors.Bg, th.Colors.Fg); cr < 10.0 {
				t.Fatalf("dark contrast ratio too low: %.2f (bg=%s fg=%s)", cr, th.Colors.Bg, th.Colors.Fg)
			}

			// Verify determinism
			th2, err := Generate(imgPath, "dark")
			if err != nil {
				t.Fatalf("second Generate(dark) error: %v", err)
			}
			if th.Colors.Bg != th2.Colors.Bg || th.Colors.Accent != th2.Colors.Accent {
				t.Fatalf("non-deterministic output: %+v vs %+v", th.Colors, th2.Colors)
			}
		})

		t.Run("light/"+wp.name, func(t *testing.T) {
			th, err := Generate(imgPath, "light")
			if err != nil {
				t.Fatalf("Generate(light) error: %v", err)
			}
			if th.ID != DynamicLightID || th.Name != DynamicLightID {
				t.Fatalf("ID/Name = (%q, %q), want %q", th.ID, th.Name, DynamicLightID)
			}
			if !IsLightTheme(th) {
				t.Fatalf("IsLightTheme returned false for dynamic-light")
			}
			if th.Colors.Bg == "#ffffff" {
				t.Fatalf("light bg must never be harsh #ffffff")
			}

			bg := assertHSLRange(t, "bg", th.Colors.Bg, 0.91, 0.95, 0.10, 0.22)
			assertHSLRange(t, "bg_alt", th.Colors.BgAlt, bg.L-0.065, bg.L-0.035, -1, -1)
			assertHSLRange(t, "border_inactive", th.Colors.BorderInactive, bg.L-0.135, bg.L-0.105, -1, -1)
			assertHSLRange(t, "fg", th.Colors.Fg, 0.16, 0.22, 0.10, 0.20)
			assertHSLRange(t, "fg_dim", th.Colors.FgDim, 0.42, 0.48, -1, -1)
			assertHSLRange(t, "accent", th.Colors.Accent, 0.36, 0.48, 0.45, 0.75)
			if th.Colors.BorderActive != th.Colors.Accent {
				t.Fatalf("border_active (%s) != accent (%s)", th.Colors.BorderActive, th.Colors.Accent)
			}
			urg := assertHSLRange(t, "urgent", th.Colors.Urgent, 0.40, 0.48, -1, -1)
			if urg.H > 26 && urg.H < 344 {
				t.Fatalf("urgent hue %.1f is not deep crimson/terracotta", urg.H)
			}

			// ANSI checks
			assertHSLRange(t, "ansi[0]", th.Colors.ANSI[0], 0.12, 0.24, -1, -1)
			assertHSLRange(t, "ansi[7]", th.Colors.ANSI[7], 0.72, 0.88, -1, -1)
			for i := 1; i <= 6; i++ {
				assertHSLRange(t, "ansi regular", th.Colors.ANSI[i], 0.34, 0.46, -1, -1)
			}
			for i := 9; i <= 14; i++ {
				assertHSLRange(t, "ansi bright", th.Colors.ANSI[i], 0.46, 0.56, -1, -1)
			}

			if cr := ContrastRatio(th.Colors.Bg, th.Colors.Fg); cr < 10.0 {
				t.Fatalf("light contrast ratio too low: %.2f (bg=%s fg=%s)", cr, th.Colors.Bg, th.Colors.Fg)
			}
		})
	}
}

func TestGenerateExtractionPerformance(t *testing.T) {
	// Verify downsampling + K-Means on a 1920x1080 image runs well under 50ms.
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / 1920),
				G: uint8((y * 255) / 1080),
				B: uint8(((x + y) * 127) / 3000),
				A: 0xff,
			})
		}
	}

	start := time.Now()
	pal, err := extractPaletteFromImage("synthetic-1080p.png", img)
	if err != nil {
		t.Fatalf("extractPaletteFromImage error: %v", err)
	}
	if _, err := pal.ToTheme("dark"); err != nil {
		t.Fatalf("ToTheme(dark) error: %v", err)
	}
	if _, err := pal.ToTheme("light"); err != nil {
		t.Fatalf("ToTheme(light) error: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed > 50*time.Millisecond {
		t.Fatalf("palette extraction took %v, want < 50ms", elapsed)
	}
	if len(pal.Clusters) < 8 || len(pal.Clusters) > 12 {
		t.Fatalf("expected 8-12 clusters on rich gradient image, got %d", len(pal.Clusters))
	}

	// Also verify invalid mode fails cleanly.
	if _, err := pal.ToTheme("sepia"); err == nil {
		t.Fatal("expected error for unsupported mode")
	}

	// Ensure dominant/accent hue extraction preserves hue alignment on a clear dual-color image.
	dual := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 200; x++ {
			if x > 60 && x < 140 && y > 60 && y < 140 {
				dual.SetRGBA(x, y, color.RGBA{0xe8, 0x8a, 0x1a, 0xff}) // ~32 deg orange
			} else {
				dual.SetRGBA(x, y, color.RGBA{0x12, 0x24, 0x3b, 0xff}) // ~213 deg navy
			}
		}
	}
	dPal, err := extractPaletteFromImage("dual.png", dual)
	if err != nil {
		t.Fatalf("extract dual error: %v", err)
	}
	if math.Abs(shortestHueDelta(dPal.DarkHue, 213)) > 15 {
		t.Fatalf("expected dark hue near 213 (navy), got %.1f", dPal.DarkHue)
	}
	if math.Abs(shortestHueDelta(dPal.AccentHue, 32)) > 15 {
		t.Fatalf("expected accent hue near 32 (orange), got %.1f", dPal.AccentHue)
	}
}
