package apply

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

// RenderSwayTheme formats ~/.config/sway/theme.conf for the given theme.
func RenderSwayTheme(t theme.Theme) string {
	c := t.Colors
	var b strings.Builder
	fmt.Fprintf(&b, "# Managed by riceswitcher — theme: %s\n", t.Name)
	fmt.Fprintf(&b, "default_border pixel %d\n", t.BorderWidth)
	fmt.Fprintf(&b, "gaps inner %d\n", t.GapsInner)
	fmt.Fprintf(&b, "gaps outer %d\n", t.GapsOuter)
	b.WriteByte('\n')
	fmt.Fprintf(&b, "client.focused          %s %s %s %s %s\n", c.BorderActive, c.Bg, c.Fg, c.Accent, c.BorderActive)
	fmt.Fprintf(&b, "client.focused_inactive %s %s %s %s %s\n", c.BorderInactive, c.Bg, c.FgDim, c.BorderInactive, c.BorderInactive)
	fmt.Fprintf(&b, "client.unfocused        %s %s %s %s %s\n", c.BorderInactive, c.BgAlt, c.FgDim, c.BorderInactive, c.BorderInactive)
	fmt.Fprintf(&b, "client.urgent           %s %s %s %s %s\n", c.Urgent, c.Bg, c.Fg, c.Urgent, c.Urgent)
	return b.String()
}

// WriteSwayTheme writes ~/.config/sway/theme.conf atomically.
func WriteSwayTheme(path string, t theme.Theme) error {
	return config.WriteFileAtomic(path, []byte(RenderSwayTheme(t)), 0o644)
}

// ReloadSway reloads Sway and updates inner and outer gaps on all open workspaces immediately.
func ReloadSway(r Runner, t theme.Theme) error {
	if err := r.Run("swaymsg", "-q", "reload"); err != nil {
		return err
	}
	if err := r.Run("swaymsg", "-q", "gaps", "inner", "all", "set", strconv.Itoa(t.GapsInner)); err != nil {
		return err
	}
	if err := r.Run("swaymsg", "-q", "gaps", "outer", "all", "set", strconv.Itoa(t.GapsOuter)); err != nil {
		return err
	}
	return nil
}

// SetSwayWallpaper sets the background image across all outputs via swaymsg.
func SetSwayWallpaper(r Runner, absPath string) error {
	cmd := fmt.Sprintf(`output * bg "%s" fill`, escapeSwayQuoted(absPath))
	return r.Run("swaymsg", "-q", cmd)
}

func escapeSwayQuoted(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
