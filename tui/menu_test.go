package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/masoud/hokmCLI/ranking"
)

func TestMenuNavigationAndRendering(t *testing.T) {
	lb := ranking.NewLeaderboard()
	user := lb.RegisterOrGetPlayer("user_test", "TestPlayer", ranking.TypeHuman)
	menu := NewMenuModel(lb, user)

	viewStr := menu.View()
	if !strings.Contains(viewStr, "HOKM CLI") {
		t.Errorf("View missing title banner")
	}
	if !strings.Contains(viewStr, "Find Match") {
		t.Errorf("View missing menu items")
	}
	if !strings.Contains(viewStr, "Confidence Meter") {
		t.Errorf("View missing confidence meter")
	}

	// Test cursor movement down
	_, _ = menu.Update(tea.KeyMsg{Type: tea.KeyDown})
	if menu.Cursor != 1 {
		t.Errorf("Expected cursor at index 1 after Down key, got %d", menu.Cursor)
	}

	// Test toggle bots with 'b'
	_, _ = menu.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	if menu.MatchWithBots != false {
		t.Errorf("Expected MatchWithBots to toggle to false")
	}

	// Switch to Leaderboard view
	menu.State = ViewLeaderboard
	leaderboardView := menu.View()
	if !strings.Contains(leaderboardView, "GLOBAL 2v2 LEADERBOARD") {
		t.Errorf("Leaderboard view missing title")
	}
	if !strings.Contains(leaderboardView, "RL-Agent-v2") {
		t.Errorf("Leaderboard view missing baseline AI bot")
	}

	// Switch to Match History view
	menu.State = ViewMatchHistory
	historyView := menu.View()
	if !strings.Contains(historyView, "COMPLETED MATCHES") {
		t.Errorf("Match history view missing title")
	}
	if !strings.Contains(historyView, "WIN") && !strings.Contains(historyView, "DEFEAT") {
		t.Errorf("Match history view missing match outcomes")
	}
}

func TestGameTableTrumpSelectionStage(t *testing.T) {
	lb := ranking.NewLeaderboard()
	gameModel := NewGameModel(lb, true)

	// In initial state, game starts in Trump Selection
	view := gameModel.View()
	if !strings.Contains(view, "STAGE 1: TRUMP SELECTION") {
		t.Errorf("Expected Game table to start in Trump Selection stage, got view:\n%s", view)
	}

	// Select Spades by pressing 1
	_, cmd := gameModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	if cmd == nil {
		t.Fatalf("Expected tea.Cmd to emit TrumpDeclaredMsg")
	}
	msg := cmd()
	_, _ = gameModel.Update(msg)

	// Now phase should be playing trick
	postView := gameModel.View()
	if !strings.Contains(postView, "HOKM: ♠ SPADES") {
		t.Errorf("Expected trump to be declared as Spades in game view")
	}
}
