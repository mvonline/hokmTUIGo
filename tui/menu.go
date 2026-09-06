package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/masoud/hokmCLI/ranking"
)

type ViewState int

const (
	ViewMenu ViewState = iota
	ViewLeaderboard
	ViewMatchHistory
	ViewStats
	ViewQueue
	ViewGame
)

type QueueTickMsg struct{}

// MenuModel is the root Bubbletea model representing the cli.poker-inspired dashboard.
type MenuModel struct {
	State         ViewState
	Cursor        int
	MenuItems     []string
	Leaderboard   *ranking.Leaderboard
	UserProfile   *ranking.PlayerProfile
	MatchWithBots bool
	QueueSeconds  int
	Game          *GameModel
	Width         int
	Height        int
}

func NewMenuModel(lb *ranking.Leaderboard, userProfile *ranking.PlayerProfile) *MenuModel {
	if lb == nil {
		lb = ranking.NewLeaderboard()
	}
	if userProfile == nil {
		userProfile = lb.RegisterOrGetPlayer("user_masoud", "masoud (You)", ranking.TypeHuman)
		userProfile.Rating = ranking.NewCustomRating(28.5, 3.1, 14, 5) // Established Gold player
	}

	return &MenuModel{
		State:  ViewMenu,
		Cursor: 0,
		MenuItems: []string{
			"Find Match (Ranked 2v2)",
			"Play vs AI Bots (Practice)",
			"Global Leaderboard",
			"Completed Matches & History",
			"My Career Stats",
			"Match with Bots: [ON]",
			"Quit Game",
		},
		Leaderboard:   lb,
		UserProfile:   userProfile,
		MatchWithBots: true,
		QueueSeconds:  0,
		Width:         105,
		Height:        30,
	}
}

func (m *MenuModel) Init() tea.Cmd {
	return nil
}

func (m *MenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// If currently inside an active card table game, delegate to GameModel
	if m.State == ViewGame && m.Game != nil {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.String() == "esc" || msg.String() == "q" || msg.String() == "ctrl+c" {
				m.State = ViewMenu
				return m, nil
			}
		}
		_, cmd := m.Game.Update(msg)
		return m, cmd
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		return m, nil

	case QueueTickMsg:
		if m.State == ViewQueue {
			m.QueueSeconds++
			// Auto-match after 3 seconds in demo queue
			if m.QueueSeconds >= 3 {
				m.State = ViewGame
				m.Game = NewGameModel(m.Leaderboard, m.MatchWithBots)
				return m, m.Game.Init()
			}
			return m, tea.Tick(time.Second, func(t time.Time) tea.Msg {
				return QueueTickMsg{}
			})
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			if m.State == ViewMenu {
				return m, tea.Quit
			}
			m.State = ViewMenu
			return m, nil

		case "up", "k":
			if m.State == ViewMenu && m.Cursor > 0 {
				m.Cursor--
			}
			return m, nil

		case "down", "j":
			if m.State == ViewMenu && m.Cursor < len(m.MenuItems)-1 {
				m.Cursor++
			}
			return m, nil

		case "b":
			// Toggle bot matchmaking hotkey
			m.MatchWithBots = !m.MatchWithBots
			if m.MatchWithBots {
				m.MenuItems[5] = "Match with Bots: [ON]"
			} else {
				m.MenuItems[5] = "Match with Bots: [OFF]"
			}
			return m, nil

		case "enter", " ":
			switch m.State {
			case ViewMenu:
				switch m.Cursor {
				case 0: // Find Match
					m.State = ViewQueue
					m.QueueSeconds = 0
					return m, tea.Tick(time.Second, func(t time.Time) tea.Msg {
						return QueueTickMsg{}
					})
				case 1: // Play vs AI Bots
					m.State = ViewGame
					m.Game = NewGameModel(m.Leaderboard, true)
					return m, m.Game.Init()
				case 2: // Global Leaderboard
					m.State = ViewLeaderboard
				case 3: // Completed Matches
					m.State = ViewMatchHistory
				case 4: // My Stats
					m.State = ViewStats
				case 5: // Toggle bots
					m.MatchWithBots = !m.MatchWithBots
					if m.MatchWithBots {
						m.MenuItems[5] = "Match with Bots: [ON]"
					} else {
						m.MenuItems[5] = "Match with Bots: [OFF]"
					}
				case 6: // Quit
					return m, tea.Quit
				}
			case ViewLeaderboard, ViewMatchHistory, ViewStats, ViewQueue:
				m.State = ViewMenu
			}
		}
	}

	return m, nil
}

