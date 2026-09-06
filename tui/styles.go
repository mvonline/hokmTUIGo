package tui

import "github.com/charmbracelet/lipgloss"

var (
	// Theme Colors inspired by cli.poker
	ColorBgDark    = lipgloss.Color("#0D1117")
	ColorCardBg    = lipgloss.Color("#161B22")
	ColorBorder    = lipgloss.Color("#30363D")
	ColorActive    = lipgloss.Color("#58A6FF")
	ColorCyan      = lipgloss.Color("#39C5BB")
	ColorGold      = lipgloss.Color("#F1E05A")
	ColorRed       = lipgloss.Color("#FF7B72")
	ColorGreen     = lipgloss.Color("#56D364")
	ColorMuted     = lipgloss.Color("#8B949E")
	ColorTextLight = lipgloss.Color("#F0F6FC")

	// Base Typography
	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorCyan).
			Padding(0, 1)

	SubtitleStyle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			Italic(true)

	HeaderBox = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1).
			Width(78)

	StatsBox = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(1, 2).
			Width(78)

	MenuItemStyle = lipgloss.NewStyle().
			Foreground(ColorTextLight)

	SelectedMenuItemStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorActive)

	BadgeProvisional = lipgloss.NewStyle().
				Foreground(ColorGold).
				Bold(true).
				Padding(0, 1)

	BadgeEstablished = lipgloss.NewStyle().
				Foreground(ColorGreen).
				Bold(true).
				Padding(0, 1)

	BadgeBot = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#BC8CFF")).
			Bold(true).
			Padding(0, 1)

	BadgeHuman = lipgloss.NewStyle().
			Foreground(ColorCyan).
			Bold(true).
			Padding(0, 1)

	HelpStyle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			PaddingTop(1)

	TableContainer = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1).
			Width(78)

	// Wide Game Stage Styles
	TableFeltStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#1E3A5F")).
			Padding(1, 1)

	SeatBoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1)

	HistoryBoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#30363D")).
			Padding(0, 1)

	SuitSelectBox = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Width(16).
			Height(3).
			Align(lipgloss.Center)

	SuitSelectBoxActive = lipgloss.NewStyle().
				BorderStyle(lipgloss.RoundedBorder()).
				BorderForeground(ColorGold).
				Width(16).
				Height(3).
				Align(lipgloss.Center).
				Bold(true)
)
