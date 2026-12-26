package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Paths holds all filesystem locations managed or read by rice.
type Paths struct {
	HomeDir       string
	ConfigDir     string
	RiceDir       string
	ThemesDir     string
	StateFile     string
	WallpapersDir string
	SwayThemeConf   string
	FootThemeIni    string
	WaybarColors    string
	FuzzelIni       string
	MakoConfig      string
	GTK3ColorsCSS   string
	GTK3CSS         string
	GTK3SettingsIni string
}

// State persists the last active theme and wallpaper path.
type State struct {
	Theme     string `json:"theme"`
	Wallpaper string `json:"wallpaper"`
}

// Wallpaper describes a discovered wallpaper image on disk.
type Wallpaper struct {
	Path string // Absolute path on disk
	Name string // Display name relative to WallpapersDir
	Base string // File basename
}

var supportedWallpaperExts = map[string]struct{}{
	".jpg":  {},
	".jpeg": {},
	".png":  {},
	".webp": {},
}

// DefaultPaths resolves standard XDG / home directory paths for rice.
func DefaultPaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, fmt.Errorf("resolve home directory: %w", err)
	}

	cfgDir := os.Getenv("XDG_CONFIG_HOME")
	if cfgDir == "" {
		cfgDir = filepath.Join(home, ".config")
	}

	return PathsFrom(home, cfgDir), nil
}

// PathsFrom builds a Paths struct from explicit home and config directories.
func PathsFrom(homeDir, configDir string) Paths {
	riceDir := filepath.Join(configDir, "rice")
	return Paths{
		HomeDir:       homeDir,
		ConfigDir:     configDir,
		RiceDir:       riceDir,
		ThemesDir:     filepath.Join(riceDir, "themes"),
		StateFile:     filepath.Join(riceDir, "state.json"),
		WallpapersDir: filepath.Join(homeDir, "Pictures", "wallpapers"),
		SwayThemeConf:   filepath.Join(configDir, "sway", "theme.conf"),
		FootThemeIni:    filepath.Join(configDir, "foot", "theme.ini"),
		WaybarColors:    filepath.Join(configDir, "waybar", "colors.css"),
		FuzzelIni:       filepath.Join(configDir, "fuzzel", "fuzzel.ini"),
		MakoConfig:      filepath.Join(configDir, "mako", "config"),
		GTK3ColorsCSS:   filepath.Join(configDir, "gtk-3.0", "colors.css"),
		GTK3CSS:         filepath.Join(configDir, "gtk-3.0", "gtk.css"),
		GTK3SettingsIni: filepath.Join(configDir, "gtk-3.0", "settings.ini"),
	}
}

// LoadState reads state.json. If the file does not exist, an empty State is returned without error.
func LoadState(path string) (State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, nil
		}
		return State{}, fmt.Errorf("read state file %s: %w", path, err)
	}

	if len(strings.TrimSpace(string(data))) == 0 {
		return State{}, nil
	}

	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, fmt.Errorf("parse state file %s: %w", path, err)
	}
	return st, nil
}

// SaveState writes state.json atomically.
func SaveState(path string, st State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	data = append(data, '\n')
	if err := WriteFileAtomic(path, data, 0o644); err != nil {
		return fmt.Errorf("write state file %s: %w", path, err)
	}
	return nil
}

// WriteFileAtomic writes data to a temporary file in the same directory and renames it into place.
func WriteFileAtomic(path string, data []byte, defaultPerm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	perm := defaultPerm
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(dir, ".rice-tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", tmpPath, path, err)
	}
	cleanup = false
	return nil
}

// ListWallpapers scans dir for supported wallpaper image files (.jpg, .jpeg, .png, .webp).
func ListWallpapers(dir string) ([]Wallpaper, error) {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("stat wallpapers directory %s: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("wallpapers path %s is not a directory", dir)
	}

	var wallpapers []Wallpaper
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		name := d.Name()
		if p != dir && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if _, ok := supportedWallpaperExts[ext]; !ok {
			return nil
		}

		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			rel = name
		}
		wallpapers = append(wallpapers, Wallpaper{
			Path: abs,
			Name: filepath.ToSlash(rel),
			Base: filepath.Base(abs),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan wallpapers directory %s: %w", dir, err)
	}

	sort.Slice(wallpapers, func(i, j int) bool {
		li := strings.ToLower(wallpapers[i].Name)
		lj := strings.ToLower(wallpapers[j].Name)
		if li != lj {
			return li < lj
		}
		return wallpapers[i].Name < wallpapers[j].Name
	})
	return wallpapers, nil
}

// ResolveWallpaperPath resolves a user-supplied wallpaper path or filename inside wallpapersDir.
func ResolveWallpaperPath(input, homeDir, wallpapersDir string) (string, error) {
	p := strings.TrimSpace(input)
	if p == "" {
		return "", errors.New("wallpaper path cannot be empty")
	}

	if p == "~" {
		p = homeDir
	} else if strings.HasPrefix(p, "~/") {
		p = filepath.Join(homeDir, p[2:])
	}

	candidates := []string{p}
	if !filepath.IsAbs(p) && wallpapersDir != "" {
		candidates = append(candidates, filepath.Join(wallpapersDir, p))
	}

	for _, c := range candidates {
		info, err := os.Stat(c)
		if err == nil && !info.IsDir() {
			abs, err := filepath.Abs(c)
			if err != nil {
				return c, nil
			}
			return abs, nil
		}
	}

	return "", fmt.Errorf("wallpaper file not found: %s", input)
}
