package apply

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

const gtk3ImportLine = `@import "colors.css";`

// RenderGTK3ColorsCSS formats ~/.config/gtk-3.0/colors.css with standard GTK3
// @define-color variables and minimal widget overrides so PCManFM and GTK3 apps
// match the active theme palette in both dark and light modes.
func RenderGTK3ColorsCSS(t theme.Theme) string {
	c := t.Colors
	selectedFg := theme.BestContrastHex(c.Accent, c.Bg, c.Fg)

	var b strings.Builder
	fmt.Fprintf(&b, "/* Managed by riceswitcher — theme: %s */\n\n", t.Name)

	// Theme palette tokens
	fmt.Fprintf(&b, "@define-color rice_bg %s;\n", c.Bg)
	fmt.Fprintf(&b, "@define-color rice_bg_alt %s;\n", c.BgAlt)
	fmt.Fprintf(&b, "@define-color rice_fg %s;\n", c.Fg)
	fmt.Fprintf(&b, "@define-color rice_fg_dim %s;\n", c.FgDim)
	fmt.Fprintf(&b, "@define-color rice_accent %s;\n", c.Accent)
	fmt.Fprintf(&b, "@define-color rice_urgent %s;\n", c.Urgent)
	fmt.Fprintf(&b, "@define-color rice_border_active %s;\n", c.BorderActive)
	fmt.Fprintf(&b, "@define-color rice_border_inactive %s;\n\n", c.BorderInactive)

	// Standard GTK3 color variables
	fmt.Fprintf(&b, "@define-color theme_bg_color %s;\n", c.Bg)
	fmt.Fprintf(&b, "@define-color theme_fg_color %s;\n", c.Fg)
	fmt.Fprintf(&b, "@define-color theme_base_color %s;\n", c.BgAlt)
	fmt.Fprintf(&b, "@define-color theme_text_color %s;\n", c.Fg)
	fmt.Fprintf(&b, "@define-color theme_selected_bg_color %s;\n", c.Accent)
	fmt.Fprintf(&b, "@define-color theme_selected_fg_color %s;\n", selectedFg)
	fmt.Fprintf(&b, "@define-color insensitive_fg_color %s;\n", c.FgDim)
	fmt.Fprintf(&b, "@define-color borders %s;\n", c.BorderInactive)
	fmt.Fprintf(&b, "@define-color unfocused_borders %s;\n", c.BorderInactive)
	fmt.Fprintf(&b, "@define-color theme_unfocused_bg_color %s;\n", c.Bg)
	fmt.Fprintf(&b, "@define-color theme_unfocused_fg_color %s;\n", c.FgDim)
	fmt.Fprintf(&b, "@define-color theme_unfocused_base_color %s;\n", c.BgAlt)
	fmt.Fprintf(&b, "@define-color theme_unfocused_text_color %s;\n", c.FgDim)
	fmt.Fprintf(&b, "@define-color theme_unfocused_selected_bg_color %s;\n", c.BorderInactive)
	fmt.Fprintf(&b, "@define-color theme_unfocused_selected_fg_color %s;\n", c.Fg)
	fmt.Fprintf(&b, "@define-color warning_color %s;\n", c.Accent)
	fmt.Fprintf(&b, "@define-color error_color %s;\n\n", c.Urgent)

	// Minimal GTK3 widget overrides for PCManFM and consistent GTK3 theming
	b.WriteString(`window,
.background {
    background-color: @theme_bg_color;
    color: @theme_fg_color;
}

menubar {
    background-color: @rice_bg_alt;
    background-image: none;
    color: @theme_fg_color;
    border-bottom: 1px solid @borders;
}

menubar > menuitem {
    color: @theme_fg_color;
}

menubar > menuitem:hover {
    background-color: @theme_selected_bg_color;
    color: @theme_selected_fg_color;
}

toolbar {
    background-color: @theme_bg_color;
    background-image: none;
    color: @theme_fg_color;
    border-bottom: 1px solid @borders;
}

toolbar button {
    background-image: none;
    color: @theme_fg_color;
    border-color: transparent;
}

toolbar button:hover {
    background-color: @rice_bg_alt;
    border-color: @borders;
}

toolbar button:checked,
toolbar button:active {
    background-color: @theme_selected_bg_color;
    color: @theme_selected_fg_color;
}

notebook {
    background-color: @theme_bg_color;
    color: @theme_fg_color;
}

notebook > header {
    background-color: @rice_bg_alt;
    border-color: @borders;
}

notebook > header > tabs > tab {
    background-color: @rice_bg_alt;
    background-image: none;
    color: @insensitive_fg_color;
    border-color: @borders;
}

notebook > header > tabs > tab:checked {
    background-color: @theme_bg_color;
    color: @theme_fg_color;
    border-color: @rice_border_active;
}

notebook > stack {
    background-color: @theme_bg_color;
    color: @theme_fg_color;
}

treeview.view,
iconview.view {
    background-color: @theme_base_color;
    color: @theme_text_color;
}

treeview.view:selected,
treeview.view:selected:focus,
iconview.view:selected {
    background-color: @theme_selected_bg_color;
    color: @theme_selected_fg_color;
}

treeview.view header button {
    background-color: @theme_bg_color;
    background-image: none;
    color: @insensitive_fg_color;
    border-color: @borders;
}

entry {
    background-color: @theme_base_color;
    background-image: none;
    color: @theme_text_color;
    border: 1px solid @borders;
    caret-color: @theme_text_color;
}

entry:focus {
    border-color: @rice_border_active;
}

entry selection {
    background-color: @theme_selected_bg_color;
    color: @theme_selected_fg_color;
}

menu {
    background-color: @rice_bg_alt;
    color: @theme_fg_color;
    border: 1px solid @borders;
}

menuitem {
    color: @theme_fg_color;
}

menuitem:hover {
    background-color: @theme_selected_bg_color;
    color: @theme_selected_fg_color;
}

menuitem:disabled,
*:disabled {
    color: @insensitive_fg_color;
}

scrollbar {
    background-color: @theme_bg_color;
    border-color: @borders;
}

scrollbar slider {
    background-color: @borders;
    border-radius: 999px;
}

scrollbar slider:hover {
    background-color: @insensitive_fg_color;
}

scrollbar slider:active {
    background-color: @theme_selected_bg_color;
}
`)

	return b.String()
}

