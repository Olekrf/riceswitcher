package apply

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

// UpdateMakoConfig updates background-color, text-color, and border-color in the global
// (pre-criteria) section of ~/.config/mako/config while preserving all other settings.
func UpdateMakoConfig(existing string, t theme.Theme) string {
	desired := []struct {
		key string
		val string
	}{
		{"background-color", t.Colors.Bg},
		{"text-color", t.Colors.Fg},
		{"border-color", t.Colors.BorderActive},
	}

	desiredMap := map[string]string{
		"background-color": t.Colors.Bg,
		"text-color":       t.Colors.Fg,
		"border-color":     t.Colors.BorderActive,
	}

	normalized := strings.ReplaceAll(existing, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		var lines []string
		for _, item := range desired {
			lines = append(lines, fmt.Sprintf("%s=%s", item.key, item.val))
		}
		return strings.Join(lines, "\n") + "\n"
	}

	rawLines := strings.Split(strings.TrimSuffix(normalized, "\n"), "\n")
	seen := make(map[string]bool, len(desired))
	var globalLines []string
	var restLines []string
	inSection := false

	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if !inSection && isINISectionHeader(trimmed) {
			inSection = true
		}

		if inSection {
			restLines = append(restLines, line)
			continue
		}

		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			if eq := strings.IndexByte(line, '='); eq > 0 {
				key := strings.TrimSpace(line[:eq])
				if newVal, managed := desiredMap[key]; managed {
					if !seen[key] {
						globalLines = append(globalLines, fmt.Sprintf("%s=%s", key, newVal))
						seen[key] = true
					}
					continue
				}
			}
		}

		globalLines = append(globalLines, line)
	}

	var missing []string
	for _, item := range desired {
		if !seen[item.key] {
			missing = append(missing, fmt.Sprintf("%s=%s", item.key, item.val))
		}
	}

	if len(missing) > 0 {
		// Insert missing keys right before trailing blank lines of the global block.
		insertAt := len(globalLines)
		for insertAt > 0 && strings.TrimSpace(globalLines[insertAt-1]) == "" {
			insertAt--
		}
		updatedGlobal := make([]string, 0, len(globalLines)+len(missing))
		updatedGlobal = append(updatedGlobal, globalLines[:insertAt]...)
		updatedGlobal = append(updatedGlobal, missing...)
		updatedGlobal = append(updatedGlobal, globalLines[insertAt:]...)
		globalLines = updatedGlobal
	}

	out := append(globalLines, restLines...)
	return strings.Join(out, "\n") + "\n"
}

// WriteMakoTheme reads ~/.config/mako/config (if present), updates color keys, and writes atomically.
func WriteMakoTheme(path string, t theme.Theme) error {
	var existing string
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read mako config %s: %w", path, err)
	}
	if err == nil {
		existing = string(data)
	}

	updated := UpdateMakoConfig(existing, t)
	return config.WriteFileAtomic(path, []byte(updated), 0o644)
}

// ReloadMako reloads the running mako daemon.
func ReloadMako(r Runner) error {
	return r.Run("makoctl", "reload")
}
