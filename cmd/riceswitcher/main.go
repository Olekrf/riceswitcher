package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Olekrf/riceswitcher/internal/apply"
	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
	"github.com/Olekrf/riceswitcher/internal/tui"
)

const usageText = `riceswitcher — modular theme & wallpaper manager for Sway

Usage:
  riceswitcher                  Launch the interactive TUI
  riceswitcher theme <name>     Apply a static or dynamic theme (dynamic-dark, dynamic-light, dynamic)
  riceswitcher wp <path>        Set wallpaper via swaymsg and save it to state.json
  riceswitcher restore          Restore the last saved theme and wallpaper
  riceswitcher list             List available themes and wallpapers
  riceswitcher --help           Show this help message

Paths:
  Themes:      ~/.config/rice/themes/*.json
  State:       ~/.config/rice/state.json
  Wallpapers:  ~/Pictures/wallpapers/
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			fmt.Print(usageText)
			return 0
		}
	}

	paths, err := config.DefaultPaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "riceswitcher: %v\n", err)
		return 1
	}
	applier := apply.New(paths)

	if len(args) == 0 {
		if err := tui.Run(paths, applier); err != nil {
			fmt.Fprintf(os.Stderr, "riceswitcher: %v\n", err)
			return 1
		}
		return 0
	}

	switch args[0] {
	case "theme":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: riceswitcher theme <name>")
			return 2
		}
		t, err := applier.ResolveTheme(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "riceswitcher: %v\n", err)
			return 1
		}
		warnings, err := applier.ApplyTheme(t)
		for _, w := range warnings {
			fmt.Fprintf(os.Stderr, "riceswitcher: warning: %s\n", w)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "riceswitcher: %v\n", err)
			return 1
		}
		fmt.Printf("Applied theme: %s\n", t.Name)
		return 0

	case "wp":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: riceswitcher wp <path>")
			return 2
		}
		res, err := applier.ApplyWallpaper(args[1])
		for _, w := range res.Warnings {
			fmt.Fprintf(os.Stderr, "riceswitcher: warning: %s\n", w)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "riceswitcher: %v\n", err)
			return 1
		}
		fmt.Printf("Set wallpaper: %s\n", res.Path)
		if res.DynamicTheme != nil {
			fmt.Printf("Updated theme: %s\n", res.DynamicTheme.Name)
		}
		return 0

	case "restore":
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "usage: riceswitcher restore")
			return 2
		}
		warnings, err := applier.Restore()
		for _, w := range warnings {
			fmt.Fprintf(os.Stderr, "riceswitcher: warning: %s\n", w)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "riceswitcher: %v\n", err)
			return 1
		}
		return 0

	case "list":
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "usage: riceswitcher list")
			return 2
		}
		if err := cmdList(paths); err != nil {
			fmt.Fprintf(os.Stderr, "riceswitcher: %v\n", err)
			return 1
		}
		return 0

	default:
		fmt.Fprintf(os.Stderr, "riceswitcher: unknown command %q\n\n%s", args[0], usageText)
		return 2
	}
}

func cmdList(paths config.Paths) error {
	st, err := config.LoadState(paths.StateFile)
	if err != nil {
		return err
	}
	staticThemes, err := theme.LoadAll(paths.ThemesDir)
	if err != nil {
		return err
	}
	wallpapers, err := config.ListWallpapers(paths.WallpapersDir)
	if err != nil {
		return err
	}

	activeTheme := st.Theme
	if _, canonical, isDyn := theme.ParseDynamicMode(activeTheme); isDyn {
		activeTheme = canonical
	}

	// Optionally extract live dynamic previews if an active wallpaper exists on disk.
	var cachedPalette *theme.ExtractedPalette
	if st.Wallpaper != "" {
		if pal, err := theme.ExtractPalette(st.Wallpaper); err == nil {
			cachedPalette = &pal
		}
	}

	fmt.Println("Themes:")
	for _, vt := range theme.VirtualDynamicThemes() {
		marker := " "
		if vt.ID == activeTheme {
			marker = "*"
		}
		if cachedPalette != nil {
			mode, _, _ := theme.ParseDynamicMode(vt.ID)
			if gen, err := cachedPalette.ToTheme(mode); err == nil {
				fmt.Printf("  %s %-16s  gaps:%d/%d  border:%d  bg:%s  accent:%s  (dynamic)\n",
					marker, gen.ID, gen.GapsInner, gen.GapsOuter, gen.BorderWidth, gen.Colors.Bg, gen.Colors.Accent)
				continue
			}
		}
		fmt.Printf("  %s %-16s  gaps:%d/%d  border:%d  (dynamic — from active wallpaper)\n",
			marker, vt.ID, vt.GapsInner, vt.GapsOuter, vt.BorderWidth)
	}

	for _, t := range staticThemes {
		marker := " "
		if t.ID == activeTheme || t.Name == activeTheme {
			marker = "*"
		}
		fmt.Printf("  %s %-16s  gaps:%d/%d  border:%d  bg:%s  accent:%s\n",
			marker, t.ID, t.GapsInner, t.GapsOuter, t.BorderWidth, t.Colors.Bg, t.Colors.Accent)
	}

	fmt.Println()
	fmt.Println("Wallpapers:")
	if len(wallpapers) == 0 {
		fmt.Printf("  (none found in %s)\n", paths.WallpapersDir)
	} else {
		for _, wp := range wallpapers {
			marker := " "
			if wp.Path == st.Wallpaper || filepath.Base(st.Wallpaper) == wp.Path {
				marker = "*"
			}
			fmt.Printf("  %s %s\n", marker, wp.Name)
		}
	}

	return nil
}
