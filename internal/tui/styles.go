package tui

import "github.com/charmbracelet/lipgloss"

// styles uses only default foreground and standard ANSI palette indices (no hardcoded
// container backgrounds) so the TUI stays legible across both dark and light themes
// whenever foot colors update live via OSC escape sequences.
type styles struct {
	tabActive    lipgloss.Style
	tabInactive  lipgloss.Style
	rule         lipgloss.Style
	pane         lipgloss.Style
	paneFocused  lipgloss.Style
	item         lipgloss.Style
	itemSelected lipgloss.Style
	cursor       lipgloss.Style
	activeDot    lipgloss.Style
	badge        lipgloss.Style
	heading      lipgloss.Style
	dim          lipgloss.Style
	key          lipgloss.Style
	statusOK     lipgloss.Style
	statusWarn   lipgloss.Style
	statusErr    lipgloss.Style
	statusBusy   lipgloss.Style
}

func defaultStyles() styles {
	return styles{
		tabActive:    lipgloss.NewStyle().Bold(true).Underline(true),
		tabInactive:  lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
		rule:         lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
		pane:         lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("8")).Padding(0, 1),
		paneFocused:  lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("6")).Padding(0, 1),
		item:         lipgloss.NewStyle(),
		itemSelected: lipgloss.NewStyle().Bold(true),
		cursor:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6")),
		activeDot:    lipgloss.NewStyle().Foreground(lipgloss.Color("2")),
		badge:        lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2")),
		heading:      lipgloss.NewStyle().Bold(true),
		dim:          lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
		key:          lipgloss.NewStyle().Bold(true),
		statusOK:     lipgloss.NewStyle().Foreground(lipgloss.Color("2")),
		statusWarn:   lipgloss.NewStyle().Foreground(lipgloss.Color("3")),
		statusErr:    lipgloss.NewStyle().Foreground(lipgloss.Color("1")),
		statusBusy:   lipgloss.NewStyle().Foreground(lipgloss.Color("6")),
	}
}

// colorSwatch renders a fixed-width true-color background block for theme palette previews.
func colorSwatch(hex string, width int) string {
	if width <= 0 {
		width = 2
	}
	block := ""
	for i := 0; i < width; i++ {
		block += " "
	}
	return lipgloss.NewStyle().Background(lipgloss.Color(hex)).Render(block)
}
