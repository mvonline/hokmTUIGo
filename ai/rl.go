package ai

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/masoud/hokmCLI/pkg/card"
	"github.com/masoud/hokmCLI/pkg/game"
)

// LinearPolicy is a compact, dependency-free actor-critic model. Its policy
// head scores all 52 cards, while callers supply a legal-action mask.
// A single shared policy is trained for all four seats; because every decision
// is rewarded by its team's result, partners learn cooperative play without
// gaining access to one another's private cards.
type LinearPolicy struct {
	Version       int       `json:"version"`
	FeatureSize   int       `json:"feature_size"`
	ActionSize    int       `json:"action_size"`
	PolicyWeights []float64 `json:"policy_weights"`
	ValueWeights  []float64 `json:"value_weights"`
	ValueBias     float64   `json:"value_bias"`
}

func NewLinearPolicy() *LinearPolicy {
	return &LinearPolicy{
		Version:       2,
		FeatureSize:   FeatureVectorSize,
		ActionSize:    52,
		PolicyWeights: make([]float64, FeatureVectorSize*52),
		ValueWeights:  make([]float64, FeatureVectorSize),
	}
}

func (p *LinearPolicy) validate() error {
	if p.FeatureSize != FeatureVectorSize || p.ActionSize != 52 {
		return fmt.Errorf("incompatible model dimensions: features=%d actions=%d", p.FeatureSize, p.ActionSize)
	}
	if len(p.PolicyWeights) != p.FeatureSize*p.ActionSize || len(p.ValueWeights) != p.FeatureSize {
		return fmt.Errorf("invalid model weight lengths")
	}
	return nil
}

// Predict implements InferenceEngine. Returned probabilities correspond to
// legalIndices in order, so an illegal card can never be selected.
func (p *LinearPolicy) Predict(features []float32, legalIndices []int) ([]float64, float64, error) {
	if err := p.validate(); err != nil {
		return nil, 0, err
	}
	if len(features) != p.FeatureSize || len(legalIndices) == 0 {
		return nil, 0, fmt.Errorf("invalid feature vector or empty legal action set")
	}

	logits := make([]float64, len(legalIndices))
	maxLogit := math.Inf(-1)
	for i, action := range legalIndices {
		if action < 0 || action >= p.ActionSize {
			return nil, 0, fmt.Errorf("invalid action index %d", action)
		}
		base := action * p.FeatureSize
		for j, feature := range features {
			logits[i] += p.PolicyWeights[base+j] * float64(feature)
		}
		if logits[i] > maxLogit {
			maxLogit = logits[i]
		}
	}

	policy := make([]float64, len(logits))
	sum := 0.0
	for i, logit := range logits {
		policy[i] = math.Exp(logit - maxLogit)
		sum += policy[i]
	}
	for i := range policy {
		policy[i] /= sum
	}

	valueLinear := p.ValueBias
	for i, feature := range features {
		valueLinear += p.ValueWeights[i] * float64(feature)
	}
	return policy, math.Tanh(valueLinear), nil
}

func (p *LinearPolicy) sampleAction(features []float32, legal []card.Card, rng *rand.Rand) (card.Card, []int, error) {
	indices := make([]int, len(legal))
	for i, c := range legal {
		indices[i] = c.ID()
	}
	policy, _, err := p.Predict(features, indices)
	if err != nil {
		return card.Card{}, nil, err
	}
	draw := rng.Float64()
	acc := 0.0
	for i, probability := range policy {
		acc += probability
		if draw <= acc {
			return legal[i], indices, nil
		}
	}
	return legal[len(legal)-1], indices, nil
}

