package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/masoud/hokmCLI/ranking"
)

func TestVisualLayoutDimensions(t *testing.T) {
	lb := ranking.NewLeaderboard()
	gm := NewGameModel(lb, true)

	// Test Trump Selection View
	trumpView := gm.View()
	lines := strings.Split(trumpView, "\n")
	for i, l := range lines {
		w := lipgloss.Width(l)
		if w > 115 {
			t.Errorf("Trump view line %d exceeds 115 cols: %d (line: %s)", i, w, l)
		}
	}

	// Declare Trump to move to Table View
	gm.Match.CurrentRound.DeclareTrump(gm.Match.CurrentRound.Hands[0][0].Suit)
	tableView := gm.View()

	tableLines := strings.Split(tableView, "\n")
	for i, l := range tableLines {
		w := lipgloss.Width(l)
		if w > 115 {
			t.Errorf("Table view line %d exceeds 115 cols: %d (line: %s)", i, w, l)
		}
	}
}

func TestGameViewFitsCompactAndWideTerminals(t *testing.T) {
	for _, viewport := range []struct{ width, height int }{
		{80, 24},
		{140, 40},
	} {
		lb := ranking.NewLeaderboard()
		gm := NewGameModel(lb, true)
		gm.Width, gm.Height = viewport.width, viewport.height
		gm.Match.CurrentRound.DeclareTrump(gm.Match.CurrentRound.Hands[0][0].Suit)

		for _, line := range strings.Split(gm.View(), "\n") {
			if got := lipgloss.Width(line); got > viewport.width {
				t.Fatalf("%dx%d viewport has a %d-column line", viewport.width, viewport.height, got)
			}
		}
	}
}
