package apply

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Olekrf/riceswitcher/internal/config"
	"github.com/Olekrf/riceswitcher/internal/theme"
)

// RenderFootTheme formats ~/.config/foot/theme.ini using the [colors-dark] section
// with 6-digit hex values without '#'.
func RenderFootTheme(t theme.Theme) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Managed by riceswitcher — theme: %s\n", t.Name)
	b.WriteString("[colors-dark]\n")
	fmt.Fprintf(&b, "background=%s\n", theme.StripHash(t.Colors.Bg))
	fmt.Fprintf(&b, "foreground=%s\n", theme.StripHash(t.Colors.Fg))
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "regular%d=%s\n", i, theme.StripHash(t.Colors.ANSI[i]))
	}
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "bright%d=%s\n", i, theme.StripHash(t.Colors.ANSI[i+8]))
	}
	return b.String()
}

// WriteFootTheme writes ~/.config/foot/theme.ini atomically without touching foot.ini.
func WriteFootTheme(path string, t theme.Theme) error {
	return config.WriteFileAtomic(path, []byte(RenderFootTheme(t)), 0o644)
}

// BuildOSCSequence builds OSC 10 (fg), OSC 11 (bg), and OSC 4 (ANSI 0-15) escape sequences
// terminated by ST (\x1b\\) for live terminal color updates.
func BuildOSCSequence(t theme.Theme) []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "\x1b]10;%s\x1b\\", t.Colors.Fg)
	fmt.Fprintf(&buf, "\x1b]11;%s\x1b\\", t.Colors.Bg)
	for i, c := range t.Colors.ANSI {
		fmt.Fprintf(&buf, "\x1b]4;%d;%s\x1b\\", i, c)
	}
	return buf.Bytes()
}

// BroadcastFootOSC sends OSC color sequences to all writable /dev/pts/* character devices
// owned by the current effective user. Returns the number of terminals updated.
func BroadcastFootOSC(ptsDir string, seq []byte) int {
	if ptsDir == "" || len(seq) == 0 {
		return 0
	}

	entries, err := os.ReadDir(ptsDir)
	if err != nil {
		return 0
	}

	uid := uint32(os.Geteuid())
	updated := 0

	for _, entry := range entries {
		// Only target numeric pseudo-terminals (/dev/pts/0, 1, ...); skip ptmx etc.
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}

		p := filepath.Join(ptsDir, entry.Name())
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if info.Mode()&os.ModeCharDevice == 0 {
			continue
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != uid {
			continue
		}

		fd, err := syscall.Open(p, syscall.O_WRONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
		if err != nil {
			continue
		}

		if writeAllNonBlock(fd, seq) {
			updated++
		}
		_ = syscall.Close(fd)
	}

	return updated
}

func writeAllNonBlock(fd int, data []byte) bool {
	written := 0
	for attempts := 0; written < len(data) && attempts < 4; attempts++ {
		n, err := syscall.Write(fd, data[written:])
		if n > 0 {
			written += n
		}
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return false
		}
	}
	return written == len(data)
}
