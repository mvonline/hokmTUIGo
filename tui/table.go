package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/masoud/hokmCLI/ai"
	"github.com/masoud/hokmCLI/pkg/card"
	"github.com/masoud/hokmCLI/pkg/game"
	"github.com/masoud/hokmCLI/ranking"
)

// BotTickMsg triggers the AI engine for non-human turns.
type BotTickMsg struct{}

// TrickPauseDoneMsg is sent after all four cards have been visible briefly.
type TrickPauseDoneMsg struct{}

// TrumpDeclaredMsg indicates that trump selection has finished.
type TrumpDeclaredMsg struct {
	Trump card.Suit
}

// GameModel manages the active Hokm card table view.
type GameModel struct {
	Match            *game.Match
	AIEngine         *ai.ISMCTSEngine
	BotPolicy        ai.InferenceEngine
	Leaderboard      *ranking.Leaderboard
	UserSeat         game.PlayerID
	SelectedCard     int
	SelectedSuitIdx  int // 0: Spades, 1: Hearts, 2: Diamonds, 3: Clubs
	StatusMsg        string
	PlayerNames      [4]string
	IsBot            [4]bool
	MatchFinished    bool
	RoundFinished    bool
	ShowTrickHistory bool
	TrickPause       bool
	Width            int
	Height           int
}

func NewGameModel(lb *ranking.Leaderboard, matchWithBots bool) *GameModel {
	return NewGameModelWithPolicy(lb, matchWithBots, nil)
}

func NewGameModelWithPolicy(lb *ranking.Leaderboard, matchWithBots bool, policy ai.InferenceEngine) *GameModel {
	match := game.NewMatch(7)
	gm := &GameModel{
		Match:           match,
		AIEngine:        ai.NewISMCTSEngine(160, nil),
		BotPolicy:       policy,
		Leaderboard:     lb,
		UserSeat:        game.Player0,
		SelectedCard:    0,
		SelectedSuitIdx: 0,
		StatusMsg:       "New hand dealt. Waiting for Trump (Hokm) declaration...",
		PlayerNames: [4]string{
			"masoud (You)",
			"East (RL-Agent-v2)",
			"Partner (ISMCTS-Hard)",
			"West (CardCounter)",
		},
		IsBot:            [4]bool{false, true, true, true},
		ShowTrickHistory: true,
		Width:            110,
		Height:           32,
	}
	return gm
}

func (gm *GameModel) Init() tea.Cmd {
	// If Hakem is an AI bot during Trump Selection, schedule bot declaration
	if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection {
		if gm.Match.CurrentRound.Hakem != gm.UserSeat {
			return tea.Tick(time.Millisecond*900, func(t time.Time) tea.Msg {
				botHakem := gm.Match.CurrentRound.Hakem
				bestTrump := game.ChooseBestTrumpForHakem(gm.Match.CurrentRound.Hands[botHakem])
				return TrumpDeclaredMsg{Trump: bestTrump}
			})
		}
	} else if gm.Match.CurrentRound.CurrentTurn != gm.UserSeat {
		return tea.Tick(time.Millisecond*600, func(t time.Time) tea.Msg {
			return BotTickMsg{}
		})
	}
	return nil
}