// SelectPolicyMove chooses the highest-probability legal action. It is the
// deterministic inference counterpart to the stochastic self-play sampler.
func SelectPolicyMove(inference InferenceEngine, r *game.Round, matchScore [2]int) (card.Card, error) {
	player := r.CurrentTurn
	legal := r.LegalMoves(player)
	if len(legal) == 0 {
		return card.Card{}, fmt.Errorf("player %d has no legal moves", player)
	}
	if len(legal) == 1 {
		return legal[0], nil
	}
	belief := NewBeliefState(player, r, matchScore)
	if r.Current != nil && r.Current.LeadSuit != nil && r.Current.Winner == player.Partner() {
		return partnerSafeDiscard(belief, legal), nil
	}
	if (r.Current == nil || r.Current.LeadSuit == nil) && belief.TricksWon[player.Team()] <= belief.TricksWon[1-player.Team()] {
		if lead, ok := partnerVoidSupportLead(belief, legal); ok {
			return lead, nil
		}
	}
	if r.Current == nil || r.Current.LeadSuit == nil {
		if winner, ok := cashKnownWinner(belief, legal); ok {
			return winner, nil
		}
	}
	if r.Current != nil && len(r.Current.Order) == 2 {
		if winner, ok := lowestWinningCard(legal, r.Current); ok {
			return winner, nil
		}
	}
	features := belief.EncodeFeatures()
	indices := make([]int, len(legal))
	for i, c := range legal {
		indices[i] = c.ID()
	}
	probabilities, _, err := inference.Predict(features, indices)
	if err != nil {
		return card.Card{}, err
	}
	if len(probabilities) != len(legal) {
		return card.Card{}, fmt.Errorf("policy returned %d probabilities for %d legal actions", len(probabilities), len(legal))
	}
	best := 0
	for i := 1; i < len(probabilities); i++ {
		if probabilities[i] > probabilities[best] {
			best = i
		}
	}
	return legal[best], nil
}

type rlTransition struct {
	features []float32
	legal    []int
	action   int
	team     int
}

type rlEpisode struct {
	transitions []rlTransition
	winnerTeam  int
}

// TrainConfig controls headless self-play. Games means complete Hokm hands,
// not interactive UI matches.
type TrainConfig struct {
	Games         int
	Workers       int
	BatchSize     int
	PolicyLR      float64
	ValueLR       float64
	Seed          int64
	ProgressEvery int
}

func DefaultTrainConfig() TrainConfig {
	return TrainConfig{
		Games:         1000000,
		Workers:       runtime.NumCPU(),
		BatchSize:     256,
		PolicyLR:      0.0008,
		ValueLR:       0.002,
		Seed:          time.Now().UnixNano(),
		ProgressEvery: 10000,
	}
}

type TrainingProgress struct {
	GamesComplete int
	GamesTarget   int
	TeamWins      [2]int
	Elapsed       time.Duration
}

// TrainSelfPlay plays complete hands in parallel batches and trains the shared
// actor-critic after each batch. Workers only read a frozen policy; updates
// happen between batches, avoiding races and stale partial updates.
func TrainSelfPlay(policy *LinearPolicy, cfg TrainConfig, progress func(TrainingProgress)) error {
	if err := policy.validate(); err != nil {
		return err
	}
	if cfg.Games <= 0 {
		return fmt.Errorf("games must be positive")
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 1
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = cfg.Workers
	}
	if cfg.PolicyLR <= 0 || cfg.ValueLR <= 0 {
		return fmt.Errorf("learning rates must be positive")
	}
	if cfg.ProgressEvery <= 0 {
		cfg.ProgressEvery = cfg.BatchSize
	}

	started := time.Now()
	completed := 0
	wins := [2]int{}
	for completed < cfg.Games {
		batchSize := cfg.BatchSize
		if remaining := cfg.Games - completed; batchSize > remaining {
			batchSize = remaining
		}
		episodes, err := generateEpisodes(policy, batchSize, cfg.Workers, cfg.Seed+int64(completed)*7919)
		if err != nil {
			return err
		}
		for _, episode := range episodes {
			policy.trainEpisode(episode, cfg.PolicyLR, cfg.ValueLR)
			wins[episode.winnerTeam]++
		}
		completed += len(episodes)
		if progress != nil && (completed%cfg.ProgressEvery == 0 || completed == cfg.Games) {
			progress(TrainingProgress{GamesComplete: completed, GamesTarget: cfg.Games, TeamWins: wins, Elapsed: time.Since(started)})
		}
	}
	return nil
}