// UpdateGTK3CSS ensures `@import "colors.css";` appears at the top of gtk.css
// without overwriting any existing custom rules.
func UpdateGTK3CSS(existing string) string {
	normalized := strings.ReplaceAll(existing, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return gtk3ImportLine + "\n"
	}

	rawLines := strings.Split(strings.TrimSuffix(normalized, "\n"), "\n")

	// Check if colors.css is already imported before any CSS rule (tracking block comments).
	seenRule := false
	importInPreamble := false
	inComment := false
	for _, line := range rawLines {
		code := stripCSSCommentsLine(line, &inComment)
		trimmed := strings.TrimSpace(code)
		if trimmed == "" {
			continue
		}
		if isColorsCSSImport(trimmed) {
			if !seenRule {
				importInPreamble = true
			}
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "@import") || strings.HasPrefix(lower, "@charset") {
			continue
		}
		seenRule = true
	}

	if importInPreamble {
		return strings.Join(rawLines, "\n") + "\n"
	}

	// Remove any late/invalid colors.css import after rules and place it at the top.
	filtered := make([]string, 0, len(rawLines))
	inComment = false
	for _, line := range rawLines {
		code := stripCSSCommentsLine(line, &inComment)
		if isColorsCSSImport(strings.TrimSpace(code)) {
			continue
		}
		filtered = append(filtered, line)
	}

	var out []string
	out = append(out, gtk3ImportLine)
	if len(filtered) > 0 {
		first := strings.TrimSpace(filtered[0])
		if first != "" && !strings.HasPrefix(strings.ToLower(first), "@import") {
			out = append(out, "")
		}
	}
	out = append(out, filtered...)
	return strings.Join(out, "\n") + "\n"
}

