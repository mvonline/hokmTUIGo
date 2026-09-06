package main

import (
	"flag"
	"fmt"
	"log"
	"runtime"

	"github.com/masoud/hokmCLI/ai"
)

func main() {
	cfg := ai.DefaultTrainConfig()
	modelPath := flag.String("model", "models/hokm-linear.json", "path for the trained model checkpoint")
	resumePath := flag.String("resume", "", "existing model checkpoint to continue training")
	flag.IntVar(&cfg.Games, "games", cfg.Games, "complete self-play hands to train")
	flag.IntVar(&cfg.Workers, "workers", runtime.NumCPU(), "parallel self-play workers")
	flag.IntVar(&cfg.BatchSize, "batch-size", cfg.BatchSize, "hands generated before each model update")
	flag.Float64Var(&cfg.PolicyLR, "policy-lr", cfg.PolicyLR, "policy learning rate")
	flag.Float64Var(&cfg.ValueLR, "value-lr", cfg.ValueLR, "value learning rate")
	flag.IntVar(&cfg.ProgressEvery, "progress-every", cfg.ProgressEvery, "report/checkpoint interval in hands")
	flag.Parse()

	policy := ai.NewLinearPolicy()
	var err error
	if *resumePath != "" {
		policy, err = ai.LoadLinearPolicy(*resumePath)
		if err != nil {
			log.Fatalf("load checkpoint: %v", err)
		}
	}

	lastCheckpoint := 0
	err = ai.TrainSelfPlay(policy, cfg, func(p ai.TrainingProgress) {
		fmt.Printf("%d/%d hands  team wins %d-%d  elapsed %s\n", p.GamesComplete, p.GamesTarget, p.TeamWins[0], p.TeamWins[1], p.Elapsed.Round(1e9))
		if p.GamesComplete-lastCheckpoint >= cfg.ProgressEvery || p.GamesComplete == p.GamesTarget {
			if err := ai.SaveLinearPolicy(*modelPath, policy); err != nil {
				log.Fatalf("save checkpoint: %v", err)
			}
			lastCheckpoint = p.GamesComplete
		}
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := ai.SaveLinearPolicy(*modelPath, policy); err != nil {
		log.Fatalf("save model: %v", err)
	}
	fmt.Printf("saved trained policy to %s\n", *modelPath)
}
