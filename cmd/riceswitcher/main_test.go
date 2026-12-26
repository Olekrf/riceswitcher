package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Olekrf/riceswitcher/internal/config"
)

func writeCLITestWallpaper(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 80, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 80; x++ {
			if x > 20 && x < 60 && y > 20 && y < 60 {
				img.SetRGBA(x, y, color.RGBA{0xeb, 0x8c, 0x34, 0xff})
			} else {
				img.SetRGBA(x, y, color.RGBA{0x18, 0x22, 0x34, 0xff})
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

func TestCLIDynamicThemeAndRestore(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfg := filepath.Join(home, ".config")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("PATH", "") // Ensure external tools (swaymsg/makoctl) are not invoked against host desktop

	paths := config.PathsFrom(home, cfg)

	// 1. Dynamic theme fails cleanly when no wallpaper is set.
	if code := run([]string{"theme", "dynamic-dark"}); code == 0 {
		t.Fatal("expected non-zero exit when no wallpaper is set")
	}

	// 2. Save a wallpaper in state.json and test dynamic alias, dynamic-dark, dynamic-light, restore, list.
	wp := filepath.Join(paths.WallpapersDir, "test.png")
	writeCLITestWallpaper(t, wp)
	if err := config.SaveState(paths.StateFile, config.State{Wallpaper: wp}); err != nil {
		t.Fatal(err)
	}

	if code := run([]string{"theme", "dynamic"}); code != 0 {
		t.Fatalf("riceswitcher theme dynamic exited %d, want 0", code)
	}
	st, err := config.LoadState(paths.StateFile)
	if err != nil || st.Theme != "dynamic-dark" {
		t.Fatalf("after 'theme dynamic': state=%+v err=%v", st, err)
	}

	if code := run([]string{"theme", "dynamic-light"}); code != 0 {
		t.Fatalf("riceswitcher theme dynamic-light exited %d, want 0", code)
	}
	st, err = config.LoadState(paths.StateFile)
	if err != nil || st.Theme != "dynamic-light" {
		t.Fatalf("after 'theme dynamic-light': state=%+v err=%v", st, err)
	}
	gtkIni, err := os.ReadFile(paths.GTK3SettingsIni)
	if err != nil || !strings.Contains(string(gtkIni), "gtk-application-prefer-dark-theme=0\n") {
		t.Fatalf("gtk settings.ini invalid: err=%v content=%q", err, string(gtkIni))
	}

	if code := run([]string{"restore"}); code != 0 {
		t.Fatalf("riceswitcher restore exited %d, want 0", code)
	}
	if code := run([]string{"list"}); code != 0 {
		t.Fatalf("riceswitcher list exited %d, want 0", code)
	}
}