func (m *MenuModel) View() string {
	if m.State == ViewGame && m.Game != nil {
		return m.Game.View()
	}

	var b strings.Builder

	// Top Banner / Header
	b.WriteString(m.renderHeader())
	b.WriteString("\n")

	// Player Stats Card
	b.WriteString(m.renderPlayerStatsCard())
	b.WriteString("\n")

	// View-specific body
	switch m.State {
	case ViewMenu:
		b.WriteString(m.renderMainMenu())
	case ViewLeaderboard:
		b.WriteString(m.renderLeaderboard())
	case ViewMatchHistory:
		b.WriteString(m.renderMatchHistory())
	case ViewStats:
		b.WriteString(m.renderDetailedStats())
	case ViewQueue:
		b.WriteString(m.renderQueue())
	}

	// Bottom Help bar
	b.WriteString(m.renderFooter())

	return b.String()
}

func (m *MenuModel) renderHeader() string {
	title := TitleStyle.Render("♠ ♥  HOKM CLI  ♦ ♣")
	sub := SubtitleStyle.Render("Persian Trick-Taking Arena • Competitive TrueSkill 2v2")

	statusPill := lipgloss.NewStyle().
		Foreground(ColorGreen).
		Render("● SSH ACTIVE | TICK 60Hz | REGION: EU-WEST")

	content := fmt.Sprintf("%s  %s\n%s", title, statusPill, sub)
	return HeaderBox.Width(m.Width - 4).Render(content)
}

func (m *MenuModel) renderPlayerStatsCard() string {
	r := m.UserProfile.Rating

	statusBadge := BadgeEstablished.Render("ESTABLISHED")
	if r.IsProvisional() {
		statusBadge = BadgeProvisional.Render(fmt.Sprintf("PROVISIONAL (%d/10)", r.GamesPlayed))
	}

	tierStyle := lipgloss.NewStyle().Bold(true).Foreground(ColorGold)

	line1 := fmt.Sprintf(
		"Player: %s  %s    Tier: %s    Skill Score: %s",
		lipgloss.NewStyle().Bold(true).Foreground(ColorTextLight).Render(m.UserProfile.Username),
		statusBadge,
		tierStyle.Render(r.Tier()),
		lipgloss.NewStyle().Bold(true).Foreground(ColorCyan).Render(fmt.Sprintf("%d", r.SkillScore())),
	)

	line2 := fmt.Sprintf(
		"Confidence Meter: %s    Record: %dW - %dL (%.1f%% Win Rate)",
		r.ConfidenceBar(16),
		r.Wins,
		r.Losses,
		r.WinRate(),
	)

	return StatsBox.Width(m.Width - 4).Render(fmt.Sprintf("%s\n%s", line1, line2))
}

func (m *MenuModel) renderMainMenu() string {
	rows := []string{
		lipgloss.NewStyle().Bold(true).Foreground(ColorActive).Render("  NAVIGATION MENU"),
		lipgloss.NewStyle().Foreground(ColorBorder).Render("  ─────────────────────────────────────────────────────────────"),
	}

	for i, item := range m.MenuItems {
		if i == m.Cursor {
			arrow := lipgloss.NewStyle().Foreground(ColorGold).Render("▶ ")
			rows = append(rows, "  "+arrow+SelectedMenuItemStyle.Render(item))
		} else {
			rows = append(rows, "    "+MenuItemStyle.Render(item))
		}
	}

	// Joining at the left edge keeps each row anchored at column zero; no
	// viewport-width style is involved in navigation alignment.
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func (m *MenuModel) renderLeaderboard() string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(ColorGold).
		Render("  GLOBAL 2v2 LEADERBOARD (HUMAN & AI BENCHMARKS)\n"))
	b.WriteString(lipgloss.NewStyle().Foreground(ColorBorder).
		Render("  ─────────────────────────────────────────────────────────────────────────\n"))

	header := fmt.Sprintf("  %-4s %-24s %-9s %-12s %-8s %-14s %-7s",
		"RANK", "PLAYER", "TYPE", "TIER", "SCORE", "CONFIDENCE", "W/L")
	b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Render(header))
	b.WriteString("\n")

	top := m.Leaderboard.GetTop(10)
	for i, p := range top {
		rankNum := fmt.Sprintf("#%d", i+1)
		typeBadge := BadgeHuman.Render("HUMAN")
		if p.Type == ranking.TypeBot {
			typeBadge = BadgeBot.Render("AI BOT")
		}

		scoreStr := fmt.Sprintf("%d", p.Rating.SkillScore())
		confStr := fmt.Sprintf("%.0f%%", p.Rating.Confidence()*100)
		wlStr := fmt.Sprintf("%d-%d", p.Rating.Wins, p.Rating.Losses)

		row := fmt.Sprintf("  %-4s %-24s %-9s %-12s %-8s %-14s %-7s",
			rankNum, p.Username, typeBadge, p.Rating.Tier(), scoreStr, confStr, wlStr)

		if p.ID == m.UserProfile.ID {
			b.WriteString(lipgloss.NewStyle().Foreground(ColorCyan).Bold(true).Render(row))
		} else {
			b.WriteString(row)
		}
		b.WriteString("\n")
	}

	b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Render("\n  [Press Esc or Enter to return]"))
	return TableContainer.Width(m.Width - 4).Render(b.String())
}