func (gm *GameModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		gm.Width = msg.Width
		gm.Height = msg.Height
		return gm, nil

	case TrumpDeclaredMsg:
		gm.Match.CurrentRound.DeclareTrump(msg.Trump)
		gm.StatusMsg = fmt.Sprintf("👑 %s declared %s %s as HOKM! Remaining cards dealt.",
			gm.PlayerNames[gm.Match.CurrentRound.Hakem], msg.Trump.String(), msg.Trump.Name())

		// If leader is a bot, trigger next tick
		if gm.Match.CurrentRound.CurrentTurn != gm.UserSeat {
			return gm, tea.Tick(time.Millisecond*700, func(t time.Time) tea.Msg {
				return BotTickMsg{}
			})
		}
		return gm, nil

	case TrickPauseDoneMsg:
		gm.TrickPause = false
		if gm.MatchFinished || gm.RoundFinished {
			return gm, nil
		}
		if gm.Match.CurrentRound.CurrentTurn == gm.UserSeat {
			gm.StatusMsg = "Your turn — choose a card with ← / →, then press Enter."
			return gm, nil
		}
		gm.StatusMsg = fmt.Sprintf("%s is preparing the next trick...", gm.PlayerNames[gm.Match.CurrentRound.CurrentTurn])
		return gm, tea.Tick(time.Millisecond*600, func(time.Time) tea.Msg { return BotTickMsg{} })

	case tea.KeyMsg:
		switch msg.String() {
		case "h":
			// Toggle trick history view
			gm.ShowTrickHistory = !gm.ShowTrickHistory
			return gm, nil
		}

		// During the reveal, keep the winning trick on screen and prevent a
		// key press from starting the next play early.
		if gm.TrickPause {
			return gm, nil
		}

		switch msg.String() {

		case "1", "2", "3", "4":
			if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection && gm.Match.CurrentRound.Hakem == gm.UserSeat {
				suitMap := []card.Suit{card.Spades, card.Hearts, card.Diamonds, card.Clubs}
				idx := int(msg.Runes[0] - '1')
				if idx >= 0 && idx < 4 {
					gm.SelectedSuitIdx = idx
					return gm, func() tea.Msg {
						return TrumpDeclaredMsg{Trump: suitMap[idx]}
					}
				}
			}

		case "s", "S":
			if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection && gm.Match.CurrentRound.Hakem == gm.UserSeat {
				return gm, func() tea.Msg { return TrumpDeclaredMsg{Trump: card.Spades} }
			}
		case "r", "R":
			if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection && gm.Match.CurrentRound.Hakem == gm.UserSeat {
				return gm, func() tea.Msg { return TrumpDeclaredMsg{Trump: card.Hearts} }
			}
		case "d", "D":
			if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection && gm.Match.CurrentRound.Hakem == gm.UserSeat {
				return gm, func() tea.Msg { return TrumpDeclaredMsg{Trump: card.Diamonds} }
			}
		case "c", "C":
			if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection && gm.Match.CurrentRound.Hakem == gm.UserSeat {
				return gm, func() tea.Msg { return TrumpDeclaredMsg{Trump: card.Clubs} }
			}

		case "left":
			if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection {
				if gm.SelectedSuitIdx > 0 {
					gm.SelectedSuitIdx--
				}
			} else {
				if gm.SelectedCard > 0 {
					gm.SelectedCard--
				}
			}
			return gm, nil

		case "right":
			if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection {
				if gm.SelectedSuitIdx < 3 {
					gm.SelectedSuitIdx++
				}
			} else {
				hand := gm.Match.CurrentRound.Hands[gm.UserSeat]
				if gm.SelectedCard < len(hand)-1 {
					gm.SelectedCard++
				}
			}
			return gm, nil

		case "enter", " ":
			// Handling Trump Selection
			if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection && gm.Match.CurrentRound.Hakem == gm.UserSeat {
				suitMap := []card.Suit{card.Spades, card.Hearts, card.Diamonds, card.Clubs}
				chosenSuit := suitMap[gm.SelectedSuitIdx]
				return gm, func() tea.Msg {
					return TrumpDeclaredMsg{Trump: chosenSuit}
				}
			}

			// Handling Round Finished: Proceed to next round
			if gm.RoundFinished && !gm.MatchFinished {
				gm.RoundFinished = false
				gm.Match.FinishRound()
				gm.SelectedCard = 0
				gm.StatusMsg = "New hand dealt. Determining trump..."
				return gm, gm.Init()
			}

			// Handling Active Trick Play
			if gm.Match.CurrentRound.Phase == game.PhasePlayingTrick &&
				gm.Match.CurrentRound.CurrentTurn == gm.UserSeat &&
				!gm.MatchFinished {

				hand := gm.Match.CurrentRound.Hands[gm.UserSeat]
				if len(hand) == 0 || gm.SelectedCard >= len(hand) {
					return gm, nil
				}
				chosen := hand[gm.SelectedCard]
				legal := gm.Match.CurrentRound.LegalMoves(gm.UserSeat)
				if !card.Contains(legal, chosen) {
					leadStr := gm.Match.CurrentRound.Current.LeadSuit.String()
					gm.StatusMsg = fmt.Sprintf("⚠️ Illegal play! You must follow the lead suit: %s", leadStr)
					return gm, nil
				}

				// Human plays card
				completedBefore := len(gm.Match.CurrentRound.Tricks)
				_ = gm.Match.CurrentRound.PlayCard(gm.UserSeat, chosen)
				if gm.SelectedCard >= len(gm.Match.CurrentRound.Hands[gm.UserSeat]) && gm.SelectedCard > 0 {
					gm.SelectedCard--
				}
				gm.checkTrickOrRoundStatus()
				if len(gm.Match.CurrentRound.Tricks) > completedBefore {
					return gm, gm.beginTrickPause()
				}

				// If next turn is bot, schedule bot tick
				if !gm.MatchFinished && !gm.RoundFinished && gm.Match.CurrentRound.CurrentTurn != gm.UserSeat {
					return gm, tea.Tick(time.Millisecond*650, func(t time.Time) tea.Msg {
						return BotTickMsg{}
					})
				}
			}
			return gm, nil
		}

	case BotTickMsg:
		if gm.MatchFinished || gm.RoundFinished || gm.TrickPause {
			return gm, nil
		}
		if gm.Match.CurrentRound.Phase != game.PhasePlayingTrick {
			return gm, nil
		}

		currentTurn := gm.Match.CurrentRound.CurrentTurn
		if currentTurn != gm.UserSeat {
			chosen := card.Card{}
			if gm.BotPolicy != nil {
				var err error
				chosen, err = ai.SelectPolicyMove(gm.BotPolicy, gm.Match.CurrentRound, gm.Match.MatchScore)
				if err != nil {
					gm.StatusMsg = "Model inference failed; using MCTS fallback."
					chosen = gm.AIEngine.SelectMove(gm.Match.CurrentRound, gm.Match.MatchScore)
				}
			} else {
				chosen = gm.AIEngine.SelectMove(gm.Match.CurrentRound, gm.Match.MatchScore)
			}
			completedBefore := len(gm.Match.CurrentRound.Tricks)
			_ = gm.Match.CurrentRound.PlayCard(currentTurn, chosen)
			gm.StatusMsg = fmt.Sprintf("%s played %s", gm.PlayerNames[currentTurn], chosen.Styled())
			gm.checkTrickOrRoundStatus()
			if len(gm.Match.CurrentRound.Tricks) > completedBefore {
				return gm, gm.beginTrickPause()
			}

			if !gm.MatchFinished && !gm.RoundFinished && gm.Match.CurrentRound.CurrentTurn != gm.UserSeat {
				return gm, tea.Tick(time.Millisecond*600, func(t time.Time) tea.Msg {
					return BotTickMsg{}
				})
			}
		}
		return gm, nil
	}

	return gm, nil
}

