package ai

import (
	"path/filepath"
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

func TestSelfPlayTrainerProducesReusablePolicy(t *testing.T) {
	policy := NewLinearPolicy()
	cfg := DefaultTrainConfig()
	cfg.Games = 8
	cfg.Workers = 2
	cfg.BatchSize = 4
	cfg.ProgressEvery = 4
	cfg.Seed = 42

	if err := TrainSelfPlay(policy, cfg, nil); err != nil {
		t.Fatalf("self-play training failed: %v", err)
	}

	nonZero := false
	for _, weight := range policy.PolicyWeights {
		if weight != 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		t.Fatal("training did not update policy weights")
	}

	path := filepath.Join(t.TempDir(), "policy.json")
	if err := SaveLinearPolicy(path, policy); err != nil {
		t.Fatalf("save policy: %v", err)
	}
	loaded, err := LoadLinearPolicy(path)
	if err != nil {
		t.Fatalf("load policy: %v", err)
	}
	if len(loaded.PolicyWeights) != FeatureVectorSize*52 {
		t.Fatalf("loaded policy has %d weights", len(loaded.PolicyWeights))
	}
}

func TestSelectPolicyMoveUsesHighestProbabilityLegalCard(t *testing.T) {
	hands := game.DealRandomHands()
	round := game.NewRound(game.Player0, card.Spades, hands)
	legal := round.LegalMoves(game.Player0)
	if len(legal) < 2 {
		t.Fatal("expected at least two opening legal moves")
	}
	policy := NewLinearPolicy()
	preferred := legal[1]
	// The preferred card is in the acting player's hand, so this active hand
	// feature gives its policy logit a deterministic advantage.
	policy.PolicyWeights[preferred.ID()*FeatureVectorSize+preferred.ID()] = 10

	chosen, err := SelectPolicyMove(policy, round, [2]int{})
	if err != nil {
		t.Fatalf("policy move: %v", err)
	}
	if chosen != preferred {
		t.Fatalf("expected %s, got %s", preferred, chosen)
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
