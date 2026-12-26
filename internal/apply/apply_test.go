package apply

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

type recordedCmd struct {
	name string
	args []string
}

type fakeRunner struct {
	cmds []recordedCmd
}

func (f *fakeRunner) Run(name string, args ...string) error {
	f.cmds = append(f.cmds, recordedCmd{name: name, args: append([]string(nil), args...)})
	return nil
}

func sampleTheme() theme.Theme {
	return theme.Theme{
		ID:          "gruvbox-dark",
		Name:        "gruvbox-dark",
		GapsInner:   4,
		GapsOuter:   0,
		BorderWidth: 2,
		Colors: theme.Colors{
			Bg:             "#282828",
			BgAlt:          "#3c3836",
			Fg:             "#ebdbb2",
			FgDim:          "#a89984",
			Accent:         "#d79921",
			Urgent:         "#fb4934",
			BorderActive:   "#d79921",
			BorderInactive: "#504945",
			ANSI: []string{
				"#282828", "#cc241d", "#98971a", "#d79921", "#458588", "#b16286", "#689d6a", "#a89984",
				"#928374", "#fb4934", "#b8bb26", "#fabd2f", "#83a598", "#d3869b", "#8ec07c", "#ebdbb2",
			},
		},
	}
}

func writeTestWallpaper(t *testing.T, path string, bg, accent color.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			if x > 32 && x < 96 && y > 32 && y < 96 {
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

func TestRenderFootThemeAndOSC(t *testing.T) {
	th := sampleTheme()
	ini := RenderFootTheme(th)

	if !strings.Contains(ini, "[colors-dark]\n") {
		t.Fatalf("missing [colors-dark] section:\n%s", ini)
	}
	if strings.Contains(ini, "background=#") || !strings.Contains(ini, "background=282828\n") {
		t.Fatalf("foot background should be 6-digit hex without '#':\n%s", ini)
	}
	if !strings.Contains(ini, "regular0=282828\n") || !strings.Contains(ini, "bright7=ebdbb2\n") {
		t.Fatalf("missing ANSI colors in foot theme:\n%s", ini)
	}

	osc := BuildOSCSequence(th)
	if !bytes.Contains(osc, []byte("\x1b]10;#ebdbb2\x1b\\")) {
		t.Fatalf("missing OSC 10 foreground sequence")
	}
	if !bytes.Contains(osc, []byte("\x1b]11;#282828\x1b\\")) {
		t.Fatalf("missing OSC 11 background sequence")
	}
	if !bytes.Contains(osc, []byte("\x1b]4;0;#282828\x1b\\")) || !bytes.Contains(osc, []byte("\x1b]4;15;#ebdbb2\x1b\\")) {
		t.Fatalf("missing OSC 4 ANSI sequences")
	}
}

func TestFootWritesColorsDarkForLightDynamicTheme(t *testing.T) {
	wp := filepath.Join(t.TempDir(), "sky.png")
	writeTestWallpaper(t, wp, color.RGBA{0x18, 0x2c, 0x45, 0xff}, color.RGBA{0xe6, 0x8a, 0x2e, 0xff})

	lightTheme, err := theme.Generate(wp, "light")
	if err != nil {
		t.Fatalf("Generate(light) error: %v", err)
	}

	ini := RenderFootTheme(lightTheme)
	if !strings.Contains(ini, "[colors-dark]\n") {
		t.Fatalf("dynamic-light must still write [colors-dark] for foot compatibility:\n%s", ini)
	}
	if strings.Contains(ini, "[colors-light]") {
		t.Fatalf("unexpected [colors-light] section:\n%s", ini)
	}
	if !strings.Contains(ini, "background="+theme.StripHash(lightTheme.Colors.Bg)+"\n") {
		t.Fatalf("missing light background in [colors-dark]:\n%s", ini)
	}

	osc := BuildOSCSequence(lightTheme)
	if !bytes.Contains(osc, []byte("\x1b]11;"+lightTheme.Colors.Bg+"\x1b\\")) {
		t.Fatalf("missing OSC 11 for dynamic-light")
	}
}

func TestUpdateFuzzelINIPreservesMain(t *testing.T) {
	th := sampleTheme()
	existing := `[main]
font=monospace:size=12
width=36
lines=8

include=~/.config/fuzzel/theme.ini

[border]
width=2
radius=0
`
	updated := UpdateFuzzelINI(existing, th)
	if !strings.Contains(updated, "font=monospace:size=12\n") || !strings.Contains(updated, "width=36\n") {
		t.Fatalf("[main] settings were not preserved:\n%s", updated)
	}
	if !strings.Contains(updated, "[border]\nwidth=2\nradius=0\n") {
		t.Fatalf("[border] section was not preserved:\n%s", updated)
	}
	if !strings.Contains(updated, "[colors]\nbackground=282828ff\n") || !strings.Contains(updated, "border=d79921ff\n") {
		t.Fatalf("[colors] section missing expected RRGGBBff values:\n%s", updated)
	}

	// Re-applying with a second update should replace [colors] cleanly without duplicating it.
	second := UpdateFuzzelINI(updated, th)
	if strings.Count(second, "[colors]") != 1 {
		t.Fatalf("expected exactly one [colors] section after re-apply:\n%s", second)
	}
}

func TestUpdateMakoConfigPreservesSettingsAndSections(t *testing.T) {
	th := sampleTheme()
	existing := `font=monospace 11
background-color=#12141a
text-color=#d2d4dc
border-color=#9aa4b5
border-size=2
border-radius=0
padding=10
default-timeout=5000

[urgency=high]
border-color=#ff0000
default-timeout=0
`
	updated := UpdateMakoConfig(existing, th)
	if !strings.Contains(updated, "font=monospace 11\n") || !strings.Contains(updated, "default-timeout=5000\n") {
		t.Fatalf("unrelated global settings lost:\n%s", updated)
	}
	if !strings.Contains(updated, "background-color=#282828\n") ||
		!strings.Contains(updated, "text-color=#ebdbb2\n") ||
		!strings.Contains(updated, "border-color=#d79921\n") {
		t.Fatalf("global color keys not updated:\n%s", updated)
	}
	if !strings.Contains(updated, "[urgency=high]\nborder-color=#ff0000\n") {
		t.Fatalf("criteria section [urgency=high] should not be overwritten:\n%s", updated)
	}
}

func TestGTK3ColorsCSSAndPreserveCustomRules(t *testing.T) {
	th := sampleTheme()
	css := RenderGTK3ColorsCSS(th)

	requiredTokens := []string{
		"@define-color theme_bg_color #282828;",
		"@define-color theme_fg_color #ebdbb2;",
		"@define-color theme_base_color #3c3836;",
		"@define-color theme_text_color #ebdbb2;",
		"@define-color theme_selected_bg_color #d79921;",
		"@define-color theme_selected_fg_color #282828;",
		"@define-color insensitive_fg_color #a89984;",
		"@define-color borders #504945;",
		"@define-color unfocused_borders #504945;",
		"window,",
		"menubar {",
		"toolbar {",
		"notebook {",
		"treeview.view,",
		"entry {",
		"menu {",
		"menuitem {",
		"scrollbar {",
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(css, tok) {
			t.Fatalf("GTK3 colors.css missing %q:\n%s", tok, css)
		}
	}

	// gtk.css empty -> adds @import
	if got := UpdateGTK3CSS(""); got != "@import \"colors.css\";\n" {
		t.Fatalf("UpdateGTK3CSS(empty) = %q", got)
	}

	// gtk.css with existing custom rules -> prepends @import without losing custom rules
	custom := "/* custom pcmanfm tweak */\nwindow decoration {\n    border-radius: 0;\n}\n"
	updated := UpdateGTK3CSS(custom)
	if !strings.HasPrefix(updated, "@import \"colors.css\";\n") {
		t.Fatalf("expected @import at top:\n%s", updated)
	}
	if !strings.Contains(updated, "border-radius: 0;") {
		t.Fatalf("custom rule was lost:\n%s", updated)
	}
	// Idempotent re-run
	if again := UpdateGTK3CSS(updated); again != updated {
		t.Fatalf("UpdateGTK3CSS not idempotent:\nfirst:\n%s\nsecond:\n%s", updated, again)
	}

	// settings.ini preserves existing settings and toggles dark preference cleanly
	existingSettings := `[Settings]
gtk-theme-name=Adwaita
gtk-icon-theme-name=Papirus
gtk-font-name=Inter 10
gtk-cursor-theme-name=Adwaita
gtk-application-prefer-dark-theme=0

[Other]
foo=bar
`
	darkSettings := UpdateGTK3SettingsINI(existingSettings, true)
	for _, want := range []string{
		"gtk-theme-name=Adwaita\n",
		"gtk-icon-theme-name=Papirus\n",
		"gtk-font-name=Inter 10\n",
		"gtk-cursor-theme-name=Adwaita\n",
		"gtk-application-prefer-dark-theme=1\n",
		"[Other]\nfoo=bar\n",
	} {
		if !strings.Contains(darkSettings, want) {
			t.Fatalf("dark settings.ini missing %q:\n%s", want, darkSettings)
		}
	}
	lightSettings := UpdateGTK3SettingsINI(darkSettings, false)
	if !strings.Contains(lightSettings, "gtk-application-prefer-dark-theme=0\n") ||
		strings.Count(lightSettings, "gtk-application-prefer-dark-theme=") != 1 {
		t.Fatalf("light settings.ini invalid:\n%s", lightSettings)
	}
}

func TestApplierEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfg := filepath.Join(home, ".config")
	paths := config.PathsFrom(home, cfg)

	wpPath := filepath.Join(paths.WallpapersDir, "my wallpaper.png")
	writeTestWallpaper(t, wpPath, color.RGBA{0x1c, 0x2a, 0x3a, 0xff}, color.RGBA{0xe5, 0x8f, 0x2a, 0xff})

	runner := &fakeRunner{}
	applier := &Applier{
		Paths:  paths,
		Runner: runner,
		PtsDir: "", // skip /dev/pts writes in test
	}

	th := sampleTheme()
	warnings, err := applier.ApplyTheme(th)
	if err != nil {
		t.Fatalf("ApplyTheme error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}

	// Verify all 6 config targets exist and have expected contents.
	swayData, err := os.ReadFile(paths.SwayThemeConf)
	if err != nil || !strings.Contains(string(swayData), "gaps inner 4\n") || !strings.Contains(string(swayData), "default_border pixel 2\n") {
		t.Fatalf("sway theme.conf invalid: err=%v content=%q", err, string(swayData))
	}
	waybarData, err := os.ReadFile(paths.WaybarColors)
	if err != nil || !strings.Contains(string(waybarData), "@define-color accent #d79921;") {
		t.Fatalf("waybar colors.css invalid: err=%v content=%q", err, string(waybarData))
	}
	gtkColors, err := os.ReadFile(paths.GTK3ColorsCSS)
	if err != nil || !strings.Contains(string(gtkColors), "@define-color theme_bg_color #282828;") {
		t.Fatalf("gtk3 colors.css invalid: err=%v content=%q", err, string(gtkColors))
	}
	gtkCSS, err := os.ReadFile(paths.GTK3CSS)
	if err != nil || !strings.Contains(string(gtkCSS), `@import "colors.css";`) {
		t.Fatalf("gtk3 gtk.css invalid: err=%v content=%q", err, string(gtkCSS))
	}
	gtkSettings, err := os.ReadFile(paths.GTK3SettingsIni)
	if err != nil || !strings.Contains(string(gtkSettings), "gtk-application-prefer-dark-theme=1\n") {
		t.Fatalf("gtk3 settings.ini invalid: err=%v content=%q", err, string(gtkSettings))
	}

	// Verify exact live reload commands invoked.
	wantCmds := []recordedCmd{
		{name: "swaymsg", args: []string{"-q", "reload"}},
		{name: "swaymsg", args: []string{"-q", "gaps", "inner", "all", "set", "4"}},
		{name: "swaymsg", args: []string{"-q", "gaps", "outer", "all", "set", "0"}},
		{name: "pkill", args: []string{"-SIGUSR2", "waybar"}},
		{name: "makoctl", args: []string{"reload"}},
	}
	if !reflect.DeepEqual(runner.cmds, wantCmds) {
		t.Fatalf("commands = %#v\nwant     = %#v", runner.cmds, wantCmds)
	}

	// Verify ApplyWallpaper sets swaymsg with quoted path and preserves saved static theme in state.json.
	runner.cmds = nil
	res, err := applier.ApplyWallpaper("my wallpaper.png")
	if err != nil {
		t.Fatalf("ApplyWallpaper error: %v", err)
	}
	if res.Path != wpPath {
		t.Fatalf("resolved = %q, want %q", res.Path, wpPath)
	}
	if res.DynamicTheme != nil {
		t.Fatalf("expected no dynamic theme regeneration for static theme, got %+v", res.DynamicTheme)
	}
	if len(runner.cmds) != 1 || runner.cmds[0].name != "swaymsg" || !strings.Contains(runner.cmds[0].args[1], `bg "`+wpPath+`" fill`) {
		t.Fatalf("unexpected wallpaper command: %#v", runner.cmds)
	}

	st, err := config.LoadState(paths.StateFile)
	if err != nil {
		t.Fatalf("LoadState error: %v", err)
	}
	if st.Theme != "gruvbox-dark" || st.Wallpaper != wpPath {
		t.Fatalf("state = %+v, want theme=gruvbox-dark wallpaper=%s", st, wpPath)
	}
}

func TestDynamicThemeLifecycleAutoUpdateAndRestore(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfg := filepath.Join(home, ".config")
	paths := config.PathsFrom(home, cfg)

	runner := &fakeRunner{}
	applier := &Applier{
		Paths:  paths,
		Runner: runner,
		PtsDir: "",
	}

	// 1. Selecting dynamic-dark before any wallpaper is set should fail clearly.
	if _, err := applier.ResolveTheme("dynamic-dark"); err == nil {
		t.Fatal("expected error when resolving dynamic-dark without active wallpaper")
	}

	// Create two distinctly colored wallpapers.
	wpOcean := filepath.Join(paths.WallpapersDir, "ocean.png")
	wpForest := filepath.Join(paths.WallpapersDir, "forest.png")
	writeTestWallpaper(t, wpOcean, color.RGBA{0x12, 0x24, 0x42, 0xff}, color.RGBA{0x38, 0xc6, 0xe8, 0xff})
	writeTestWallpaper(t, wpForest, color.RGBA{0x1a, 0x2e, 0x1e, 0xff}, color.RGBA{0xd4, 0x9b, 0x28, 0xff})

	// Set initial wallpaper.
	if _, err := applier.ApplyWallpaper("ocean.png"); err != nil {
		t.Fatalf("ApplyWallpaper(ocean) error: %v", err)
	}

	// 2. Apply via "dynamic" alias -> canonical dynamic-dark.
	dynDark, err := applier.ResolveTheme("dynamic")
	if err != nil {
		t.Fatalf("ResolveTheme(dynamic) error: %v", err)
	}
	if dynDark.ID != theme.DynamicDarkID {
		t.Fatalf("alias dynamic resolved to %q, want %q", dynDark.ID, theme.DynamicDarkID)
	}
	if _, err := applier.ApplyTheme(dynDark); err != nil {
		t.Fatalf("ApplyTheme(dynamic-dark) error: %v", err)
	}
	st, _ := config.LoadState(paths.StateFile)
	if st.Theme != theme.DynamicDarkID {
		t.Fatalf("state theme = %q, want %q", st.Theme, theme.DynamicDarkID)
	}
	oceanBg := dynDark.Colors.Bg

	// 3. Changing wallpaper while dynamic-dark is active auto-regenerates and reapplies dynamic-dark.
	res, err := applier.ApplyWallpaper("forest.png")
	if err != nil {
		t.Fatalf("ApplyWallpaper(forest) error: %v", err)
	}
	if res.DynamicTheme == nil || res.DynamicTheme.ID != theme.DynamicDarkID {
		t.Fatalf("expected auto-updated dynamic-dark theme, got %+v", res.DynamicTheme)
	}
	if res.DynamicTheme.Colors.Bg == oceanBg {
		t.Fatalf("expected regenerated bg to change between ocean (%s) and forest (%s)", oceanBg, res.DynamicTheme.Colors.Bg)
	}
	swayData, _ := os.ReadFile(paths.SwayThemeConf)
	if !strings.Contains(string(swayData), res.DynamicTheme.Colors.Accent) {
		t.Fatalf("sway theme.conf not updated with forest dynamic accent %s:\n%s", res.DynamicTheme.Colors.Accent, string(swayData))
	}

	// 4. Switch to dynamic-light -> verify gtk-application-prefer-dark-theme=0 and foot [colors-dark].
	dynLight, err := applier.ResolveTheme("dynamic-light")
	if err != nil {
		t.Fatalf("ResolveTheme(dynamic-light) error: %v", err)
	}
	if _, err := applier.ApplyTheme(dynLight); err != nil {
		t.Fatalf("ApplyTheme(dynamic-light) error: %v", err)
	}
	gtkSettings, _ := os.ReadFile(paths.GTK3SettingsIni)
	if !strings.Contains(string(gtkSettings), "gtk-application-prefer-dark-theme=0\n") {
		t.Fatalf("expected prefer-dark-theme=0 for dynamic-light:\n%s", string(gtkSettings))
	}
	footIni, _ := os.ReadFile(paths.FootThemeIni)
	if !strings.Contains(string(footIni), "[colors-dark]\n") || !strings.Contains(string(footIni), theme.StripHash(dynLight.Colors.Bg)) {
		t.Fatalf("foot theme.ini invalid for dynamic-light:\n%s", string(footIni))
	}

	// 5. Restore with dynamic-light in state.json regenerates from saved wallpaper and applies both.
	runner.cmds = nil
	warnings, err := applier.Restore()
	if err != nil {
		t.Fatalf("Restore() error: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected restore warnings: %v", warnings)
	}
	lastCmd := runner.cmds[len(runner.cmds)-1]
	if lastCmd.name != "swaymsg" || !strings.Contains(lastCmd.args[1], wpForest) {
		t.Fatalf("expected restore to reapply wallpaper %s last, got %#v", wpForest, lastCmd)
	}
}