func (gm *GameModel) beginTrickPause() tea.Cmd {
	gm.TrickPause = true
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return TrickPauseDoneMsg{} })
}

func (gm *GameModel) checkTrickOrRoundStatus() {
	if gm.Match.CurrentRound.IsComplete {
		gm.RoundFinished = true
		team := gm.Match.CurrentRound.WinnerTeam
		pts := gm.Match.CurrentRound.PointsAwarded

		if team == 0 {
			if gm.Match.CurrentRound.IsKot {
				gm.StatusMsg = fmt.Sprintf("🔥 KOT SWEEP! Your team won 7-0 without losing a trick! (+%d points). Press [Enter] for next hand.", pts)
			} else {
				gm.StatusMsg = fmt.Sprintf("🎉 Hand won by your team! (+%d point). Press [Enter] to continue.", pts)
			}
		} else {
			if gm.Match.CurrentRound.IsKot {
				gm.StatusMsg = fmt.Sprintf("💀 KOT DEFEAT! Opponents swept 7-0 (+%d points). Press [Enter] to continue.", pts)
			} else {
				gm.StatusMsg = fmt.Sprintf("💔 Hand won by opponents (+%d point). Press [Enter] to continue.", pts)
			}
		}

		// Check if entire match reached 7 points
		futureScore0 := gm.Match.MatchScore[0]
		futureScore1 := gm.Match.MatchScore[1]
		if team == 0 {
			futureScore0 += pts
		} else {
			futureScore1 += pts
		}

		if futureScore0 >= gm.Match.TargetScore || futureScore1 >= gm.Match.TargetScore {
			gm.MatchFinished = true
			winnerTeam := 0
			if futureScore1 >= gm.Match.TargetScore {
				winnerTeam = 1
			}
			gm.Leaderboard.RecordMatchResult(
				[2]string{"user_masoud", "bot_mcts_master"},
				[2]string{"bot_rl_v2", "bot_heuristic_v1"},
				winnerTeam,
			)
			if winnerTeam == 0 {
				gm.StatusMsg = "🏆 MATCH VICTORY! Your team won the match! TrueSkill rating updated (+32 pts)."
			} else {
				gm.StatusMsg = "💔 MATCH DEFEAT! Opponents won the match. TrueSkill rating updated (-26 pts)."
			}
		}
	}
}

