package apply

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

// RenderFuzzelColorsSection returns the [colors] section for fuzzel.ini using RRGGBBff values.
func RenderFuzzelColorsSection(t theme.Theme) []string {
	c := t.Colors
	return []string{
		"[colors]",
		fmt.Sprintf("background=%s", theme.HexRGBA(c.Bg, "ff")),
		fmt.Sprintf("text=%s", theme.HexRGBA(c.Fg, "ff")),
		fmt.Sprintf("prompt=%s", theme.HexRGBA(c.Accent, "ff")),
		fmt.Sprintf("placeholder=%s", theme.HexRGBA(c.FgDim, "ff")),
		fmt.Sprintf("input=%s", theme.HexRGBA(c.Fg, "ff")),
		fmt.Sprintf("match=%s", theme.HexRGBA(c.Accent, "ff")),
		fmt.Sprintf("selection=%s", theme.HexRGBA(c.BgAlt, "ff")),
		fmt.Sprintf("selection-text=%s", theme.HexRGBA(c.Fg, "ff")),
		fmt.Sprintf("selection-match=%s", theme.HexRGBA(c.Accent, "ff")),
		fmt.Sprintf("counter=%s", theme.HexRGBA(c.FgDim, "ff")),
		fmt.Sprintf("border=%s", theme.HexRGBA(c.BorderActive, "ff")),
	}
}

// UpdateFuzzelINI replaces or appends only the [colors] section of fuzzel.ini,
// preserving [main] and all other user sections and comments verbatim.
func UpdateFuzzelINI(existing string, t theme.Theme) string {
	colorsLines := RenderFuzzelColorsSection(t)
	normalized := strings.ReplaceAll(existing, "\r\n", "\n")

	if strings.TrimSpace(normalized) == "" {
		return strings.Join(colorsLines, "\n") + "\n"
	}

	rawLines := strings.Split(strings.TrimSuffix(normalized, "\n"), "\n")
	var out []string
	inColors := false
	replaced := false

	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if isINISectionHeader(trimmed) {
			section := strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			if section == "colors" {
				if !replaced {
					out = append(out, colorsLines...)
					replaced = true
				}
				inColors = true
				continue
			}
			if inColors {
				// Preserve clean visual spacing before the next section header.
				if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
					out = append(out, "")
				}
				inColors = false
			}
		}

		if inColors {
			continue
		}
		out = append(out, line)
	}

	if !replaced {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		out = append(out, colorsLines...)
	}

	return strings.Join(out, "\n") + "\n"
}

// WriteFuzzelTheme reads ~/.config/fuzzel/fuzzel.ini (if present), updates only [colors],
// and writes the file back atomically.
func WriteFuzzelTheme(path string, t theme.Theme) error {
	var existing string
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read fuzzel config %s: %w", path, err)
	}
	if err == nil {
		existing = string(data)
	}

	updated := UpdateFuzzelINI(existing, t)
	return config.WriteFileAtomic(path, []byte(updated), 0o644)
}

func isINISectionHeader(trimmed string) bool {
	return len(trimmed) >= 3 && trimmed[0] == '[' && trimmed[len(trimmed)-1] == ']'
}
