package ai

import (
	"testing"

	"github.com/masoud/hokmCLI/pkg/card"
	"github.com/masoud/hokmCLI/pkg/game"
)

func TestBeliefStateFeatureEncoding(t *testing.T) {
	hands := game.DealRandomHands()
	round := game.NewRound(game.Player0, card.Spades, hands)
	matchScore := [2]int{2, 1}

	bs := NewBeliefState(game.Player0, round, matchScore)
	if len(bs.MyHand) != 13 {
		t.Fatalf("Expected 13 cards in hand, got %d", len(bs.MyHand))
	}

	features := bs.EncodeFeatures()
	if len(features) != FeatureVectorSize {
		t.Fatalf("Expected %d features, got %d", FeatureVectorSize, len(features))
	}

	// Score features check
	if features[334] != float32(2.0)/7.0 {
		t.Errorf("Expected match score team0 feature 2/7, got %f", features[334])
	}
}

func TestDeterminizerVoidConstraint(t *testing.T) {
	hands := game.DealRandomHands()
	round := game.NewRound(game.Player0, card.Spades, hands)
	bs := NewBeliefState(game.Player1, round, [2]int{0, 0})

	// Artificially mark Player 3 as void in Hearts
	bs.VoidSuits[game.Player3][card.Hearts] = true

	det := NewDeterminizer()
	sampledHands, err := det.Determinize(bs, round)
	if err != nil {
		t.Fatalf("Determinizer error: %v", err)
	}

	for _, c := range sampledHands[game.Player3] {
		if c.Suit == card.Hearts {
			t.Errorf("Determinizer assigned void suit Hearts to Player 3: %s", c.String())
		}
	}
}

func TestISMCTSDecisionMaking(t *testing.T) {
	hands := game.DealRandomHands()
	round := game.NewRound(game.Player0, card.Spades, hands)
	engine := NewISMCTSEngine(50, nil)

	move := engine.SelectMove(round, [2]int{0, 0})
	legal := round.LegalMoves(round.CurrentTurn)

	if !card.Contains(legal, move) {
		t.Fatalf("Engine chose illegal move %s; legal moves: %v", move.String(), legal)
	}
}
