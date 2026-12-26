package tui

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	_ "golang.org/x/image/webp"

	"github.com/Olekrf/riceswitcher/internal/apply"
	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

type tabKind int

const (
	tabThemes tabKind = iota
	tabWallpapers
)

type statusKind int

const (
	statusNone statusKind = iota
	statusBusy
	statusOK
	statusWarn
	statusErr
)

type wpMeta struct {
	width  int
	height int
	format string
	size   int64
	loaded bool
}

type paletteCacheEntry struct {
	palette theme.ExtractedPalette
	err     error
}

type applyThemeDoneMsg struct {
	theme    theme.Theme
	warnings []string
	err      error
}

type applyWallpaperDoneMsg struct {
	result  apply.WallpaperResult
	palette *theme.ExtractedPalette
	err     error
}

type applyDynamicWallpaperDoneMsg struct {
	mode    string
	result  apply.WallpaperResult
	palette *theme.ExtractedPalette
	err     error
}

type autoMatchDoneMsg struct {
	wallpaper string
	match     theme.MatchResult
	warnings  []string
	err       error
}

// Model holds all state for the interactive riceswitcher Bubbletea TUI.
type Model struct {
	paths   config.Paths
	applier *apply.Applier
	styles  styles

	width  int
	height int

	activeTab tabKind

	themes     []theme.Theme
	wallpapers []config.Wallpaper

	themeCursor int
	themeOffset int
	wpCursor    int
	wpOffset    int

	activeTheme     string
	activeWallpaper string

	metaCache    map[string]wpMeta
	paletteCache map[string]paletteCacheEntry
	lastMatch    *theme.MatchResult
	lastMatchW   string

	busy       bool
	statusKind statusKind
	statusMsg  string
}

