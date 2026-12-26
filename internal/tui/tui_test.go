package tui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Olekrf/riceswitcher/internal/apply"
	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

type noopRunner struct {
	cmds []string
}

func (r *noopRunner) Run(name string, args ...string) error {
	r.cmds = append(r.cmds, name+" "+strings.Join(args, " "))
	return nil
}

func writePNG(t *testing.T, path string, bg, accent color.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := 0; y < 96; y++ {
		for x := 0; x < 96; x++ {
			if x > 24 && x < 72 && y > 24 && y < 72 {
				img.SetRGBA(x, y, accent)
			} else {
				img.SetRGBA(x, y, bg)
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func setupTestEnv(t *testing.T) (config.Paths, *apply.Applier, string) {
	t.Helper()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfg := filepath.Join(home, ".config")
	paths := config.PathsFrom(home, cfg)

	if err := os.MkdirAll(paths.ThemesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	themeJSON := `{
  "name": "gruvbox-dark",
  "gaps_inner": 4,
  "gaps_outer": 0,
  "border_width": 2,
  "colors": {
    "bg": "#282828",
    "bg_alt": "#3c3836",
    "fg": "#ebdbb2",
    "fg_dim": "#a89984",
    "accent": "#d79921",
    "urgent": "#fb4934",
    "border_active": "#d79921",
    "border_inactive": "#504945",
    "ansi": [
      "#282828","#cc241d","#98971a","#d79921","#458588","#b16286","#689d6a","#a89984",
      "#928374","#fb4934","#b8bb26","#fabd2f","#83a598","#d3869b","#8ec07c","#ebdbb2"
    ]
  }
}`
	if err := os.WriteFile(filepath.Join(paths.ThemesDir, "gruvbox-dark.json"), []byte(themeJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	wpPath := filepath.Join(paths.WallpapersDir, "sunset.png")
	writePNG(t, wpPath, color.RGBA{0x1c, 0x18, 0x30, 0xff}, color.RGBA{0xf0, 0x7c, 0x2a, 0xff})

	applier := &apply.Applier{
		Paths:  paths,
		Runner: &noopRunner{},
		PtsDir: "",
	}
	return paths, applier, wpPath
}

func TestTUINavigationAndRender(t *testing.T) {
	paths, applier, _ := setupTestEnv(t)

	m, err := NewModel(paths, applier)
	if err != nil {
		t.Fatalf("NewModel error: %v", err)
	}

	// Simulate 84x24 window size (floating Sway window).
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 84, Height: 24})
	m = updated.(Model)

	// Themes list should include dynamic-dark, dynamic-light, and static gruvbox-dark.
	view := m.View()
	firstLine := strings.SplitN(view, "\n", 2)[0]
	if strings.Contains(strings.ToLower(firstLine), "rice") {
		t.Fatalf("header should not show program name 'rice': %q", firstLine)
	}
	for _, want := range []string{"dynamic-dark", "dynamic-light", "gruvbox-dark", "d/D"} {
		if !strings.Contains(view, want) {
			t.Fatalf("initial view missing %q:\n%s", want, view)
		}
	}

	// Pressing enter on dynamic-dark without active wallpaper shows clear warning status.
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("expected no async apply cmd when no wallpaper is active")
	}
	if m.statusKind != statusWarn || !strings.Contains(m.statusMsg, "No active wallpaper") {
		t.Fatalf("expected clear warning status, got (%v, %q)", m.statusKind, m.statusMsg)
	}

	// Move cursor down twice to highlight static gruvbox-dark and verify ANSI preview.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	view = m.View()
	if !strings.Contains(view, "ANSI 0–7") || !strings.Contains(view, "#282828") {
		t.Fatalf("static theme preview missing expected swatches:\n%s", view)
	}

	// Switch to Wallpapers tab with 'l'.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	m = updated.(Model)
	if m.activeTab != tabWallpapers {
		t.Fatalf("expected tabWallpapers after 'l', got %v", m.activeTab)
	}
	wpView := m.View()
	if !strings.Contains(wpView, "dynamic-dark") || !strings.Contains(wpView, "dynamic-light") {
		t.Fatalf("wallpaper preview missing d/D hints:\n%s", wpView)
	}

	// Switch back to Themes tab with 'h'.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	m = updated.(Model)
	if m.activeTab != tabThemes {
		t.Fatalf("expected tabThemes after 'h', got %v", m.activeTab)
	}

	// Toggle with Tab.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	if m.activeTab != tabWallpapers {
		t.Fatalf("expected tabWallpapers after Tab, got %v", m.activeTab)
	}
}

func TestTUIDynamicKeybindsAndPreviewCache(t *testing.T) {
	paths, applier, wpPath := setupTestEnv(t)

	m, err := NewModel(paths, applier)
	if err != nil {
		t.Fatalf("NewModel error: %v", err)
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 90, Height: 26})
	m = updated.(Model)

	// Switch to Wallpapers tab and press 'd' (wallpaper + dynamic-dark).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	m = updated.(Model)

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected async cmd for 'd' keybind")
	}
	doneMsg := cmd()
	updated, _ = m.Update(doneMsg)
	m = updated.(Model)

	if m.activeTheme != theme.DynamicDarkID || m.activeWallpaper != wpPath {
		t.Fatalf("after 'd': activeTheme=%q activeWallpaper=%q", m.activeTheme, m.activeWallpaper)
	}
	if _, cached := m.paletteCache[wpPath]; !cached {
		t.Fatal("expected extracted palette to be cached in memory per wallpaper path")
	}

	// Switch to Themes tab -> dynamic-dark should show live swatches + ANSI blocks.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	m = updated.(Model)
	darkView := m.View()
	if !strings.Contains(darkView, "ANSI 0–7") || !strings.Contains(darkView, "from sunset.png") {
		t.Fatalf("dynamic-dark live preview missing expected content:\n%s", darkView)
	}

	// Move to dynamic-light with 'j' -> instant cached preview.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	lightView := m.View()
	if !strings.Contains(lightView, "dynamic-light") || !strings.Contains(lightView, "ANSI 0–7") {
		t.Fatalf("dynamic-light live preview missing expected content:\n%s", lightView)
	}

	// Switch back to Wallpapers tab and press 'D' (Shift+d -> wallpaper + dynamic-light).
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	m = updated.(Model)
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected async cmd for 'D' keybind")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)

	if m.activeTheme != theme.DynamicLightID {
		t.Fatalf("after 'D': activeTheme=%q, want %q", m.activeTheme, theme.DynamicLightID)
	}

	// Verify state.json persisted dynamic-light and wallpaper.
	st, err := config.LoadState(paths.StateFile)
	if err != nil {
		t.Fatalf("LoadState error: %v", err)
	}
	if st.Theme != theme.DynamicLightID || st.Wallpaper != wpPath {
		t.Fatalf("state.json = %+v, want theme=%s wallpaper=%s", st, theme.DynamicLightID, wpPath)
	}

	// Verify 'a' auto-match still matches static gruvbox-dark (not virtual dynamic themes).
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected async cmd for 'a' keybind")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if m.activeTheme != "gruvbox-dark" {
		t.Fatalf("after 'a': activeTheme=%q, want gruvbox-dark", m.activeTheme)
	}
}
