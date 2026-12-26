package theme

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Colors defines the palette of a rice theme.
type Colors struct {
	Bg             string   `json:"bg"`
	BgAlt          string   `json:"bg_alt"`
	Fg             string   `json:"fg"`
	FgDim          string   `json:"fg_dim"`
	Accent         string   `json:"accent"`
	Urgent         string   `json:"urgent"`
	BorderActive   string   `json:"border_active"`
	BorderInactive string   `json:"border_inactive"`
	ANSI           []string `json:"ansi"`
}

// Theme defines a complete theme including Sway layout geometry and color palette.
type Theme struct {
	ID          string `json:"-"`
	FilePath    string `json:"-"`
	Name        string `json:"name"`
	GapsInner   int    `json:"gaps_inner"`
	GapsOuter   int    `json:"gaps_outer"`
	BorderWidth int    `json:"border_width"`
	Colors      Colors `json:"colors"`
}

// NormalizeHex validates a 6-digit hex color (with or without leading '#')
// and returns it normalized as lowercase "#rrggbb".
func NormalizeHex(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return "", fmt.Errorf("invalid hex color %q: expected 6 hex digits", raw)
	}
	for i := 0; i < 6; i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return "", fmt.Errorf("invalid hex color %q: non-hex character %q", raw, c)
		}
	}
	return "#" + strings.ToLower(s), nil
}

// StripHash removes a leading '#' from a hex color string.
func StripHash(hex string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hex)), "#")
}

// HexRGBA returns a hex color in RRGGBBAA format (no leading '#').
func HexRGBA(hex, alpha string) string {
	return StripHash(hex) + strings.ToLower(alpha)
}

// ParseRGB converts a "#rrggbb" (or "rrggbb") hex string to RGB bytes.
func ParseRGB(hex string) (uint8, uint8, uint8, error) {
	norm, err := NormalizeHex(hex)
	if err != nil {
		return 0, 0, 0, err
	}
	v, err := strconv.ParseUint(norm[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, err
	}
	return uint8((v >> 16) & 0xff), uint8((v >> 8) & 0xff), uint8(v & 0xff), nil
}

// Validate normalizes and verifies all fields in the Theme.
func (t *Theme) Validate() error {
	if t.Name == "" {
		return errors.New("theme name is required")
	}
	if t.GapsInner < 0 {
		return fmt.Errorf("gaps_inner must be >= 0 (got %d)", t.GapsInner)
	}
	if t.GapsOuter < 0 {
		return fmt.Errorf("gaps_outer must be >= 0 (got %d)", t.GapsOuter)
	}
	if t.BorderWidth < 0 {
		return fmt.Errorf("border_width must be >= 0 (got %d)", t.BorderWidth)
	}

	fields := []struct {
		label string
		ptr   *string
	}{
		{"colors.bg", &t.Colors.Bg},
		{"colors.bg_alt", &t.Colors.BgAlt},
		{"colors.fg", &t.Colors.Fg},
		{"colors.fg_dim", &t.Colors.FgDim},
		{"colors.accent", &t.Colors.Accent},
		{"colors.urgent", &t.Colors.Urgent},
		{"colors.border_active", &t.Colors.BorderActive},
		{"colors.border_inactive", &t.Colors.BorderInactive},
	}

	for _, f := range fields {
		norm, err := NormalizeHex(*f.ptr)
		if err != nil {
			return fmt.Errorf("%s: %w", f.label, err)
		}
		*f.ptr = norm
	}

	if len(t.Colors.ANSI) != 16 {
		return fmt.Errorf("colors.ansi must contain exactly 16 colors (got %d)", len(t.Colors.ANSI))
	}
	for i := range t.Colors.ANSI {
		norm, err := NormalizeHex(t.Colors.ANSI[i])
		if err != nil {
			return fmt.Errorf("colors.ansi[%d]: %w", i, err)
		}
		t.Colors.ANSI[i] = norm
	}

	return nil
}

// LoadFile reads and validates a single theme JSON file.
func LoadFile(path string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, fmt.Errorf("read theme %s: %w", path, err)
	}

	var t Theme
	if err := json.Unmarshal(data, &t); err != nil {
		return Theme{}, fmt.Errorf("parse theme %s: %w", path, err)
	}

	base := filepath.Base(path)
	t.ID = strings.TrimSuffix(base, filepath.Ext(base))
	t.FilePath = path
	if strings.TrimSpace(t.Name) == "" {
		t.Name = t.ID
	}

	if err := t.Validate(); err != nil {
		return Theme{}, fmt.Errorf("validate theme %s: %w", path, err)
	}
	return t, nil
}

// LoadAll reads all *.json themes from dir, sorted alphabetically by ID.
func LoadAll(dir string) ([]Theme, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read themes directory %s: %w", dir, err)
	}

	var themes []Theme
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		t, err := LoadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		themes = append(themes, t)
	}

	sort.Slice(themes, func(i, j int) bool {
		li := strings.ToLower(themes[i].ID)
		lj := strings.ToLower(themes[j].ID)
		if li != lj {
			return li < lj
		}
		return themes[i].ID < themes[j].ID
	})

	return themes, nil
}

// Find locates a theme by filename ID or JSON name (exact match first, then case-insensitive).
func Find(dir, query string) (Theme, error) {
	q := strings.TrimSpace(query)
	q = strings.TrimSuffix(q, ".json")
	if q == "" {
		return Theme{}, errors.New("theme name cannot be empty")
	}

	themes, err := LoadAll(dir)
	if err != nil {
		return Theme{}, err
	}
	if len(themes) == 0 {
		return Theme{}, fmt.Errorf("no themes found in %s", dir)
	}

	for _, t := range themes {
		if t.ID == q || t.Name == q {
			return t, nil
		}
	}
	for _, t := range themes {
		if strings.EqualFold(t.ID, q) || strings.EqualFold(t.Name, q) {
			return t, nil
		}
	}

	names := make([]string, len(themes))
	for i, t := range themes {
		names[i] = t.ID
	}
	return Theme{}, fmt.Errorf("theme %q not found (available: %s)", query, strings.Join(names, ", "))
}
