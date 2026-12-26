package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/Olekrf/riceswitcher/internal/theme"
)

// View renders the complete riceswitcher TUI.
func (m Model) View() string {
	w := m.width
	if w < 52 {
		w = 52
	}
	h := m.height
	if h < 16 {
		h = 16
	}

	innerW := w - 2 // 1-char horizontal margin on each side
	header := m.renderHeader(innerW)

	bodyH := h - 5 // header(2) + status(1) + footer(2)
	if bodyH < 10 {
		bodyH = 10
	}

	leftOuterW := innerW * 34 / 100
	if leftOuterW < 22 {
		leftOuterW = 22
	}
	if leftOuterW > 36 {
		leftOuterW = 36
	}
	rightOuterW := innerW - leftOuterW - 1
	if rightOuterW < 28 {
		rightOuterW = 28
		leftOuterW = maxInt(18, innerW-rightOuterW-1)
	}

	// lipgloss Width/Height apply to content+padding (excluding 2-char border).
	paneInnerH := bodyH - 2
	leftContentW := leftOuterW - 4   // border(2) + padding(2)
	rightContentW := rightOuterW - 4 // border(2) + padding(2)

	leftBody := m.renderListPane(leftContentW, paneInnerH)
	rightBody := m.renderPreviewPane(rightContentW, paneInnerH)

	leftBox := m.styles.paneFocused.
		Width(leftOuterW - 2).
		Height(paneInnerH).
		Render(leftBody)

	rightBox := m.styles.pane.
		Width(rightOuterW - 2).
		Height(paneInnerH).
		Render(rightBody)

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftBox, " ", rightBox)
	status := m.renderStatus(innerW)
	footer := m.renderFooter(innerW)

	content := lipgloss.JoinVertical(lipgloss.Left, header, body, status, footer)
	return lipgloss.NewStyle().Padding(0, 1).Render(content)
}

func (m Model) renderHeader(width int) string {
	themesLabel := fmt.Sprintf("Themes (%d)", len(m.themes))
	wpsLabel := fmt.Sprintf("Wallpapers (%d)", len(m.wallpapers))

	var tTab, wTab string
	if m.activeTab == tabThemes {
		tTab = m.styles.tabActive.Render(themesLabel)
		wTab = m.styles.tabInactive.Render(wpsLabel)
	} else {
		tTab = m.styles.tabInactive.Render(themesLabel)
		wTab = m.styles.tabActive.Render(wpsLabel)
	}

	top := fmt.Sprintf("%s   %s", tTab, wTab)
	rule := m.styles.rule.Render(strings.Repeat("─", width))
	return lipgloss.JoinVertical(lipgloss.Left, top, rule)
}

func (m Model) renderListPane(width, height int) string {
	if m.activeTab == tabThemes {
		return m.renderThemeList(width, height)
	}
	return m.renderWallpaperList(width, height)
}

