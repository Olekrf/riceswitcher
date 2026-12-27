# riceswitcher

Fast, lightweight CLI & TUI theme and wallpaper manager for **Sway**, written in Go with zero heavy dependencies (`pywal`/`matugen`/`swww` not required).

## Features

- **Interactive TUI** (Bubbletea + Lipgloss) with Vim-style navigation and color swatch previews
- **Live theme switching** across Sway, Foot (instant OSC color updates in open terminals), Waybar, Fuzzel, Mako, and GTK3
- **Dynamic themes** (`dynamic-dark`, `dynamic-light`) generated directly from your wallpaper
- **Auto-match** — picks the closest static theme for a wallpaper using CIELAB perceptual color distance
- **Persistent state** (`state.json`) with one-command `restore` on Sway startup

## Install

### Quick install (prebuilt binary)

```sh
curl -fsSL https://raw.githubusercontent.com/Olekrf/riceswitcher/main/install.sh | sh
```

### Build with Go

```sh
GOBIN="$HOME/.local/bin" go install github.com/Olekrf/riceswitcher/cmd/riceswitcher@latest
```

## Usage

```sh
riceswitcher                       # Launch interactive TUI
riceswitcher theme <name>          # Apply static or dynamic theme (dynamic-dark, dynamic-light)
riceswitcher wp <path>             # Set wallpaper via swaymsg
riceswitcher restore               # Restore last theme & wallpaper (for Sway startup)
riceswitcher list                  # List themes and wallpapers
```

### TUI Keybinds

| Key | Action |
| --- | --- |
| `Tab` / `h` / `l` | Switch between Themes and Wallpapers |
| `j` / `k` | Navigate list |
| `Enter` | Apply selected theme or wallpaper |
| `d` / `D` | Apply wallpaper + `dynamic-dark` / `dynamic-light` |
| `a` | Auto-match closest static theme to wallpaper |
| `q` | Quit |

## Paths

- Themes: `~/.config/rice/themes/*.json`
- State: `~/.config/rice/state.json`
- Wallpapers: `~/Pictures/wallpapers/`

## Sway Integration

```sway
include ~/.config/sway/theme.conf
exec $HOME/.local/bin/riceswitcher restore

for_window [app_id="riceswitcher-tui"] floating enable, resize set 65 ppt 70 ppt, move position center
bindsym $mod+r exec foot -a riceswitcher-tui $HOME/.local/bin/riceswitcher
```
