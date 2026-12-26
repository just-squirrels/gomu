package ui

import "github.com/charmbracelet/lipgloss"

var (
	colorPurple = lipgloss.Color("#A78BFA")
	colorCyan   = lipgloss.Color("#67E8F9")
	colorGreen  = lipgloss.Color("#6EE7B7")
	colorYellow = lipgloss.Color("#FDE68A")
	colorRed    = lipgloss.Color("#FDA4AF")
	colorMuted  = lipgloss.Color("#94A3B8")
	colorBorder = lipgloss.Color("#475569")
	colorDark   = lipgloss.Color("#1E1B4B")

	titleStyle        = lipgloss.NewStyle().Bold(true).Background(colorPurple).Foreground(colorDark)
	worldStyle        = lipgloss.NewStyle().Foreground(colorCyan).Bold(true)
	mutedStyle        = lipgloss.NewStyle().Foreground(colorMuted)
	localStyle        = lipgloss.NewStyle().Foreground(colorMuted)
	promptStyle       = lipgloss.NewStyle().Foreground(colorPurple).Bold(true)
	placeholderStyle  = lipgloss.NewStyle().Foreground(colorMuted)
	successStyle      = lipgloss.NewStyle().Foreground(colorGreen)
	connectingStyle   = lipgloss.NewStyle().Foreground(colorYellow)
	disconnectedStyle = lipgloss.NewStyle().Foreground(colorRed)
	errorStyle        = lipgloss.NewStyle().Foreground(colorRed)

	headerStyle = lipgloss.NewStyle().Padding(0, 1)
	bodyStyle   = lipgloss.NewStyle().Padding(0, 1)
	footerStyle = lipgloss.NewStyle().Padding(0, 1)
	inputStyle  = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)
)