func (gm *GameModel) View() string {
	viewportWidth, viewportHeight := gm.Width, gm.Height
	if viewportWidth <= 0 {
		viewportWidth = 110
	}
	if viewportHeight <= 0 {
		viewportHeight = 32
	}

	// Leave a small gutter around the table, but never render wider than the
	// terminal. Narrow or short terminals get a purpose-built compact board.
	targetWidth := viewportWidth - 4
	if targetWidth > 136 {
		targetWidth = 136
	}
	if targetWidth < 1 {
		targetWidth = 1
	}
	if targetWidth < 98 || viewportHeight < 25 {
		return gm.renderGameCanvas(gm.renderCompactBoard(targetWidth), viewportWidth, viewportHeight)
	}

	var b strings.Builder

	// Top Navigation & Match HUD
	b.WriteString(gm.renderTopHUD(targetWidth))
	b.WriteString("\n\n")

	// Phase 1: Trump Selection Stage ("تعیین حکم")
	if gm.Match.CurrentRound.Phase == game.PhaseTrumpSelection {
		b.WriteString(gm.renderTrumpSelectionStage(targetWidth))
		return gm.renderGameCanvas(b.String(), viewportWidth, viewportHeight)
	}

	// Phase 2: Active Trick Arena
	b.WriteString(gm.renderNorthPlayer())
	b.WriteString("\n")

	// Middle Row: West Opponent + Center Trick Carpet + Live Trick History + East Opponent
	b.WriteString(gm.renderMiddleRow(targetWidth))
	b.WriteString("\n\n")

	// Bottom Row: South (Human) Hand & Controls
	b.WriteString(gm.renderSouthHand())
	b.WriteString("\n")

	// Status line
	statusBox := lipgloss.NewStyle().
		Foreground(ColorCyan).
		Bold(true).
		PaddingLeft(2).
		Render("▶ " + gm.StatusMsg)
	b.WriteString(statusBox)
	b.WriteString("\n")

	if gm.RoundFinished || gm.MatchFinished {
		prompt := "  [Press Enter to proceed to next hand | Esc to return to Main Menu]"
		if gm.MatchFinished {
			prompt = "  [MATCH CONCLUDED! Press Esc to return to Main Menu & Leaderboard]"
		}
		b.WriteString(lipgloss.NewStyle().Foreground(ColorGold).Bold(true).Render(prompt))
		b.WriteString("\n")
	}

	return gm.renderGameCanvas(b.String(), viewportWidth, viewportHeight)
}

// renderGameCanvas centers the board without applying a terminal background.
func (gm *GameModel) renderGameCanvas(board string, width, height int) string {
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, board)
}