// NewModel initializes the TUI model from disk state, virtual dynamic themes,
// static themes, and wallpapers.
func NewModel(paths config.Paths, applier *apply.Applier) (Model, error) {
	staticThemes, err := theme.LoadAll(paths.ThemesDir)
	if err != nil {
		return Model{}, err
	}
	wallpapers, err := config.ListWallpapers(paths.WallpapersDir)
	if err != nil {
		return Model{}, err
	}
	st, err := config.LoadState(paths.StateFile)
	if err != nil {
		return Model{}, err
	}

	themes := make([]theme.Theme, 0, 2+len(staticThemes))
	themes = append(themes, theme.VirtualDynamicThemes()...)
	themes = append(themes, staticThemes...)

	activeTheme := st.Theme
	if _, canonical, isDyn := theme.ParseDynamicMode(activeTheme); isDyn {
		activeTheme = canonical
	}

	m := Model{
		paths:           paths,
		applier:         applier,
		styles:          defaultStyles(),
		width:           84,
		height:          24,
		activeTab:       tabThemes,
		themes:          themes,
		wallpapers:      wallpapers,
		activeTheme:     activeTheme,
		activeWallpaper: st.Wallpaper,
		metaCache:       make(map[string]wpMeta),
		paletteCache:    make(map[string]paletteCacheEntry),
	}

	// Pre-select the active theme and active wallpaper if present.
	for i, t := range themes {
		if t.ID == activeTheme || t.Name == activeTheme {
			m.themeCursor = i
			break
		}
	}
	for i, wp := range wallpapers {
		if wp.Path == st.Wallpaper {
			m.wpCursor = i
			break
		}
	}

	if len(wallpapers) > 0 {
		m.ensureWPMeta(wallpapers[m.wpCursor].Path)
	}
	if m.activeWallpaper != "" && (theme.IsDynamic(m.activeTheme) || (len(themes) > 0 && theme.IsDynamic(themes[m.themeCursor].ID))) {
		m.ensurePalette(m.activeWallpaper)
	}

	return m, nil
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update handles keyboard input, window resize events, and async apply completions.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.clampScroll()
		return m, nil

	case applyThemeDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.setStatus(statusErr, fmt.Sprintf("Failed to apply %s: %v", msg.theme.ID, msg.err))
			return m, nil
		}
		m.activeTheme = msg.theme.ID
		if len(msg.warnings) > 0 {
			m.setStatus(statusWarn, fmt.Sprintf("Applied %s (%s)", msg.theme.ID, msg.warnings[0]))
		} else {
			m.setStatus(statusOK, fmt.Sprintf("Applied theme: %s", msg.theme.Name))
		}
		return m, nil

	case applyWallpaperDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.setStatus(statusErr, fmt.Sprintf("Wallpaper error: %v", msg.err))
			return m, nil
		}
		m.activeWallpaper = msg.result.Path
		if msg.palette != nil {
			m.paletteCache[msg.result.Path] = paletteCacheEntry{palette: *msg.palette}
		} else if theme.IsDynamic(m.activeTheme) {
			m.ensurePalette(m.activeWallpaper)
		}

		base := filepath.Base(msg.result.Path)
		if msg.result.DynamicTheme != nil {
			m.activeTheme = msg.result.DynamicTheme.ID
			if len(msg.result.Warnings) > 0 {
				m.setStatus(statusWarn, fmt.Sprintf("Set %s + %s (%s)", base, msg.result.DynamicTheme.ID, msg.result.Warnings[0]))
			} else {
				m.setStatus(statusOK, fmt.Sprintf("Set wallpaper: %s (updated %s)", base, msg.result.DynamicTheme.ID))
			}
		} else {
			m.setStatus(statusOK, fmt.Sprintf("Set wallpaper: %s", base))
		}
		return m, nil

	case applyDynamicWallpaperDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.setStatus(statusErr, fmt.Sprintf("Dynamic %s failed: %v", msg.mode, msg.err))
			return m, nil
		}
		m.activeWallpaper = msg.result.Path
		if msg.palette != nil {
			m.paletteCache[msg.result.Path] = paletteCacheEntry{palette: *msg.palette}
		} else {
			m.ensurePalette(m.activeWallpaper)
		}

		targetID := theme.DynamicDarkID
		if msg.mode == "light" {
			targetID = theme.DynamicLightID
		}
		if msg.result.DynamicTheme != nil {
			targetID = msg.result.DynamicTheme.ID
		}
		m.activeTheme = targetID

		// Sync Themes cursor to the selected dynamic theme.
		for i, t := range m.themes {
			if t.ID == targetID {
				m.themeCursor = i
				break
			}
		}
		m.clampScroll()

		base := filepath.Base(msg.result.Path)
		if len(msg.result.Warnings) > 0 {
			m.setStatus(statusWarn, fmt.Sprintf("Applied %s + %s (%s)", targetID, base, msg.result.Warnings[0]))
		} else {
			m.setStatus(statusOK, fmt.Sprintf("Applied %s + %s", targetID, base))
		}
		return m, nil

	case autoMatchDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.setStatus(statusErr, fmt.Sprintf("Auto-match failed: %v", msg.err))
			return m, nil
		}
		m.activeTheme = msg.match.Theme.ID
		m.activeWallpaper = msg.wallpaper
		matchCopy := msg.match
		m.lastMatch = &matchCopy
		m.lastMatchW = msg.wallpaper

		// Sync Themes cursor to the newly matched theme.
		for i, t := range m.themes {
			if t.ID == msg.match.Theme.ID {
				m.themeCursor = i
				break
			}
		}
		m.clampScroll()

		base := filepath.Base(msg.wallpaper)
		if len(msg.warnings) > 0 {
			m.setStatus(statusWarn, fmt.Sprintf("Matched %s + %s (%s)", msg.match.Theme.ID, base, msg.warnings[0]))
		} else {
			m.setStatus(statusOK, fmt.Sprintf("Auto-matched %s (ΔE %.1f) + %s", msg.match.Theme.Name, msg.match.Distance, base))
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "tab", "shift+tab":
			if m.activeTab == tabThemes {
				m.activeTab = tabWallpapers
				if len(m.wallpapers) > 0 {
					m.ensureWPMeta(m.wallpapers[m.wpCursor].Path)
				}
			} else {
				m.activeTab = tabThemes
				m.ensureCurrentThemePreview()
			}
			m.clampScroll()
			return m, nil

		case "h", "left":
			m.activeTab = tabThemes
			m.ensureCurrentThemePreview()
			m.clampScroll()
			return m, nil

		case "l", "right":
			m.activeTab = tabWallpapers
			if len(m.wallpapers) > 0 {
				m.ensureWPMeta(m.wallpapers[m.wpCursor].Path)
			}
			m.clampScroll()
			return m, nil

		case "j", "down":
			m.moveCursor(1)
			return m, nil

		case "k", "up":
			m.moveCursor(-1)
			return m, nil

		case "g", "home":
			m.setCursor(0)
			return m, nil

		case "G", "end":
			if m.activeTab == tabThemes {
				m.setCursor(len(m.themes) - 1)
			} else {
				m.setCursor(len(m.wallpapers) - 1)
			}
			return m, nil

		case "enter":
			if m.busy {
				return m, nil
			}
			return m.handleApply()

		case "d":
			if m.busy {
				return m, nil
			}
			return m.handleApplyDynamic("dark")

		case "D":
			if m.busy {
				return m, nil
			}
			return m.handleApplyDynamic("light")

		case "a":
			if m.busy {
				return m, nil
			}
			return m.handleAutoMatch()
		}
	}

	return m, nil
}

