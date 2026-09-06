package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/masoud/hokmCLI/ai"
	"github.com/masoud/hokmCLI/pkg/game"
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
	ViewNameSetup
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
	NameInput     string
	NameError     string
	Renaming      bool
	ProfilePath   string
	BotPolicy     ai.InferenceEngine
}

func NewMenuModel(lb *ranking.Leaderboard, userProfile *ranking.PlayerProfile) *MenuModel {
	if lb == nil {
		lb = ranking.NewLeaderboard()
	}
	m := &MenuModel{
		State:  ViewMenu,
		Cursor: 0,
		MenuItems: []string{
			"Find Match (Ranked 2v2)",
			"Play vs AI Bots (Practice)",
			"Global Leaderboard",
			"Completed Matches & History",
			"My Career Stats",
			"Rename Profile",
			"Match with Bots: [ON]",
			"Quit Game",
		},
		Leaderboard:   lb,
		UserProfile:   userProfile,
		MatchWithBots: true,
		QueueSeconds:  0,
		Width:         105,
		Height:        30,
		ProfilePath:   defaultProfilePath(),
	}
	if userProfile == nil {
		m.State = ViewNameSetup
	} else {
		lb.SetPlayerPresence(userProfile.ID, true, false)
	}
	return m
}

func (m *MenuModel) Init() tea.Cmd {
	return nil
}

// SetBotPolicy configures trained-model inference for newly started bot games.
func (m *MenuModel) SetBotPolicy(policy ai.InferenceEngine) {
	m.BotPolicy = policy
}

func (m *MenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.State == ViewNameSetup {
		return m.updateNameSetup(msg)
	}

	// If currently inside an active card table game, delegate to GameModel
	if m.State == ViewGame && m.Game != nil {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			if msg.String() == "esc" || msg.String() == "q" || msg.String() == "ctrl+c" {
				m.Leaderboard.SetPlayerPresence(m.UserProfile.ID, true, false)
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
				m.Leaderboard.SetPlayerPresence(m.UserProfile.ID, true, true)
				m.Game = NewGameModelWithPolicy(m.Leaderboard, m.MatchWithBots, m.BotPolicy)
				m.Game.PlayerNames[game.Player0] = m.UserProfile.Username + " (You)"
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
				m.Leaderboard.SetPlayerPresence(m.UserProfile.ID, false, false)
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
					m.Leaderboard.SetPlayerPresence(m.UserProfile.ID, true, true)
					m.Game = NewGameModelWithPolicy(m.Leaderboard, true, m.BotPolicy)
					m.Game.PlayerNames[game.Player0] = m.UserProfile.Username + " (You)"
					return m, m.Game.Init()
				case 2: // Global Leaderboard
					m.State = ViewLeaderboard
				case 3: // Completed Matches
					m.State = ViewMatchHistory
				case 4: // My Stats
					m.State = ViewStats
				case 5: // Rename profile
					m.State = ViewNameSetup
					m.Renaming = true
					m.NameInput = m.UserProfile.Username
					m.NameError = ""
				case 6: // Toggle bots
					m.MatchWithBots = !m.MatchWithBots
					if m.MatchWithBots {
						m.MenuItems[5] = "Match with Bots: [ON]"
					} else {
						m.MenuItems[5] = "Match with Bots: [OFF]"
					}
				case 7: // Quit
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
	if m.State == ViewNameSetup {
		return m.renderNameSetup()
	}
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
		b.WriteString("\n\n")
		b.WriteString(m.renderArenaActivity())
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

func (m *MenuModel) updateNameSetup(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width, m.Height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			if m.Renaming {
				m.State = ViewMenu
			}
			return m, nil
		case "backspace":
			runes := []rune(m.NameInput)
			if len(runes) > 0 {
				m.NameInput = string(runes[:len(runes)-1])
			}
		case "ctrl+u":
			m.NameInput = ""
		case "enter":
			nickname := strings.TrimSpace(m.NameInput)
			if n := len([]rune(nickname)); n < 3 || n > 24 {
				m.NameError = "Nickname must be 3–24 characters."
				return m, nil
			}
			if err := saveLocalNickname(m.ProfilePath, nickname); err != nil {
				m.NameError = "Could not save nickname: " + err.Error()
				return m, nil
			}
			m.UserProfile = m.Leaderboard.RegisterOrGetPlayer("user_masoud", nickname, ranking.TypeHuman)
			m.UserProfile = m.Leaderboard.RenamePlayer(m.UserProfile.ID, nickname)
			m.Leaderboard.SetPlayerPresence(m.UserProfile.ID, true, false)
			m.State, m.Renaming, m.NameError = ViewMenu, false, ""
		case "ctrl+c", "q":
			if !m.Renaming {
				return m, tea.Quit
			}
		default:
			if len(msg.Runes) > 0 {
				candidate := m.NameInput + string(msg.Runes)
				if len([]rune(candidate)) <= 24 {
					m.NameInput = candidate
				}
			}
		}
	}
	return m, nil
}

func (m *MenuModel) renderNameSetup() string {
	title := "WELCOME TO HOKM CLI"
	help := "Choose a nickname for the leaderboard. You can rename it later from the home menu."
	if m.Renaming {
		title = "RENAME PROFILE"
		help = "Enter saves your new nickname. Esc cancels."
	}
	input := m.NameInput + "▏"
	if m.NameInput == "" {
		input = "type your nickname…▏"
	}
	content := lipgloss.NewStyle().Bold(true).Foreground(ColorCyan).Render(title) + "\n\n" +
		lipgloss.NewStyle().Foreground(ColorMuted).Render(help) + "\n\n" +
		lipgloss.NewStyle().Foreground(ColorTextLight).Bold(true).Render("Nickname: "+input) + "\n\n" +
		lipgloss.NewStyle().Foreground(ColorMuted).Render("[Enter] Save   [Backspace] Delete")
	if m.NameError != "" {
		content += "\n\n" + lipgloss.NewStyle().Foreground(ColorRed).Render(m.NameError)
	}
	width := m.Width - 4
	if width < 50 {
		width = 50
	}
	box := TableContainer.Width(width).Padding(1, 2).Render(content)
	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box)
}