func (gm *GameModel) renderCompactBoard(width int) string {
	round := gm.Match.CurrentRound
	var b strings.Builder
	line := lipgloss.NewStyle().Foreground(ColorCyan).Bold(true)
	b.WriteString(line.Render("♠  HOKM  ♦"))
	b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Render(fmt.Sprintf("  Match %d–%d  •  Tricks %d–%d", gm.Match.MatchScore[0], gm.Match.MatchScore[1], round.TricksWon[0], round.TricksWon[1])))
	b.WriteString("\n\n")

	if round.Phase == game.PhaseTrumpSelection {
		b.WriteString(lipgloss.NewStyle().Foreground(ColorGold).Bold(true).Render("TRUMP SELECTION"))
		b.WriteString("\n")
		if round.Hakem == gm.UserSeat {
			cards := make([]string, 0, len(round.Hands[gm.UserSeat]))
			for _, c := range round.Hands[gm.UserSeat] {
				cards = append(cards, c.Styled())
			}
			b.WriteString("Your cards: " + strings.Join(cards, " ") + "\n\n")
			b.WriteString("[1] ♠ Spades   [2] ♥ Hearts\n[3] ♦ Diamonds [4] ♣ Clubs\n")
			b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Render("Use 1–4 or ←/→ then Enter"))
		} else {
			b.WriteString(fmt.Sprintf("%s is choosing Hokm…", gm.PlayerNames[round.Hakem]))
		}
		return b.String()
	}

	trick := round.Current
	if gm.TrickPause && len(round.Tricks) > 0 {
		trick = round.Tricks[len(round.Tricks)-1]
	}
	cardAt := func(player game.PlayerID) string {
		if trick != nil && trick.Cards[player] != nil {
			return trick.Cards[player].Styled()
		}
		return "—"
	}
	b.WriteString(fmt.Sprintf("N %s (%d)   W %s (%d)\n", gm.PlayerNames[game.Player2], len(round.Hands[game.Player2]), gm.PlayerNames[game.Player3], len(round.Hands[game.Player3])))
	b.WriteString(fmt.Sprintf("E %s (%d)   You (%d)\n\n", gm.PlayerNames[game.Player1], len(round.Hands[game.Player1]), len(round.Hands[gm.UserSeat])))
	b.WriteString(lipgloss.NewStyle().Foreground(ColorCyan).Bold(true).Render("CURRENT TRICK"))
	b.WriteString(fmt.Sprintf("   N %s  W %s  E %s  S %s\n", cardAt(game.Player2), cardAt(game.Player3), cardAt(game.Player1), cardAt(game.Player0)))
	if gm.TrickPause && trick != nil {
		b.WriteString(lipgloss.NewStyle().Foreground(ColorGold).Bold(true).Render(fmt.Sprintf("✦ %s wins this trick ✦", gm.PlayerNames[trick.Winner])))
		b.WriteString("\n")
	}
	b.WriteString("\n" + lipgloss.NewStyle().Foreground(ColorGold).Bold(true).Render("YOUR HAND") + "\n")
	for i, c := range round.Hands[gm.UserSeat] {
		value := c.Styled()
		if i == gm.SelectedCard {
			value = lipgloss.NewStyle().Foreground(ColorGold).Bold(true).Render("[" + c.String() + "]")
		}
		b.WriteString(value + " ")
		if (i+1)%7 == 0 {
			b.WriteString("\n")
		}
	}
	b.WriteString("\n" + lipgloss.NewStyle().Foreground(ColorMuted).Render("←/→ select  •  Enter play  •  Esc menu"))
	return b.String()
}

func indentLines(s string, indent int) string {
	pad := strings.Repeat(" ", indent)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if len(l) > 0 {
			lines[i] = pad + l
		}
	}
	return strings.Join(lines, "\n")
}

func (gm *GameModel) renderTopHUD(w int) string {
	round := gm.Match.CurrentRound

	trumpStr := "DECLARING..."
	if round.Phase != game.PhaseTrumpSelection {
		trumpStr = fmt.Sprintf("%s %s", round.Trump.String(), strings.ToUpper(round.Trump.Name()))
	}

	hakemName := gm.PlayerNames[round.Hakem]
	if round.Hakem == gm.UserSeat {
		hakemName = "👑 YOU (Player 0)"
	} else {
		hakemName = "👑 " + hakemName
	}

	hudWidth := 84
	if w >= 132 {
		hudWidth = 108
	}

	left := fmt.Sprintf(" ♠ RANKED 2v2 | HAKEM: %s | HOKM: %s", hakemName, trumpStr)
	right := fmt.Sprintf("TRICKS: [%d/7 - %d/7] | MATCH: [%d-%d] ",
		round.TricksWon[0], round.TricksWon[1], gm.Match.MatchScore[0], gm.Match.MatchScore[1])

	bar := lipgloss.NewStyle().
		Foreground(ColorCyan).
		Bold(true).
		Width(hudWidth).
		Render(fmt.Sprintf("%-54s %28s", left, right))

	return indentLines(bar, 2)
}

