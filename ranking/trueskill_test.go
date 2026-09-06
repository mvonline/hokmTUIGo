package ranking

import (
	"testing"
)

func TestTrueSkill2v2Update(t *testing.T) {
	p0 := NewRating()
	p2 := NewRating()
	p1 := NewRating()
	p3 := NewRating()

	team0 := Team{&p0, &p2}
	team1 := Team{&p1, &p3}

	initialMu := p0.Mu
	initialSigma := p0.Sigma

	// Team 0 beats Team 1
	result := Update2v2Match(team0, team1, 0)

	// Winners should gain mean skill
	if result.WinnerUpdates[0].Mu <= initialMu {
		t.Errorf("Expected winner Mu to increase, got %f <= %f", result.WinnerUpdates[0].Mu, initialMu)
	}

	// Losers should lose mean skill
	if result.LoserUpdates[0].Mu >= initialMu {
		t.Errorf("Expected loser Mu to decrease, got %f >= %f", result.LoserUpdates[0].Mu, initialMu)
	}

	// Uncertainty (Sigma) should decrease for both teams as more info is observed
	if result.WinnerUpdates[0].Sigma >= initialSigma {
		t.Errorf("Expected winner Sigma to decrease, got %f >= %f", result.WinnerUpdates[0].Sigma, initialSigma)
	}
	if result.LoserUpdates[0].Sigma >= initialSigma {
		t.Errorf("Expected loser Sigma to decrease, got %f >= %f", result.LoserUpdates[0].Sigma, initialSigma)
	}

	// Games played should increment
	if result.WinnerUpdates[0].GamesPlayed != 1 || result.WinnerUpdates[0].Wins != 1 {
		t.Errorf("Expected winner record 1W-0L, got %dW-%dL", result.WinnerUpdates[0].Wins, result.WinnerUpdates[0].Losses)
	}
	if result.LoserUpdates[0].GamesPlayed != 1 || result.LoserUpdates[0].Losses != 1 {
		t.Errorf("Expected loser record 0W-1L, got %dW-%dL", result.LoserUpdates[0].Wins, result.LoserUpdates[0].Losses)
	}
}

func TestLeaderboardAndTiers(t *testing.T) {
	lb := NewLeaderboard()

	human := lb.RegisterOrGetPlayer("user_test", "TestHuman", TypeHuman)
	human.Rating = NewCustomRating(35.0, 2.0, 50, 10)

	if human.Rating.IsProvisional() {
		t.Errorf("Expected established rating for 60 games, got provisional")
	}

	if human.Rating.Tier() != "MASTER" && human.Rating.Tier() != "GRANDMASTER" {
		t.Errorf("Expected high tier for 35.0/2.0 rating, got %s", human.Rating.Tier())
	}

	top := lb.GetTop(5)
	if len(top) == 0 {
		t.Fatalf("Expected non-empty leaderboard")
	}

	// Verify top is sorted by conservative rating descending
	for i := 0; i < len(top)-1; i++ {
		if top[i].Rating.ConservativeRating() < top[i+1].Rating.ConservativeRating() {
			t.Errorf("Leaderboard sorting violation at index %d", i)
		}
	}
}