func (m *MenuModel) renderArenaActivity() string {
	activity := m.Leaderboard.Activity()
	top := m.Leaderboard.GetTop(3)
	rows := []string{
		lipgloss.NewStyle().Bold(true).Foreground(ColorCyan).Render("  LIVE ARENA"),
		fmt.Sprintf("  %s online    %s in matches    %d ranked players",
			lipgloss.NewStyle().Bold(true).Foreground(ColorGreen).Render(fmt.Sprintf("● %d", activity.Online)),
			lipgloss.NewStyle().Bold(true).Foreground(ColorGold).Render(fmt.Sprintf("♠ %d", activity.Playing)),
			activity.Leaderboard,
		),
		"",
		lipgloss.NewStyle().Foreground(ColorMuted).Render("  TOP OF THE LEADERBOARD"),
	}
	for i, player := range top {
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(6).Align(lipgloss.Left).Render(fmt.Sprintf("  #%d", i+1)),
			lipgloss.NewStyle().Width(26).Align(lipgloss.Left).Render(player.Username),
			lipgloss.NewStyle().Foreground(ColorGold).Render(fmt.Sprintf("%d", player.Rating.SkillScore())),
		)
		rows = append(rows, row)
	}
	rows = append(rows, lipgloss.NewStyle().Foreground(ColorMuted).Render("  Session activity is tracked by this server."))
	return TableContainer.Width(m.Width - 4).Align(lipgloss.Left).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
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
	rows := []string{
		lipgloss.NewStyle().Bold(true).Foreground(ColorGold).
			Render("  GLOBAL 2v2 LEADERBOARD (HUMAN & AI BENCHMARKS)"),
		lipgloss.NewStyle().Foreground(ColorBorder).
			Render("  ─────────────────────────────────────────────────────────────────────────"),
		lipgloss.NewStyle().Foreground(ColorMuted).
			Render("  RANK  PLAYER                    TYPE       TIER         SCORE    CONFIDENCE  W/L"),
	}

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

		// Join each visual column instead of fmt width-padding colored strings;
		// ANSI escape codes in badges otherwise distort terminal alignment.
		row := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(6).Align(lipgloss.Left).Render("  "+rankNum),
			lipgloss.NewStyle().Width(26).Align(lipgloss.Left).Render(p.Username),
			lipgloss.NewStyle().Width(11).Align(lipgloss.Left).Render(typeBadge),
			lipgloss.NewStyle().Width(13).Align(lipgloss.Left).Render(p.Rating.Tier()),
			lipgloss.NewStyle().Width(9).Align(lipgloss.Left).Render(scoreStr),
			lipgloss.NewStyle().Width(14).Align(lipgloss.Left).Render(confStr),
			lipgloss.NewStyle().Width(7).Align(lipgloss.Left).Render(wlStr),
		)

		if p.ID == m.UserProfile.ID {
			rows = append(rows, lipgloss.NewStyle().Foreground(ColorCyan).Bold(true).Render(row))
		} else {
			rows = append(rows, row)
		}
	}

	rows = append(rows, "", lipgloss.NewStyle().Foreground(ColorMuted).Render("  [Press Esc or Enter to return]"))
	content := lipgloss.JoinVertical(lipgloss.Left, rows...)
	return TableContainer.Width(m.Width - 4).Align(lipgloss.Left).Render(content)
}

func (m *MenuModel) renderMatchHistory() string {
	column := func(width int, value string) string {
		return lipgloss.NewStyle().Width(width).Align(lipgloss.Left).Render(value)
	}
	rows := []string{
		lipgloss.NewStyle().Bold(true).Foreground(ColorGold).
			Render("  COMPLETED MATCHES & TOURNAMENT HISTORY"),
		lipgloss.NewStyle().Foreground(ColorBorder).
			Render("  ─────────────────────────────────────────────────────────────────────────"),
		lipgloss.JoinHorizontal(lipgloss.Top,
			column(14, "  DATE/TIME"),
			column(36, "TEAMS (You & Partner vs Opponents)"),
			column(10, "SCORE"),
			column(12, "OUTCOME"),
			column(10, "MMR DELTA"),
		),
	}

	history := m.Leaderboard.GetMatchHistory()
	if len(history) == 0 {
		rows = append(rows, lipgloss.NewStyle().Foreground(ColorMuted).Italic(true).
			Render("  No completed matches recorded yet."))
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
			rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top,
				column(14, "  "+timeStr),
				column(36, teamsStr),
				column(10, scoreStr),
				column(12, resStyle.Render(resultStr)),
				column(10, deltaStr),
			))
		}
	}

	rows = append(rows, "", lipgloss.NewStyle().Foreground(ColorMuted).Render("  [Press Esc or Enter to return]"))
	return TableContainer.Width(m.Width - 4).Align(lipgloss.Left).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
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
