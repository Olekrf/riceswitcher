package apply

import (
	"fmt"
	"strings"

	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

// RenderWaybarColors formats ~/.config/waybar/colors.css with @define-color variables.
func RenderWaybarColors(t theme.Theme) string {
	c := t.Colors
	var b strings.Builder
	fmt.Fprintf(&b, "/* Managed by riceswitcher — theme: %s */\n", t.Name)
	fmt.Fprintf(&b, "@define-color bg %s;\n", c.Bg)
	fmt.Fprintf(&b, "@define-color bg_alt %s;\n", c.BgAlt)
	fmt.Fprintf(&b, "@define-color fg %s;\n", c.Fg)
	fmt.Fprintf(&b, "@define-color fg_dim %s;\n", c.FgDim)
	fmt.Fprintf(&b, "@define-color accent %s;\n", c.Accent)
	fmt.Fprintf(&b, "@define-color urgent %s;\n", c.Urgent)
	fmt.Fprintf(&b, "@define-color border %s;\n", c.BorderActive)
	b.WriteByte('\n')
	b.WriteString("/* Compatibility aliases */\n")
	fmt.Fprintf(&b, "@define-color fg_muted %s;\n", c.FgDim)
	fmt.Fprintf(&b, "@define-color border_active %s;\n", c.BorderActive)
	fmt.Fprintf(&b, "@define-color border_inactive %s;\n", c.BorderInactive)
	return b.String()
}

// WriteWaybarColors writes ~/.config/waybar/colors.css atomically.
func WriteWaybarColors(path string, t theme.Theme) error {
	return config.WriteFileAtomic(path, []byte(RenderWaybarColors(t)), 0o644)
}

// ReloadWaybar reloads Waybar via SIGUSR2 without flicker, ignoring errors if not running.
func ReloadWaybar(r Runner) {
	_ = r.Run("pkill", "-SIGUSR2", "waybar")
}
