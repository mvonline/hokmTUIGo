package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/masoud/hokmCLI/ai"
	"github.com/masoud/hokmCLI/pkg/game"
)

func main() {
	modelPath := flag.String("model", "models/hokm-linear.json", "trained policy checkpoint")
	games := flag.Int("games", 1000, "complete hands to evaluate")
	iterations := flag.Int("mcts-iterations", 160, "MCTS iterations per opponent move")
	seed := flag.Int64("seed", time.Now().UnixNano(), "random seed for Hakem assignment")
	jsonOutput := flag.Bool("json", false, "emit only a machine-readable evaluation summary")
	flag.Parse()
	if *games <= 0 {
		log.Fatal("games must be positive")
	}

	policy, err := ai.LoadLinearPolicy(*modelPath)
	if err != nil {
		log.Fatalf("load model: %v", err)
	}
	rng := rand.New(rand.NewSource(*seed))
	wins := [2]int{}
	started := time.Now()
	for i := 0; i < *games; i++ {
		winner, err := playHand(policy, *iterations, rng)
		if err != nil {
			log.Fatalf("game %d: %v", i+1, err)
		}
		wins[winner]++
		if !*jsonOutput && ((i+1)%100 == 0 || i+1 == *games) {
			fmt.Printf("%d/%d hands  trained policy %d  MCTS %d\n", i+1, *games, wins[0], wins[1])
		}
	}
	winRate := float64(wins[0]) * 100 / float64(*games)
	if *jsonOutput {
		fmt.Printf("{\"games\":%d,\"policy_wins\":%d,\"mcts_wins\":%d,\"policy_win_rate\":%.6f}\n", *games, wins[0], wins[1], winRate)
		return
	}
	fmt.Printf("\nPolicy team (South/North): %d wins, %.2f%% win rate\n", wins[0], winRate)
	fmt.Printf("MCTS team (East/West): %d wins\nElapsed: %s\n", wins[1], time.Since(started).Round(time.Millisecond))
}

func playHand(policy *ai.LinearPolicy, iterations int, rng *rand.Rand) (int, error) {
	hakem := game.PlayerID(rng.Intn(4))
	round := game.NewRoundWithInitial5Seeded(hakem, rng)
	round.DeclareTrump(game.ChooseBestTrumpForHakem(round.Hands[hakem]))
	mcts := ai.NewISMCTSEngineSeeded(iterations, nil, rng.Int63())
	for !round.IsComplete {
		player := round.CurrentTurn
		var moveErr error
		var chosenCard = round.LegalMoves(player)[0]
		if player.Team() == 0 {
			chosenCard, moveErr = ai.SelectPolicyMove(policy, round, [2]int{})
		} else {
			chosenCard = mcts.SelectMove(round, [2]int{})
		}
		if moveErr != nil {
			return 0, moveErr
		}
		if err := round.PlayCard(player, chosenCard); err != nil {
			return 0, err
		}
	}
	return round.WinnerTeam, nil
}