func (gm *GameModel) renderTrumpSelectionStage(w int) string {
	var b strings.Builder
	round := gm.Match.CurrentRound

	header := "👑 STAGE 1: TRUMP SELECTION (تعیین حکم)"
	sub := fmt.Sprintf("Hakem: %s", gm.PlayerNames[round.Hakem])

	banner := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(ColorGold).
		Foreground(ColorGold).
		Bold(true).
		Padding(1, 2).
		Width(78).
		Align(lipgloss.Center).
		Render(fmt.Sprintf("%s\n%s", header, sub))

	b.WriteString(indentLines(banner, 2))
	b.WriteString("\n\n")

	if round.Hakem == gm.UserSeat {
		b.WriteString("  " + lipgloss.NewStyle().Foreground(ColorTextLight).Bold(true).
			Render("Your initial 5 cards dealt for Trump evaluation:") + "\n\n")

		// Show 5 dealt cards with spacing
		first5 := round.Hands[gm.UserSeat]
		var cardBoxes []string
		for i, c := range first5 {
			if i > 0 {
				cardBoxes = append(cardBoxes, " ")
			}
			cardBoxes = append(cardBoxes, c.RenderCardBox(false, true))
		}
		cardsRow := lipgloss.JoinHorizontal(lipgloss.Top, cardBoxes...)
		b.WriteString(indentLines(cardsRow, 2))
		b.WriteString("\n\n")

		b.WriteString("  " + lipgloss.NewStyle().Foreground(ColorGold).Bold(true).
			Render("SELECT THE HOKM (Use ← / → or hotkeys 1-4, then press ENTER):") + "\n\n")

		suits := []struct {
			name string
			icon string
			col  lipgloss.TerminalColor
			key  string
		}{
			{"SPADES", "♠", lipgloss.Color("#48CAE4"), "[1 / S]"},
			{"HEARTS", "♥", lipgloss.Color("#FF4D6D"), "[2 / H]"},
			{"DIAMONDS", "♦", lipgloss.Color("#FF4D6D"), "[3 / D]"},
			{"CLUBS", "♣", lipgloss.Color("#52B788"), "[4 / C]"},
		}

		var suitBoxes []string
		for i, s := range suits {
			isSelected := (i == gm.SelectedSuitIdx)
			content := fmt.Sprintf("%s\n%s %s", s.key, s.icon, s.name)
			if i > 0 {
				suitBoxes = append(suitBoxes, "  ")
			}
			if isSelected {
				suitBoxes = append(suitBoxes, SuitSelectBoxActive.Foreground(s.col).Render(content))
			} else {
				suitBoxes = append(suitBoxes, SuitSelectBox.Foreground(s.col).Render(content))
			}
		}

		suitsRow := lipgloss.JoinHorizontal(lipgloss.Top, suitBoxes...)
		b.WriteString(indentLines(suitsRow, 2))
		b.WriteString("\n\n")
		b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Italic(true).
			Render("  Note: Remaining 8 cards will be dealt immediately after Hokm declaration."))
	} else {
		botName := gm.PlayerNames[round.Hakem]
		b.WriteString(lipgloss.NewStyle().Foreground(ColorCyan).Bold(true).
			Render(fmt.Sprintf("  ⏳ %s is analyzing their 5 cards and deciding the Hokm...\n", botName)))
		b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).
			Render("  Please wait while the AI agent computes optimal suit distribution."))
	}

	return b.String()
}