func (m Model) renderThemeList(width, height int) string {
	title := m.styles.dim.Render("THEMES")
	if len(m.themes) == 0 {
		empty := m.styles.dim.Render("No themes found.\nAdd *.json files in\n~/.config/rice/themes/")
		return title + "\n" + empty
	}

	visible := height - 1
	if visible < 1 {
		visible = 1
	}

	lines := make([]string, 0, visible+1)
	if len(m.themes) > visible {
		lines = append(lines, m.styles.dim.Render(fmt.Sprintf("THEMES (%d/%d)", m.themeCursor+1, len(m.themes))))
	} else {
		lines = append(lines, title)
	}

	start := m.themeOffset
	end := minInt(len(m.themes), start+visible)
	for i := start; i < end; i++ {
		t := m.themes[i]
		isSelected := i == m.themeCursor
		isActive := t.ID == m.activeTheme || t.Name == m.activeTheme

		prefix := "  "
		if isSelected {
			prefix = m.styles.cursor.Render("▸ ")
		}

		suffix := ""
		avail := width - 2
		if isActive {
			suffix = " " + m.styles.activeDot.Render("●")
			avail -= 2
		}

		label := truncate(t.Name, avail)
		if isSelected {
			label = m.styles.itemSelected.Render(label)
		} else {
			label = m.styles.item.Render(label)
		}

		lines = append(lines, prefix+label+suffix)
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderWallpaperList(width, height int) string {
	title := m.styles.dim.Render("WALLPAPERS")
	if len(m.wallpapers) == 0 {
		empty := m.styles.dim.Render("No wallpapers found.\nPlace images in\n~/Pictures/wallpapers/")
		return title + "\n" + empty
	}

	visible := height - 1
	if visible < 1 {
		visible = 1
	}

	lines := make([]string, 0, visible+1)
	if len(m.wallpapers) > visible {
		lines = append(lines, m.styles.dim.Render(fmt.Sprintf("WALLPAPERS (%d/%d)", m.wpCursor+1, len(m.wallpapers))))
	} else {
		lines = append(lines, title)
	}

	start := m.wpOffset
	end := minInt(len(m.wallpapers), start+visible)
	for i := start; i < end; i++ {
		wp := m.wallpapers[i]
		isSelected := i == m.wpCursor
		isActive := wp.Path == m.activeWallpaper

		prefix := "  "
		if isSelected {
			prefix = m.styles.cursor.Render("▸ ")
		}

		suffix := ""
		avail := width - 2
		if isActive {
			suffix = " " + m.styles.activeDot.Render("●")
			avail -= 2
		}

		label := truncate(wp.Name, avail)
		if isSelected {
			label = m.styles.itemSelected.Render(label)
		} else {
			label = m.styles.item.Render(label)
		}

		lines = append(lines, prefix+label+suffix)
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderPreviewPane(width, height int) string {
	if m.activeTab == tabThemes {
		return m.renderThemePreview(width, height)
	}
	return m.renderWallpaperPreview(width, height)
}

func (m Model) renderThemePreview(width, height int) string {
	if len(m.themes) == 0 {
		return m.styles.dim.Render("PREVIEW\n\nNo theme selected.")
	}

	selected := m.themes[m.themeCursor]
	isActive := selected.ID == m.activeTheme || selected.Name == m.activeTheme

	var lines []string

	// Title + active badge
	titleLine := m.styles.heading.Render(truncate(selected.Name, width-10))
	if isActive {
		titleLine += "  " + m.styles.badge.Render("● active")
	}
	lines = append(lines, titleLine)

	t := selected
	if mode, _, isDyn := theme.ParseDynamicMode(selected.ID); isDyn {
		if strings.TrimSpace(m.activeWallpaper) == "" {
			lines = append(lines,
				m.styles.dim.Render(truncate("dynamic · derived from active wallpaper", width)),
				"",
				m.styles.dim.Render("No active wallpaper set."),
				m.styles.dim.Render(truncate("Switch to Wallpapers tab and press enter, d, or D.", width)),
			)
			return strings.Join(lines, "\n")
		}

		entry, ok := m.paletteCache[m.activeWallpaper]
		if !ok {
			pal, err := theme.ExtractPalette(m.activeWallpaper)
			entry = paletteCacheEntry{palette: pal, err: err}
		}
		if entry.err != nil {
			lines = append(lines,
				m.styles.dim.Render(truncate("from "+filepath.Base(m.activeWallpaper), width)),
				"",
				m.styles.statusErr.Render(truncate("Cannot extract palette: "+entry.err.Error(), width)),
			)
			return strings.Join(lines, "\n")
		}

		gen, err := entry.palette.ToTheme(mode)
		if err != nil {
			lines = append(lines, "", m.styles.statusErr.Render(truncate(err.Error(), width)))
			return strings.Join(lines, "\n")
		}
		t = gen

		meta := fmt.Sprintf("from %s · gaps %d/%d · border %dpx",
			filepath.Base(m.activeWallpaper), t.GapsInner, t.GapsOuter, t.BorderWidth)
		lines = append(lines, m.styles.dim.Render(truncate(meta, width)))
	} else {
		// Layout geometry line
		meta := fmt.Sprintf("gaps inner %d · outer %d · border %dpx", t.GapsInner, t.GapsOuter, t.BorderWidth)
		lines = append(lines, m.styles.dim.Render(truncate(meta, width)))
	}
	lines = append(lines, "")

	// Semantic color swatches
	c := t.Colors
	if width >= 44 {
		lines = append(lines,
			formatSwatchPair("bg", c.Bg, "bg_alt", c.BgAlt, 21),
			formatSwatchPair("fg", c.Fg, "fg_dim", c.FgDim, 21),
			formatSwatchPair("accent", c.Accent, "urgent", c.Urgent, 21),
			formatSwatchPair("bdr_on", c.BorderActive, "bdr_off", c.BorderInactive, 21),
		)
	} else {
		lines = append(lines,
			formatSwatchSingle("bg", c.Bg),
			formatSwatchSingle("fg", c.Fg),
			formatSwatchSingle("accent", c.Accent),
			formatSwatchSingle("urgent", c.Urgent),
		)
	}

	lines = append(lines, "")
	lines = append(lines, m.styles.dim.Render("ANSI 0–7 (regular) / 8–15 (bright)"))

	// 16 ANSI color blocks (2 rows of 8)
	blockW := 4
	gap := " "
	if width < 40 {
		blockW = 3
		gap = " "
	}
	if width < 32 {
		blockW = 3
		gap = ""
	}

	regRow := renderANSIRow(c.ANSI[0:8], blockW, gap)
	brightRow := renderANSIRow(c.ANSI[8:16], blockW, gap)
	lines = append(lines, regRow, brightRow)

	// Compact slot index labels aligned under the ANSI blocks
	if height >= 12 {
		var idxParts []string
		for i := 0; i < 8; i++ {
			cell := fmt.Sprintf("%-*d", blockW, i)
			idxParts = append(idxParts, cell)
		}
		lines = append(lines, m.styles.dim.Render(strings.Join(idxParts, gap)))
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderWallpaperPreview(width, height int) string {
	if len(m.wallpapers) == 0 {
		lines := []string{
			m.styles.heading.Render("Wallpapers"),
			"",
			m.styles.dim.Render("Directory:"),
			truncate(m.paths.WallpapersDir, width),
			"",
			m.styles.dim.Render("Supported formats: .jpg, .jpeg, .png, .webp"),
		}
		return strings.Join(lines, "\n")
	}

	wp := m.wallpapers[m.wpCursor]
	isActive := wp.Path == m.activeWallpaper

	var lines []string
	titleLine := m.styles.heading.Render(truncate(wp.Base, width-10))
	if isActive {
		titleLine += "  " + m.styles.badge.Render("● active")
	}
	lines = append(lines, titleLine)

	meta := m.metaCache[wp.Path]
	var details []string
	if meta.width > 0 && meta.height > 0 {
		details = append(details, fmt.Sprintf("%dx%d", meta.width, meta.height))
	}
	if meta.format != "" {
		details = append(details, meta.format)
	}
	if meta.size > 0 {
		details = append(details, humanBytes(meta.size))
	}
	if len(details) > 0 {
		lines = append(lines, m.styles.dim.Render(strings.Join(details, " · ")))
	}
	lines = append(lines, m.styles.dim.Render(truncate(wp.Name, width)))
	lines = append(lines, "")

	lines = append(lines,
		fmt.Sprintf("%s  apply wallpaper", m.styles.key.Render("enter")),
		fmt.Sprintf("%s      apply + dynamic-dark", m.styles.key.Render("d")),
		fmt.Sprintf("%s      apply + dynamic-light", m.styles.key.Render("D")),
		fmt.Sprintf("%s      auto-match closest static theme", m.styles.key.Render("a")),
	)

	// If auto-match ran on this wallpaper, display extracted palette and match score.
	if m.lastMatch != nil && m.lastMatchW == wp.Path {
		lines = append(lines, "")
		lines = append(lines, m.styles.dim.Render("AUTO-MATCH RESULT"))
		lines = append(lines, fmt.Sprintf("theme: %s  %s",
			m.styles.heading.Render(m.lastMatch.Theme.Name),
			m.styles.dim.Render(fmt.Sprintf("(ΔE %.1f)", m.lastMatch.Distance)),
		))

		var swatches []string
		for _, hex := range m.lastMatch.Profile.Palette {
			swatches = append(swatches, colorSwatch(hex, 4)+" "+m.styles.dim.Render(hex))
		}
		if len(swatches) > 0 {
			lines = append(lines, truncateANSI(strings.Join(swatches, "  "), width))
		}
	} else if t, ok := m.findActiveTheme(); ok && height >= 14 {
		// Show compact current theme strip so right pane stays informative.
		lines = append(lines, "")
		lines = append(lines, m.styles.dim.Render("ACTIVE THEME: "+t.Name))
		strip := strings.Join([]string{
			colorSwatch(t.Colors.Bg, 3),
			colorSwatch(t.Colors.BgAlt, 3),
			colorSwatch(t.Colors.Fg, 3),
			colorSwatch(t.Colors.Accent, 3),
			colorSwatch(t.Colors.Urgent, 3),
			colorSwatch(t.Colors.BorderActive, 3),
		}, " ")
		lines = append(lines, strip)
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderStatus(width int) string {
	if m.statusMsg == "" {
		return ""
	}
	msg := truncate(m.statusMsg, width-2)
	switch m.statusKind {
	case statusOK:
		return m.styles.statusOK.Render("✓ " + msg)
	case statusWarn:
		return m.styles.statusWarn.Render("! " + msg)
	case statusErr:
		return m.styles.statusErr.Render("✗ " + msg)
	case statusBusy:
		return m.styles.statusBusy.Render("… " + msg)
	default:
		return m.styles.dim.Render(msg)
	}
}

func (m Model) renderFooter(width int) string {
	activeTheme := m.activeTheme
	if activeTheme == "" {
		activeTheme = "none"
	}
	activeWP := "none"
	if m.activeWallpaper != "" {
		activeWP = filepath.Base(m.activeWallpaper)
	}

	stateLine := fmt.Sprintf("%s %s   %s %s",
		m.styles.dim.Render("theme:"),
		m.styles.key.Render(truncate(activeTheme, 24)),
		m.styles.dim.Render("wp:"),
		m.styles.key.Render(truncate(activeWP, maxInt(12, width-42))),
	)

	hints := fmt.Sprintf("%s switch  %s move  %s apply  %s dynamic  %s match  %s quit",
		m.styles.key.Render("tab/h/l"),
		m.styles.key.Render("j/k"),
		m.styles.key.Render("enter"),
		m.styles.key.Render("d/D"),
		m.styles.key.Render("a"),
		m.styles.key.Render("q"),
	)
	if lipgloss.Width(hints) > width {
		hints = m.styles.dim.Render(truncate("tab:tab j/k:nav enter:apply d/D:dyn a:match q:quit", width))
	} else {
		hints = m.styles.dim.Render(hints)
	}

	return lipgloss.JoinVertical(lipgloss.Left, stateLine, hints)
}

func (m Model) findActiveTheme() (theme.Theme, bool) {
	if mode, _, isDyn := theme.ParseDynamicMode(m.activeTheme); isDyn {
		if m.activeWallpaper == "" {
			return theme.Theme{}, false
		}
		if entry, ok := m.paletteCache[m.activeWallpaper]; ok && entry.err == nil {
			if gen, err := entry.palette.ToTheme(mode); err == nil {
				return gen, true
			}
		}
		return theme.Theme{}, false
	}

	for _, t := range m.themes {
		if !theme.IsDynamic(t.ID) && (t.ID == m.activeTheme || t.Name == m.activeTheme) {
			return t, true
		}
	}
	return theme.Theme{}, false
}

func formatSwatchSingle(label, hex string) string {
	return fmt.Sprintf("%s %-7s %s", colorSwatch(hex, 3), label, hex)
}

func formatSwatchPair(l1, h1, l2, h2 string, colWidth int) string {
	left := fmt.Sprintf("%s %-7s %s", colorSwatch(h1, 2), l1, h1)
	right := fmt.Sprintf("%s %-7s %s", colorSwatch(h2, 2), l2, h2)
	pad := colWidth - lipgloss.Width(left)
	if pad < 2 {
		pad = 2
	}
	return left + strings.Repeat(" ", pad) + right
}

func renderANSIRow(colors []string, blockW int, gap string) string {
	parts := make([]string, len(colors))
	for i, c := range colors {
		parts[i] = colorSwatch(c, blockW)
	}
	return strings.Join(parts, gap)
}

func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func truncateANSI(s string, max int) string {
	if lipgloss.Width(s) <= max {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(max).Render(s)
}

func humanBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
	)
	switch {
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
