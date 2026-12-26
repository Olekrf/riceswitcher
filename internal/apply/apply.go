package apply

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

// Runner executes external CLI tools (swaymsg, makoctl, pkill).
type Runner interface {
	Run(name string, args ...string) error
}

// ExecRunner runs commands via os/exec.
type ExecRunner struct{}

// Run executes the command and returns a contextual error including stderr if it fails.
func (ExecRunner) Run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, msg)
		}
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// WallpaperResult describes the outcome of applying a wallpaper, including any
// dynamically regenerated theme and non-fatal reload warnings.
type WallpaperResult struct {
	Path         string
	DynamicTheme *theme.Theme
	Palette      *theme.ExtractedPalette
	Warnings     []string
}

// Applier updates configuration files, live desktop components, and state.json.
type Applier struct {
	Paths  config.Paths
	Runner Runner
	PtsDir string
}

// New constructs an Applier with default OS command execution and /dev/pts broadcasting.
func New(paths config.Paths) *Applier {
	return &Applier{
		Paths:  paths,
		Runner: ExecRunner{},
		PtsDir: "/dev/pts",
	}
}

// ResolveTheme loads a static theme by name or generates a dynamic theme ("dynamic",
// "dynamic-dark", or "dynamic-light") from the active wallpaper in state.json.
func (a *Applier) ResolveTheme(name string) (theme.Theme, error) {
	if mode, canonicalID, isDyn := theme.ParseDynamicMode(name); isDyn {
		st, err := config.LoadState(a.Paths.StateFile)
		if err != nil {
			return theme.Theme{}, err
		}
		if strings.TrimSpace(st.Wallpaper) == "" {
			return theme.Theme{}, fmt.Errorf("cannot apply %s: no active wallpaper set in state.json (run 'riceswitcher wp <path>' first)", canonicalID)
		}
		if _, err := os.Stat(st.Wallpaper); errors.Is(err, os.ErrNotExist) {
			return theme.Theme{}, fmt.Errorf("cannot apply %s: active wallpaper not found: %s", canonicalID, st.Wallpaper)
		}
		return theme.Generate(st.Wallpaper, mode)
	}

	return theme.Find(a.Paths.ThemesDir, name)
}

func (a *Applier) applyThemeCore(t theme.Theme) ([]string, error) {
	if err := t.Validate(); err != nil {
		return nil, fmt.Errorf("invalid theme %q: %w", t.Name, err)
	}

	if err := WriteSwayTheme(a.Paths.SwayThemeConf, t); err != nil {
		return nil, fmt.Errorf("sway config: %w", err)
	}
	if err := WriteFootTheme(a.Paths.FootThemeIni, t); err != nil {
		return nil, fmt.Errorf("foot config: %w", err)
	}
	if err := WriteWaybarColors(a.Paths.WaybarColors, t); err != nil {
		return nil, fmt.Errorf("waybar config: %w", err)
	}
	if err := WriteFuzzelTheme(a.Paths.FuzzelIni, t); err != nil {
		return nil, fmt.Errorf("fuzzel config: %w", err)
	}
	if err := WriteMakoTheme(a.Paths.MakoConfig, t); err != nil {
		return nil, fmt.Errorf("mako config: %w", err)
	}
	if err := WriteGTK3Theme(a.Paths.GTK3ColorsCSS, a.Paths.GTK3CSS, a.Paths.GTK3SettingsIni, t); err != nil {
		return nil, fmt.Errorf("gtk3 config: %w", err)
	}

	var warnings []string

	// Live update running foot terminals via OSC 10, OSC 11, and OSC 4 (0-15).
	BroadcastFootOSC(a.PtsDir, BuildOSCSequence(t))

	// Live reload Sway and immediately apply inner/outer gaps on all open workspaces.
	if err := ReloadSway(a.Runner, t); err != nil {
		warnings = append(warnings, fmt.Sprintf("sway reload skipped: %v", err))
	}

	// Reload Waybar without flicker (ignore error if not running).
	ReloadWaybar(a.Runner)

	// Reload Mako notifications (non-fatal if mako is not running).
	if err := ReloadMako(a.Runner); err != nil {
		warnings = append(warnings, fmt.Sprintf("mako reload skipped: %v", err))
	}

	return warnings, nil
}

// ApplyTheme writes all component configs, reloads live services, updates running foot terminals,
// and saves the active theme name to state.json. Non-fatal reload issues (e.g. a daemon not running)
// are returned as warnings.
func (a *Applier) ApplyTheme(t theme.Theme) ([]string, error) {
	warnings, err := a.applyThemeCore(t)
	if err != nil {
		return warnings, err
	}

	// Persist active theme while preserving saved wallpaper.
	st, err := config.LoadState(a.Paths.StateFile)
	if err != nil {
		return warnings, err
	}
	themeKey := t.ID
	if themeKey == "" {
		themeKey = t.Name
	}
	st.Theme = themeKey
	if err := config.SaveState(a.Paths.StateFile, st); err != nil {
		return warnings, err
	}

	return warnings, nil
}

