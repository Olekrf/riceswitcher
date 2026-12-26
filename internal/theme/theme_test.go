package theme

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func starterThemesForTest() []Theme {
	return []Theme{
		{
			ID: "gruvbox-dark", Name: "gruvbox-dark", GapsInner: 4, GapsOuter: 0, BorderWidth: 2,
			Colors: Colors{
				Bg: "#282828", BgAlt: "#3c3836", Fg: "#ebdbb2", FgDim: "#a89984",
				Accent: "#d79921", Urgent: "#fb4934", BorderActive: "#d79921", BorderInactive: "#504945",
				ANSI: []string{
					"#282828", "#cc241d", "#98971a", "#d79921", "#458588", "#b16286", "#689d6a", "#a89984",
					"#928374", "#fb4934", "#b8bb26", "#fabd2f", "#83a598", "#d3869b", "#8ec07c", "#ebdbb2",
				},
			},
		},
		{
			ID: "void-mono", Name: "void-mono", GapsInner: 4, GapsOuter: 0, BorderWidth: 1,
			Colors: Colors{
				Bg: "#0e0f12", BgAlt: "#181a1f", Fg: "#e6e8ec", FgDim: "#6e737d",
				Accent: "#ffffff", Urgent: "#d06060", BorderActive: "#d0d4dc", BorderInactive: "#2a2d34",
				ANSI: []string{
					"#18191c", "#8c8f96", "#a6aab2", "#c2c6ce", "#989da6", "#b0b4bc", "#cfd3db", "#dfe2e8",
					"#4b4f57", "#a8acb4", "#c0c4cc", "#dcdfe6", "#b4b8c0", "#cacdd4", "#e8ebf0", "#ffffff",
				},
			},
		},
		{
			ID: "nord", Name: "nord", GapsInner: 6, GapsOuter: 2, BorderWidth: 2,
			Colors: Colors{
				Bg: "#2e3440", BgAlt: "#3b4252", Fg: "#d8dee9", FgDim: "#616e88",
				Accent: "#88c0d0", Urgent: "#bf616a", BorderActive: "#88c0d0", BorderInactive: "#4c566a",
				ANSI: []string{
					"#3b4252", "#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#88c0d0", "#e5e9f0",
					"#4c566a", "#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#8fbcbb", "#eceff4",
				},
			},
		},
		{
			ID: "everforest", Name: "everforest", GapsInner: 6, GapsOuter: 0, BorderWidth: 2,
			Colors: Colors{
				Bg: "#272e33", BgAlt: "#2e383c", Fg: "#d3c6aa", FgDim: "#859289",
				Accent: "#a7c080", Urgent: "#e67e80", BorderActive: "#a7c080", BorderInactive: "#414b50",
				ANSI: []string{
					"#414b50", "#e67e80", "#a7c080", "#dbbc7f", "#7fbbb3", "#d699b6", "#83c092", "#d3c6aa",
					"#4f5b58", "#e67e80", "#a7c080", "#dbbc7f", "#7fbbb3", "#d699b6", "#83c092", "#d3c6aa",
				},
			},
		},
	}
}

func writeTestImage(t *testing.T, path string, bg, accent color.RGBA, asJPEG bool) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 160, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 160; x++ {
			if y > 25 && y < 75 && x > 40 && x < 120 {
				img.SetRGBA(x, y, accent)
			} else {
				img.SetRGBA(x, y, bg)
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create test image: %v", err)
	}
	defer f.Close()
	if asJPEG {
		if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
			t.Fatalf("encode jpeg: %v", err)
		}
		return
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}

func TestNormalizeAndValidate(t *testing.T) {
	themes := starterThemesForTest()
	for i := range themes {
		if err := themes[i].Validate(); err != nil {
			t.Fatalf("theme %s failed validation: %v", themes[i].ID, err)
		}
	}

	got, err := NormalizeHex("AABBCC")
	if err != nil || got != "#aabbcc" {
		t.Fatalf("NormalizeHex = (%q, %v), want (#aabbcc, nil)", got, err)
	}
	if _, err := NormalizeHex("#12345"); err == nil {
		t.Fatal("expected error for 5-digit hex")
	}
}

func TestMatchThemeAcrossPalettes(t *testing.T) {
	dir := t.TempDir()
	themes := starterThemesForTest()

	cases := []struct {
		name   string
		bg     color.RGBA
		accent color.RGBA
		jpeg   bool
		wantID string
	}{
		{
			name:   "warm golden autumn -> gruvbox-dark",
			bg:     color.RGBA{0x2b, 0x26, 0x22, 0xff},
			accent: color.RGBA{0xd8, 0x9b, 0x24, 0xff},
			jpeg:   false,
			wantID: "gruvbox-dark",
		},
		{
			name:   "icy arctic blue -> nord",
			bg:     color.RGBA{0x2c, 0x34, 0x42, 0xff},
			accent: color.RGBA{0x84, 0xbe, 0xd2, 0xff},
			jpeg:   true,
			wantID: "nord",
		},
		{
			name:   "mossy forest green -> everforest",
			bg:     color.RGBA{0x25, 0x2e, 0x30, 0xff},
			accent: color.RGBA{0xa4, 0xbe, 0x7e, 0xff},
			jpeg:   false,
			wantID: "everforest",
		},
		{
			name:   "dark monochrome -> void-mono",
			bg:     color.RGBA{0x10, 0x11, 0x13, 0xff},
			accent: color.RGBA{0xd8, 0xd9, 0xdc, 0xff},
			jpeg:   false,
			wantID: "void-mono",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ext := ".png"
			if tc.jpeg {
				ext = ".jpg"
			}
			imgPath := filepath.Join(dir, tc.wantID+ext)
			writeTestImage(t, imgPath, tc.bg, tc.accent, tc.jpeg)

			res, err := MatchTheme(imgPath, themes)
			if err != nil {
				t.Fatalf("MatchTheme error: %v", err)
			}
			if res.Theme.ID != tc.wantID {
				t.Fatalf("MatchTheme picked %q (dist=%.2f, mono=%v, dom=%s), want %q",
					res.Theme.ID, res.Distance, res.Profile.IsMonochrome, res.Profile.DominantHex, tc.wantID)
			}
		})
	}
}