func (m *Model) moveCursor(delta int) {
	if m.activeTab == tabThemes {
		m.setCursor(m.themeCursor + delta)
	} else {
		m.setCursor(m.wpCursor + delta)
	}
}

func (m *Model) setCursor(pos int) {
	if m.activeTab == tabThemes {
		if len(m.themes) == 0 {
			m.themeCursor = 0
			return
		}
		if pos < 0 {
			pos = 0
		}
		if pos >= len(m.themes) {
			pos = len(m.themes) - 1
		}
		m.themeCursor = pos
		m.ensureCurrentThemePreview()
	} else {
		if len(m.wallpapers) == 0 {
			m.wpCursor = 0
			return
		}
		if pos < 0 {
			pos = 0
		}
		if pos >= len(m.wallpapers) {
			pos = len(m.wallpapers) - 1
		}
		m.wpCursor = pos
		m.ensureWPMeta(m.wallpapers[m.wpCursor].Path)
	}
	m.clampScroll()
}

func (m *Model) ensureCurrentThemePreview() {
	if len(m.themes) == 0 || m.themeCursor < 0 || m.themeCursor >= len(m.themes) {
		return
	}
	if theme.IsDynamic(m.themes[m.themeCursor].ID) && m.activeWallpaper != "" {
		m.ensurePalette(m.activeWallpaper)
	}
}

func (m *Model) ensurePalette(wallpaperPath string) {
	if wallpaperPath == "" {
		return
	}
	if _, ok := m.paletteCache[wallpaperPath]; ok {
		return
	}
	pal, err := theme.ExtractPalette(wallpaperPath)
	m.paletteCache[wallpaperPath] = paletteCacheEntry{palette: pal, err: err}
}

func (m *Model) listVisibleRows() int {
	// Total layout overhead: header(2) + pane borders(2) + status(1) + footer(2) + title row(1) = 8
	rows := m.height - 8
	if rows < 4 {
		rows = 4
	}
	return rows
}

func (m *Model) clampScroll() {
	visible := m.listVisibleRows()

	if m.themeCursor < m.themeOffset {
		m.themeOffset = m.themeCursor
	} else if m.themeCursor >= m.themeOffset+visible {
		m.themeOffset = m.themeCursor - visible + 1
	}
	if m.themeOffset < 0 {
		m.themeOffset = 0
	}

	if m.wpCursor < m.wpOffset {
		m.wpOffset = m.wpCursor
	} else if m.wpCursor >= m.wpOffset+visible {
		m.wpOffset = m.wpCursor - visible + 1
	}
	if m.wpOffset < 0 {
		m.wpOffset = 0
	}
}

func (m *Model) setStatus(kind statusKind, msg string) {
	m.statusKind = kind
	m.statusMsg = strings.TrimSpace(msg)
}

func (m Model) handleApply() (tea.Model, tea.Cmd) {
	if m.activeTab == tabThemes {
		if len(m.themes) == 0 {
			m.setStatus(statusWarn, "No themes available in ~/.config/rice/themes/")
			return m, nil
		}
		selected := m.themes[m.themeCursor]
		if mode, canonicalID, isDyn := theme.ParseDynamicMode(selected.ID); isDyn {
			if strings.TrimSpace(m.activeWallpaper) == "" {
				m.setStatus(statusWarn, fmt.Sprintf("No active wallpaper set — select one in Wallpapers tab before applying %s", canonicalID))
				return m, nil
			}
			m.ensurePalette(m.activeWallpaper)
			entry := m.paletteCache[m.activeWallpaper]
			if entry.err != nil {
				m.setStatus(statusErr, fmt.Sprintf("Failed to extract palette: %v", entry.err))
				return m, nil
			}
			genTheme, err := entry.palette.ToTheme(mode)
			if err != nil {
				m.setStatus(statusErr, fmt.Sprintf("Failed to generate %s: %v", canonicalID, err))
				return m, nil
			}

			m.busy = true
			m.setStatus(statusBusy, fmt.Sprintf("Applying theme %s...", genTheme.Name))
			applier := m.applier
			return m, func() tea.Msg {
				warnings, err := applier.ApplyTheme(genTheme)
				return applyThemeDoneMsg{theme: genTheme, warnings: warnings, err: err}
			}
		}

		m.busy = true
		m.setStatus(statusBusy, fmt.Sprintf("Applying theme %s...", selected.Name))
		applier := m.applier
		return m, func() tea.Msg {
			warnings, err := applier.ApplyTheme(selected)
			return applyThemeDoneMsg{theme: selected, warnings: warnings, err: err}
		}
	}

	if len(m.wallpapers) == 0 {
		m.setStatus(statusWarn, "No wallpapers available in ~/Pictures/wallpapers/")
		return m, nil
	}
	selected := m.wallpapers[m.wpCursor]
	m.busy = true
	if theme.IsDynamic(m.activeTheme) {
		m.setStatus(statusBusy, fmt.Sprintf("Setting %s & updating %s...", selected.Base, m.activeTheme))
	} else {
		m.setStatus(statusBusy, fmt.Sprintf("Setting wallpaper %s...", selected.Base))
	}
	applier := m.applier
	return m, func() tea.Msg {
		res, err := applier.ApplyWallpaper(selected.Path)
		return applyWallpaperDoneMsg{result: res, palette: res.Palette, err: err}
	}
}