func generateEpisodes(policy *LinearPolicy, count, workers int, seed int64) ([]rlEpisode, error) {
	jobs := make(chan int)
	results := make(chan rlEpisode, count)
	errs := make(chan error, 1)
	var wg sync.WaitGroup
	if workers > count {
		workers = count
	}
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(seed + int64(worker)*104729))
			for range jobs {
				episode, err := playSelfPlayHand(policy, rng)
				if err != nil {
					select {
					case errs <- err:
					default:
					}
					return
				}
				results <- episode
			}
		}(worker)
	}
	go func() {
		for i := 0; i < count; i++ {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	episodes := make([]rlEpisode, 0, count)
	for episode := range results {
		episodes = append(episodes, episode)
	}
	select {
	case err := <-errs:
		return nil, err
	default:
	}
	if len(episodes) != count {
		return nil, fmt.Errorf("self-play stopped after %d of %d games", len(episodes), count)
	}
	return episodes, nil
}

func playSelfPlayHand(policy *LinearPolicy, rng *rand.Rand) (rlEpisode, error) {
	hakem := game.PlayerID(rng.Intn(4))
	round := game.NewRoundWithInitial5(hakem)
	round.DeclareTrump(game.ChooseBestTrumpForHakem(round.Hands[hakem]))
	episode := rlEpisode{transitions: make([]rlTransition, 0, 52)}
	for !round.IsComplete {
		player := round.CurrentTurn
		belief := NewBeliefState(player, round, [2]int{})
		features := belief.EncodeFeatures()
		legal := round.LegalMoves(player)
		chosen, indices, err := policy.sampleAction(features, legal, rng)
		if err != nil {
			return rlEpisode{}, err
		}
		episode.transitions = append(episode.transitions, rlTransition{features: features, legal: indices, action: chosen.ID(), team: player.Team()})
		if err := round.PlayCard(player, chosen); err != nil {
			return rlEpisode{}, err
		}
	}
	episode.winnerTeam = round.WinnerTeam
	return episode, nil
}

func (p *LinearPolicy) trainEpisode(episode rlEpisode, policyLR, valueLR float64) {
	for _, transition := range episode.transitions {
		reward := -1.0
		if transition.team == episode.winnerTeam {
			reward = 1.0
		}
		probabilities, value, err := p.Predict(transition.features, transition.legal)
		if err != nil {
			continue
		}
		advantage := reward - value
		valueDelta := valueLR * advantage * (1 - value*value)
		p.ValueBias += valueDelta
		for i, feature := range transition.features {
			p.ValueWeights[i] += valueDelta * float64(feature)
		}
		for i, action := range transition.legal {
			gradient := -probabilities[i]
			if action == transition.action {
				gradient += 1
			}
			base := action * p.FeatureSize
			for j, feature := range transition.features {
				p.PolicyWeights[base+j] += policyLR * advantage * gradient * float64(feature)
			}
		}
	}
}

func SaveLinearPolicy(path string, policy *LinearPolicy) error {
	if err := policy.validate(); err != nil {
		return err
	}
	data, err := json.Marshal(policy)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func LoadLinearPolicy(path string) (*LinearPolicy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	policy := &LinearPolicy{}
	if err := json.Unmarshal(data, policy); err != nil {
		return nil, err
	}
	if policy.FeatureSize == LegacyFeatureVectorSize && policy.ActionSize == 52 {
		policy, err = migrateLegacyPolicy(policy)
		if err != nil {
			return nil, err
		}
	}
	if err := policy.validate(); err != nil {
		return nil, err
	}
	return policy, nil
}

// migrateLegacyPolicy preserves the learned 336-feature weights and zeroes
// the new card-counting features. Retraining then learns how to use them.
func migrateLegacyPolicy(old *LinearPolicy) (*LinearPolicy, error) {
	if len(old.PolicyWeights) != LegacyFeatureVectorSize*52 || len(old.ValueWeights) != LegacyFeatureVectorSize {
		return nil, fmt.Errorf("invalid legacy model weight lengths")
	}
	upgraded := NewLinearPolicy()
	for action := 0; action < 52; action++ {
		copy(
			upgraded.PolicyWeights[action*FeatureVectorSize:action*FeatureVectorSize+LegacyFeatureVectorSize],
			old.PolicyWeights[action*LegacyFeatureVectorSize:(action+1)*LegacyFeatureVectorSize],
		)
	}
	copy(upgraded.ValueWeights[:LegacyFeatureVectorSize], old.ValueWeights)
	upgraded.ValueBias = old.ValueBias
	return upgraded, nil
}