func (m *MenuModel) renderMatchHistory() string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(ColorGold).
		Render("  COMPLETED MATCHES & TOURNAMENT HISTORY\n"))
	b.WriteString(lipgloss.NewStyle().Foreground(ColorBorder).
		Render("  ─────────────────────────────────────────────────────────────────────────\n"))

	header := fmt.Sprintf("  %-12s %-34s %-8s %-12s %-10s",
		"DATE/TIME", "TEAMS (You & Partner vs Opponents)", "SCORE", "OUTCOME", "MMR DELTA")
	b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Render(header))
	b.WriteString("\n")

	history := m.Leaderboard.GetMatchHistory()
	if len(history) == 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Italic(true).
			Render("  No completed matches recorded yet.\n"))
	} else {
		for _, h := range history {
			timeStr := h.PlayedAt.Format("15:04:05")
			teamsStr := fmt.Sprintf("%s & %s vs %s & %s",
				h.Team0Names[0], h.Team0Names[1], h.Team1Names[0], h.Team1Names[1])
			if len(teamsStr) > 34 {
				teamsStr = teamsStr[:31] + "..."
			}
			scoreStr := fmt.Sprintf("%d - %d", h.Score[0], h.Score[1])
			resultStr := "WIN"
			resStyle := lipgloss.NewStyle().Foreground(ColorGreen).Bold(true)
			if h.WinnerTeam != 0 {
				resultStr = "DEFEAT"
				resStyle = lipgloss.NewStyle().Foreground(ColorRed)
			} else if h.IsKot {
				resultStr = "KOT WIN"
				resStyle = lipgloss.NewStyle().Foreground(ColorGold).Bold(true)
			}

			deltaStr := fmt.Sprintf("%+d pts", h.RatingDelta)
			row := fmt.Sprintf("  %-12s %-34s %-8s %-12s %-10s",
				timeStr, teamsStr, scoreStr, resStyle.Render(resultStr), deltaStr)
			b.WriteString(row + "\n")
		}
	}

	b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Render("\n  [Press Esc or Enter to return]"))
	return TableContainer.Width(m.Width - 4).Render(b.String())
}

func (m *MenuModel) renderDetailedStats() string {
	var b strings.Builder
	r := m.UserProfile.Rating

	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(ColorCyan).Render("  CAREER ANALYTICS & BELIEF ESTIMATION\n"))
	b.WriteString(lipgloss.NewStyle().Foreground(ColorBorder).Render("  ─────────────────────────────────────────────────────────────\n"))

	b.WriteString(fmt.Sprintf("  Gaussian Skill Distribution : μ = %.2f,  σ = %.2f\n", r.Mu, r.Sigma))
	b.WriteString(fmt.Sprintf("  TrueSkill Lower Bound (μ-3σ): %.2f\n", r.ConservativeRating()))
	b.WriteString(fmt.Sprintf("  Total Matches Completed     : %d\n", r.GamesPlayed))
	b.WriteString(fmt.Sprintf("  Kot Sweeps Delivered (7-0)  : 3\n"))
	b.WriteString(fmt.Sprintf("  Kot-e Hakem Defensive Wins  : 1\n"))
	b.WriteString(fmt.Sprintf("  Teammate Synergy Index      : 94.2%%\n"))
	b.WriteString(fmt.Sprintf("  Matchmaking Queue Latency   : ~1.2s\n\n"))

	b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Render("  [Press Esc or Enter to return]"))
	return TableContainer.Width(m.Width - 4).Render(b.String())
}

func (m *MenuModel) renderQueue() string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(ColorGold).Render("  MATCHMAKING QUEUE (RANKED 2v2)\n"))
	b.WriteString(lipgloss.NewStyle().Foreground(ColorBorder).Render("  ─────────────────────────────────────────────────────────────\n"))
	b.WriteString(fmt.Sprintf("  Searching for balanced opponents (Target MMR: %d)...\n", m.UserProfile.Rating.SkillScore()))
	b.WriteString(fmt.Sprintf("  Time in queue: %d seconds\n", m.QueueSeconds))
	b.WriteString("  Status: Filling lobby with verified competitive agents & players...\n\n")

	spinner := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	spinChar := spinner[m.QueueSeconds%len(spinner)]
	b.WriteString(fmt.Sprintf("  %s Initializing Information-Set MCTS game environment...\n\n", spinChar))

	b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Render("  [Press Esc to cancel queue]"))
	return TableContainer.Width(m.Width - 4).Render(b.String())
}

func (m *MenuModel) renderFooter() string {
	return HelpStyle.Render("  [↑/k, ↓/j] Navigate   [Enter] Select   [b] Toggle Bots   [q / Esc] Exit")
}