func (m Model) handleApplyDynamic(mode string) (tea.Model, tea.Cmd) {
	targetID := theme.DynamicDarkID
	if mode == "light" {
		targetID = theme.DynamicLightID
	}

	if m.activeTab != tabWallpapers {
		m.setStatus(statusWarn, fmt.Sprintf("Switch to Wallpapers tab and select an image for %s", targetID))
		return m, nil
	}
	if len(m.wallpapers) == 0 {
		m.setStatus(statusWarn, "No wallpapers available in ~/Pictures/wallpapers/")
		return m, nil
	}

	selected := m.wallpapers[m.wpCursor]
	applier := m.applier
	m.busy = true
	m.setStatus(statusBusy, fmt.Sprintf("Applying %s + %s...", targetID, selected.Base))

	return m, func() tea.Msg {
		res, err := applier.ApplyWallpaperWithDynamic(selected.Path, mode)
		return applyDynamicWallpaperDoneMsg{mode: mode, result: res, palette: res.Palette, err: err}
	}
}

func (m Model) handleAutoMatch() (tea.Model, tea.Cmd) {
	if m.activeTab != tabWallpapers {
		m.setStatus(statusWarn, "Switch to Wallpapers tab and select an image to auto-match")
		return m, nil
	}
	if len(m.wallpapers) == 0 {
		m.setStatus(statusWarn, "No wallpapers found to auto-match")
		return m, nil
	}

	staticThemes := make([]theme.Theme, 0, len(m.themes))
	for _, t := range m.themes {
		if !theme.IsDynamic(t.ID) {
			staticThemes = append(staticThemes, t)
		}
	}
	if len(staticThemes) == 0 {
		m.setStatus(statusWarn, "No static themes found in ~/.config/rice/themes/")
		return m, nil
	}

	selected := m.wallpapers[m.wpCursor]
	applier := m.applier

	m.busy = true
	m.setStatus(statusBusy, fmt.Sprintf("Analyzing %s...", selected.Base))

	return m, func() tea.Msg {
		res, err := theme.MatchTheme(selected.Path, staticThemes)
		if err != nil {
			return autoMatchDoneMsg{wallpaper: selected.Path, err: err}
		}

		warnings, err := applier.ApplyTheme(res.Theme)
		if err != nil {
			return autoMatchDoneMsg{wallpaper: selected.Path, match: res, warnings: warnings, err: err}
		}

		wpRes, err := applier.ApplyWallpaper(selected.Path)
		warnings = append(warnings, wpRes.Warnings...)
		if err != nil {
			return autoMatchDoneMsg{wallpaper: selected.Path, match: res, warnings: warnings, err: err}
		}

		return autoMatchDoneMsg{
			wallpaper: wpRes.Path,
			match:     res,
			warnings:  warnings,
		}
	}
}

func (m *Model) ensureWPMeta(path string) {
	if _, ok := m.metaCache[path]; ok {
		return
	}
	meta := wpMeta{loaded: true}
	if info, err := os.Stat(path); err == nil {
		meta.size = info.Size()
	}
	if f, err := os.Open(path); err == nil {
		if cfg, format, err := image.DecodeConfig(f); err == nil {
			meta.width = cfg.Width
			meta.height = cfg.Height
			meta.format = strings.ToUpper(format)
		}
		_ = f.Close()
	}
	m.metaCache[path] = meta
}

// Run launches the Bubbletea TUI in alternate screen mode.
func Run(paths config.Paths, applier *apply.Applier) error {
	m, err := NewModel(paths, applier)
	if err != nil {
		return err
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}