func stripCSSCommentsLine(line string, inComment *bool) string {
	var b strings.Builder
	s := line
	for len(s) > 0 {
		if *inComment {
			end := strings.Index(s, "*/")
			if end < 0 {
				return b.String()
			}
			s = s[end+2:]
			*inComment = false
			continue
		}
		start := strings.Index(s, "/*")
		if start < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:start])
		s = s[start+2:]
		*inComment = true
	}
	return b.String()
}

func isColorsCSSImport(trimmed string) bool {
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "@import") {
		return false
	}
	return strings.Contains(lower, `"colors.css"`) ||
		strings.Contains(lower, `'colors.css'`) ||
		strings.Contains(lower, `url(colors.css)`)
}

// UpdateGTK3SettingsINI updates gtk-application-prefer-dark-theme inside [Settings]
// while preserving all other user settings (fonts, cursor, icon theme, comments, and sections).
func UpdateGTK3SettingsINI(existing string, preferDark bool) string {
	val := "0"
	if preferDark {
		val = "1"
	}
	desiredLine := "gtk-application-prefer-dark-theme=" + val

	normalized := strings.ReplaceAll(existing, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return "[Settings]\n" + desiredLine + "\n"
	}

	rawLines := strings.Split(strings.TrimSuffix(normalized, "\n"), "\n")
	var out []string
	inSettings := false
	hasSettingsSection := false
	wroteKey := false

	insertBeforeTrailingBlanks := func(lines []string, line string) []string {
		idx := len(lines)
		for idx > 0 && strings.TrimSpace(lines[idx-1]) == "" {
			idx--
		}
		res := make([]string, 0, len(lines)+1)
		res = append(res, lines[:idx]...)
		res = append(res, line)
		res = append(res, lines[idx:]...)
		return res
	}

	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if isINISectionHeader(trimmed) {
			if inSettings && !wroteKey {
				out = insertBeforeTrailingBlanks(out, desiredLine)
				wroteKey = true
			}
			section := strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			inSettings = section == "settings"
			if inSettings {
				hasSettingsSection = true
			}
			out = append(out, line)
			continue
		}

		if inSettings && trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, ";") {
			if eq := strings.IndexByte(line, '='); eq > 0 {
				key := strings.ToLower(strings.TrimSpace(line[:eq]))
				if key == "gtk-application-prefer-dark-theme" {
					if !wroteKey {
						out = append(out, desiredLine)
						wroteKey = true
					}
					continue
				}
			}
		}

		out = append(out, line)
	}

	if inSettings && !wroteKey {
		out = insertBeforeTrailingBlanks(out, desiredLine)
		wroteKey = true
	}

	if !hasSettingsSection {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		out = append(out, "[Settings]", desiredLine)
	}

	return strings.Join(out, "\n") + "\n"
}

// WriteGTK3Theme updates ~/.config/gtk-3.0/colors.css, ensures gtk.css imports it,
// and updates gtk-application-prefer-dark-theme in settings.ini.
func WriteGTK3Theme(colorsCSSPath, gtkCSSPath, settingsIniPath string, t theme.Theme) error {
	if err := config.WriteFileAtomic(colorsCSSPath, []byte(RenderGTK3ColorsCSS(t)), 0o644); err != nil {
		return fmt.Errorf("write gtk3 colors.css: %w", err)
	}

	var existingCSS string
	if data, err := os.ReadFile(gtkCSSPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read gtk3 gtk.css %s: %w", gtkCSSPath, err)
	} else if err == nil {
		existingCSS = string(data)
	}
	if err := config.WriteFileAtomic(gtkCSSPath, []byte(UpdateGTK3CSS(existingCSS)), 0o644); err != nil {
		return fmt.Errorf("write gtk3 gtk.css: %w", err)
	}

	var existingSettings string
	if data, err := os.ReadFile(settingsIniPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read gtk3 settings.ini %s: %w", settingsIniPath, err)
	} else if err == nil {
		existingSettings = string(data)
	}
	preferDark := !theme.IsLightTheme(t)
	if err := config.WriteFileAtomic(settingsIniPath, []byte(UpdateGTK3SettingsINI(existingSettings, preferDark)), 0o644); err != nil {
		return fmt.Errorf("write gtk3 settings.ini: %w", err)
	}

	return nil
}