// ApplyWallpaper sets the Sway wallpaper via swaymsg and persists its absolute path to state.json.
// If the active theme in state.json is dynamic-dark or dynamic-light, it automatically regenerates
// and reapplies the palette in that mode for the new wallpaper.
func (a *Applier) ApplyWallpaper(input string) (WallpaperResult, error) {
	resolved, err := config.ResolveWallpaperPath(input, a.Paths.HomeDir, a.Paths.WallpapersDir)
	if err != nil {
		return WallpaperResult{}, err
	}

	st, err := config.LoadState(a.Paths.StateFile)
	if err != nil {
		return WallpaperResult{}, err
	}

	if mode, _, isDyn := theme.ParseDynamicMode(st.Theme); isDyn {
		return a.applyWallpaperDynamicResolved(resolved, mode, st)
	}

	if err := SetSwayWallpaper(a.Runner, resolved); err != nil {
		return WallpaperResult{}, fmt.Errorf("set sway wallpaper: %w", err)
	}

	st.Wallpaper = resolved
	if err := config.SaveState(a.Paths.StateFile, st); err != nil {
		return WallpaperResult{Path: resolved}, err
	}

	return WallpaperResult{Path: resolved}, nil
}

// ApplyWallpaperWithDynamic sets the Sway wallpaper and switches the active theme to the
// requested dynamic mode ("dark" or "light") generated from that wallpaper.
func (a *Applier) ApplyWallpaperWithDynamic(input string, mode string) (WallpaperResult, error) {
	resolved, err := config.ResolveWallpaperPath(input, a.Paths.HomeDir, a.Paths.WallpapersDir)
	if err != nil {
		return WallpaperResult{}, err
	}

	st, err := config.LoadState(a.Paths.StateFile)
	if err != nil {
		return WallpaperResult{}, err
	}

	return a.applyWallpaperDynamicResolved(resolved, mode, st)
}

func (a *Applier) applyWallpaperDynamicResolved(resolved, mode string, st config.State) (WallpaperResult, error) {
	pal, err := theme.ExtractPalette(resolved)
	if err != nil {
		return WallpaperResult{}, fmt.Errorf("extract wallpaper palette: %w", err)
	}
	genTheme, err := pal.ToTheme(mode)
	if err != nil {
		return WallpaperResult{}, fmt.Errorf("generate dynamic theme: %w", err)
	}

	warnings, err := a.applyThemeCore(genTheme)
	if err != nil {
		return WallpaperResult{Path: resolved, DynamicTheme: &genTheme, Palette: &pal, Warnings: warnings}, err
	}

	if err := SetSwayWallpaper(a.Runner, resolved); err != nil {
		return WallpaperResult{Path: resolved, DynamicTheme: &genTheme, Palette: &pal, Warnings: warnings}, fmt.Errorf("set sway wallpaper: %w", err)
	}

	st.Theme = genTheme.ID
	st.Wallpaper = resolved
	if err := config.SaveState(a.Paths.StateFile, st); err != nil {
		return WallpaperResult{Path: resolved, DynamicTheme: &genTheme, Palette: &pal, Warnings: warnings}, err
	}

	return WallpaperResult{
		Path:         resolved,
		DynamicTheme: &genTheme,
		Palette:      &pal,
		Warnings:     warnings,
	}, nil
}

// Restore reapplies the last saved theme and wallpaper from state.json.
// When state.json specifies dynamic-dark or dynamic-light, it regenerates the palette
// from the saved wallpaper path before applying both.
func (a *Applier) Restore() ([]string, error) {
	st, err := config.LoadState(a.Paths.StateFile)
	if err != nil {
		return nil, err
	}

	var warnings []string

	if st.Theme != "" {
		if mode, canonicalID, isDyn := theme.ParseDynamicMode(st.Theme); isDyn {
			if strings.TrimSpace(st.Wallpaper) == "" {
				warnings = append(warnings, fmt.Sprintf("restore theme %s: no saved wallpaper in state.json", canonicalID))
			} else if _, err := os.Stat(st.Wallpaper); errors.Is(err, os.ErrNotExist) {
				warnings = append(warnings, fmt.Sprintf("restore theme %s: saved wallpaper not found: %s", canonicalID, st.Wallpaper))
			} else {
				t, err := theme.Generate(st.Wallpaper, mode)
				if err != nil {
					warnings = append(warnings, fmt.Sprintf("restore theme %s: %v", canonicalID, err))
				} else {
					w, err := a.ApplyTheme(t)
					warnings = append(warnings, w...)
					if err != nil {
						return warnings, fmt.Errorf("restore theme %q: %w", canonicalID, err)
					}
				}
			}
		} else {
			t, err := theme.Find(a.Paths.ThemesDir, st.Theme)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("restore theme: %v", err))
			} else {
				w, err := a.ApplyTheme(t)
				warnings = append(warnings, w...)
				if err != nil {
					return warnings, fmt.Errorf("restore theme %q: %w", st.Theme, err)
				}
			}
		}
	}

	if st.Wallpaper != "" {
		if _, err := os.Stat(st.Wallpaper); errors.Is(err, os.ErrNotExist) {
			warnings = append(warnings, fmt.Sprintf("saved wallpaper not found: %s", st.Wallpaper))
		} else if err := SetSwayWallpaper(a.Runner, st.Wallpaper); err != nil {
			warnings = append(warnings, fmt.Sprintf("restore wallpaper: %v", err))
		}
	}

	return warnings, nil
}
