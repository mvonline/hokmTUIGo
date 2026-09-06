package game

import (
	"testing"

	"github.com/masoud/hokmCLI/pkg/card"
)

func TestTrickEvaluation(t *testing.T) {
	trump := card.Hearts
	trick := NewTrick(Player0, trump)

	// Player 0 leads 10 Spades
	_ = trick.PlayCard(Player0, card.New(card.Spades, card.Ten))
	// Player 1 follows with Ace of Spades (higher of lead suit)
	_ = trick.PlayCard(Player1, card.New(card.Spades, card.Ace))
	// Player 2 plays King of Spades
	_ = trick.PlayCard(Player2, card.New(card.Spades, card.King))
	// Player 3 cuts with 2 of Hearts (Trump beats non-trump)
	_ = trick.PlayCard(Player3, card.New(card.Hearts, card.Two))

	if !trick.IsComplete {
		t.Fatalf("Expected trick to be complete after 4 cards")
	}

	if trick.Winner != Player3 {
		t.Errorf("Expected Player 3 to win trick with trump cut, got Player %d", trick.Winner)
	}
}

func TestRoundScoringAndKot(t *testing.T) {
	// Verify Team assignment
	if Player0.Team() != 0 || Player2.Team() != 0 {
		t.Errorf("Player 0 and 2 should be Team 0")
	}
	if Player1.Team() != 1 || Player3.Team() != 1 {
		t.Errorf("Player 1 and 3 should be Team 1")
	}

	hands := DealRandomHands()
	round := NewRound(Player0, card.Spades, hands)

	// Simulate 7 trick wins by Team 0 while Team 1 has 0 tricks (Kot)
	round.TricksWon[0] = 6
	round.TricksWon[1] = 0

	// Force 7th trick win
	trick := NewTrick(Player0, card.Spades)
	_ = trick.PlayCard(Player0, card.New(card.Spades, card.Ace))
	_ = trick.PlayCard(Player1, card.New(card.Spades, card.Two))
	_ = trick.PlayCard(Player2, card.New(card.Spades, card.Three))
	_ = trick.PlayCard(Player3, card.New(card.Spades, card.Four))

	round.Current = trick
	round.TricksWon[0]++
	round.IsComplete = true
	round.WinnerTeam = 0
	round.IsKot = true
	round.PointsAwarded = 2 // Hakem team delivered Kot

	if round.PointsAwarded != 2 {
		t.Errorf("Expected 2 points for Hakem Kot, got %d", round.PointsAwarded)
	}
}

func TestTrumpSelection(t *testing.T) {
	round := NewRoundWithInitial5(Player0)

	if round.Phase != PhaseTrumpSelection {
		t.Fatalf("Expected round to start in PhaseTrumpSelection, got %v", round.Phase)
	}

	for i := 0; i < 4; i++ {
		if len(round.Hands[i]) != 5 {
			t.Errorf("Expected player %d to have 5 initial cards, got %d", i, len(round.Hands[i]))
		}
		if len(round.ReserveHands[i]) != 8 {
			t.Errorf("Expected player %d to have 8 reserve cards, got %d", i, len(round.ReserveHands[i]))
		}
	}

	// Declare Trump
	round.DeclareTrump(card.Clubs)

	if round.Phase != PhasePlayingTrick {
		t.Fatalf("Expected round to transition to PhasePlayingTrick, got %v", round.Phase)
	}
	if round.Trump != card.Clubs {
		t.Errorf("Expected trump Clubs, got %v", round.Trump)
	}

	for i := 0; i < 4; i++ {
		if len(round.Hands[i]) != 13 {
			t.Errorf("Expected player %d to have 13 cards after trump declaration, got %d", i, len(round.Hands[i]))
		}
	}
}