func (gm *GameModel) renderNorthPlayer() string {
	round := gm.Match.CurrentRound
	name := "Partner (ISMCTS)"
	cardsRemaining := len(round.Hands[game.Player2])

	status := "Waiting..."
	if round.CurrentTurn == game.Player2 {
		status = "⏳ THINKING..."
	}

	content := fmt.Sprintf(" NORTH: %s  •  Cards: %d  •  Status: %s ", name, cardsRemaining, status)
	northBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Foreground(ColorCyan).
		Bold(true).
		Padding(0, 1).
		Align(lipgloss.Center).
		Width(52).
		Render(content)

	return indentLines(northBox, 16)
}

func (gm *GameModel) renderMiddleRow(w int) string {
	round := gm.Match.CurrentRound
	westName := "CardCounter"
	westCards := len(round.Hands[game.Player3])
	westStatus := "Waiting"
	if round.CurrentTurn == game.Player3 {
		westStatus = "Thinking ⏳"
	}
	westContent := fmt.Sprintf(" WEST (Opp)\n %s\n Cards: %d\n %s", westName, westCards, westStatus)
	westBox := SeatBoxStyle.Width(15).Height(7).Foreground(ColorMuted).Render(westContent)

	trick := round.Current
	if gm.TrickPause && len(round.Tricks) > 0 {
		trick = round.Tricks[len(round.Tricks)-1]
	}
	northCard, westCard, eastCard, southCard := " [ - ] ", " [ - ] ", " [ - ] ", " [ - ] "
	if trick != nil {
		if trick.Cards[game.Player2] != nil {
			northCard = fmt.Sprintf("[%s]", trick.Cards[game.Player2].Styled())
		}
		if trick.Cards[game.Player3] != nil {
			westCard = fmt.Sprintf("[%s]", trick.Cards[game.Player3].Styled())
		}
		if trick.Cards[game.Player1] != nil {
			eastCard = fmt.Sprintf("[%s]", trick.Cards[game.Player1].Styled())
		}
		if trick.Cards[game.Player0] != nil {
			southCard = fmt.Sprintf("[%s]", trick.Cards[game.Player0].Styled())
		}
	}

	winnerPrompt := ""
	if trick != nil && trick.LeadSuit != nil {
		winnerPrompt = fmt.Sprintf("Winning: %s with %s", gm.PlayerNames[trick.Winner], trick.WinningCard.Styled())
		if gm.TrickPause {
			winnerPrompt = lipgloss.NewStyle().Foreground(ColorGold).Bold(true).Render(fmt.Sprintf("✦ %s wins this trick ✦", gm.PlayerNames[trick.Winner]))
		}
	}
	carpetContent := fmt.Sprintf("               North: %s\n\n    West: %s           East: %s\n\n               South: %s\n          %s", northCard, westCard, eastCard, southCard, winnerPrompt)
	feltBox := TableFeltStyle.Width(48).Height(7).Render(carpetContent)

	eastName := "RL-Agent-v2"
	eastCards := len(round.Hands[game.Player1])
	eastStatus := "Waiting"
	if round.CurrentTurn == game.Player1 {
		eastStatus = "Thinking ⏳"
	}
	eastContent := fmt.Sprintf(" EAST (Opp)\n %s\n Cards: %d\n %s", eastName, eastCards, eastStatus)
	eastBox := SeatBoxStyle.Width(15).Height(7).Foreground(ColorMuted).Render(eastContent)

	tableRow := lipgloss.JoinHorizontal(lipgloss.Top, westBox, " ", feltBox, " ", eastBox)

	if w >= 118 {
		historyBox := gm.renderLiveTrickHistory(26)
		tableRow = lipgloss.JoinHorizontal(lipgloss.Top, tableRow, "  ", historyBox)
	}

	return indentLines(tableRow, 2)
}

func (gm *GameModel) renderLiveTrickHistory(boxWidth int) string {
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(ColorGold).Render("TRICK HISTORY\n"))
	b.WriteString(lipgloss.NewStyle().Foreground(ColorBorder).Render("──────────────────────\n"))

	tricks := gm.Match.CurrentRound.Tricks
	if len(tricks) == 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(ColorMuted).Italic(true).
			Render("No tricks yet.\n\n[Trumps left: 13]"))
		return HistoryBoxStyle.Width(boxWidth).Height(7).Render(b.String())
	}

	start := 0
	if len(tricks) > 4 {
		start = len(tricks) - 4
	}

	for i := start; i < len(tricks); i++ {
		t := tricks[i]
		winnerShort := "You"
		if t.Winner == game.Player1 {
			winnerShort = "East"
		} else if t.Winner == game.Player2 {
			winnerShort = "Partner"
		} else if t.Winner == game.Player3 {
			winnerShort = "West"
		}

		line := fmt.Sprintf("#%d: %-7s with %s\n", i+1, winnerShort, t.WinningCard.Styled())
		b.WriteString(line)
	}

	trumpsPlayed := 0
	for _, t := range tricks {
		for _, c := range t.Cards {
			if c != nil && c.Suit == gm.Match.CurrentRound.Trump {
				trumpsPlayed++
			}
		}
	}
	b.WriteString(fmt.Sprintf("\nTrumps Left: %d/13", 13-trumpsPlayed))

	return HistoryBoxStyle.Width(boxWidth).Height(7).Render(b.String())
}

func (gm *GameModel) renderCompactHistoryBar(boxWidth int) string {
	tricks := gm.Match.CurrentRound.Tricks
	trumpsPlayed := 0
	for _, t := range tricks {
		for _, c := range t.Cards {
			if c != nil && c.Suit == gm.Match.CurrentRound.Trump {
				trumpsPlayed++
			}
		}
	}

	historySummary := "No completed tricks yet."
	if len(tricks) > 0 {
		last := tricks[len(tricks)-1]
		winnerShort := "You"
		if last.Winner == game.Player1 {
			winnerShort = "East"
		} else if last.Winner == game.Player2 {
			winnerShort = "Partner"
		} else if last.Winner == game.Player3 {
			winnerShort = "West"
		}
		historySummary = fmt.Sprintf("Last: Trick #%d won by %s with %s",
			len(tricks), winnerShort, last.WinningCard.Styled())
	}

	line := fmt.Sprintf(" 📜 %-50s │ Trumps Left: %d/13 ", historySummary, 13-trumpsPlayed)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Foreground(ColorCyan).
		Width(boxWidth).
		Render(line)
}

func (gm *GameModel) renderSouthHand() string {
	var b strings.Builder
	round := gm.Match.CurrentRound

	isYourTurn := (round.CurrentTurn == gm.UserSeat)
	turnHeader := "YOUR HAND (Waiting for other players...)"
	if isYourTurn {
		turnHeader = "YOUR TURN TO PLAY! [Use ← / → to select, ENTER to play card]"
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(ColorGold)
	if !isYourTurn {
		headerStyle = headerStyle.Foreground(ColorMuted)
	}
	b.WriteString("  " + headerStyle.Render(turnHeader) + "\n\n")

	hand := round.Hands[gm.UserSeat]
	legal := round.LegalMoves(gm.UserSeat)

	var cardBoxes []string
	var selectPointers []string

	for i, c := range hand {
		isSelected := (i == gm.SelectedCard)
		isLegal := card.Contains(legal, c)

		pointer := "      "
		if isSelected {
			pointer = "▲ SEL "
		}
		ptrStyle := lipgloss.NewStyle().Width(6).Align(lipgloss.Center)
		if isSelected {
			ptrStyle = ptrStyle.Foreground(ColorGold).Bold(true)
		}
		selectPointers = append(selectPointers, ptrStyle.Render(pointer))
		cardBoxes = append(cardBoxes, c.RenderHandCard(isSelected, isLegal))
	}

	pointersRow := lipgloss.JoinHorizontal(lipgloss.Top, selectPointers...)
	cardsRow := lipgloss.JoinHorizontal(lipgloss.Top, cardBoxes...)

	b.WriteString(indentLines(pointersRow, 2) + "\n")
	b.WriteString(indentLines(cardsRow, 2) + "\n")

	if gm.Width < 132 {
		b.WriteString("\n" + indentLines(gm.renderCompactHistoryBar(78), 2) + "\n")
	}

	return b.String()
}
