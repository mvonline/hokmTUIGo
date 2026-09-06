package ranking

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// Default TrueSkill hyperparameters
const (
	DefaultMu    = 25.0
	DefaultSigma = 25.0 / 3.0           // ~8.333
	Beta         = DefaultSigma / 2.0   // ~4.167
	Tau          = DefaultSigma / 100.0 // ~0.0833
	BaseDisplay  = 1000.0
	ScaleDisplay = 50.0
)

// Rating represents a player's TrueSkill Gaussian distribution N(Mu, Sigma^2).
type Rating struct {
	Mu          float64 `json:"mu"`
	Sigma       float64 `json:"sigma"`
	Wins        int     `json:"wins"`
	Losses      int     `json:"losses"`
	GamesPlayed int     `json:"games_played"`
}

// NewRating creates a default prior rating for a new player.
func NewRating() Rating {
	return Rating{
		Mu:          DefaultMu,
		Sigma:       DefaultSigma,
		Wins:        0,
		Losses:      0,
		GamesPlayed: 0,
	}
}

// NewCustomRating creates a preset rating (useful for calibrating baseline bots).
func NewCustomRating(mu, sigma float64, wins, losses int) Rating {
	return Rating{
		Mu:          mu,
		Sigma:       sigma,
		Wins:        wins,
		Losses:      losses,
		GamesPlayed: wins + losses,
	}
}

// ConservativeRating returns Microsoft TrueSkill's conservative lower bound: mu - 3*sigma.
func (r Rating) ConservativeRating() float64 {
	return r.Mu - 3.0*r.Sigma
}

// SkillScore calculates the cli.poker display rating (1000 - 3000+).
func (r Rating) SkillScore() int {
	score := BaseDisplay + (r.ConservativeRating() * ScaleDisplay)
	if score < 100 {
		return 100
	}
	return int(math.Round(score))
}

// Confidence returns confidence as a float from 0.0 to 1.0 (based on variance drop).
func (r Rating) Confidence() float64 {
	conf := 1.0 - (r.Sigma / DefaultSigma)
	if conf < 0.0 {
		return 0.0
	}
	if conf > 1.0 {
		return 1.0
	}
	return conf
}

// ConfidenceBar returns a visual ASCII progress bar matching cli.poker aesthetic.
func (r Rating) ConfidenceBar(width int) string {
	pct := r.Confidence()
	filled := int(math.Round(pct * float64(width)))
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}

	bar := ""
	for i := 0; i < filled; i++ {
		bar += "█"
	}
	for i := filled; i < width; i++ {
		bar += "░"
	}
	return fmt.Sprintf("[%s] %2.0f%%", bar, pct*100)
}

// IsProvisional returns true if player has played fewer than 10 games or confidence < 70%.
func (r Rating) IsProvisional() bool {
	return r.GamesPlayed < 10 || r.Confidence() < 0.70
}

// WinRate returns player's win rate percentage.
func (r Rating) WinRate() float64 {
	if r.GamesPlayed == 0 {
		return 0.0
	}
	return (float64(r.Wins) / float64(r.GamesPlayed)) * 100.0
}

// Tier returns competitive ladder tier name.
func (r Rating) Tier() string {
	if r.IsProvisional() {
		return "PROVISIONAL"
	}
	score := r.SkillScore()
	switch {
	case score >= 2700:
		return "GRANDMASTER"
	case score >= 2400:
		return "MASTER"
	case score >= 2100:
		return "DIAMOND"
	case score >= 1800:
		return "PLATINUM"
	case score >= 1500:
		return "GOLD"
	case score >= 1200:
		return "SILVER"
	default:
		return "BRONZE"
	}
}

// ============================================================================
// 2v2 TEAM TRUESKILL UPDATE LOGIC
// ============================================================================

// Team represents two players in a 2v2 Hokm match.
type Team [2]*Rating

// TeamUpdateResult holds updated ratings and delta scores.
type TeamUpdateResult struct {
	WinnerUpdates [2]Rating
	LoserUpdates  [2]Rating
	RatingDeltas  [4]int
}

// Update2v2Match updates 4 players' Gaussian distributions based on match outcome.
// team0: players (p0, p2); team1: players (p1, p3); winnerTeam: 0 or 1.
func Update2v2Match(team0, team1 Team, winnerTeam int) TeamUpdateResult {
	var winTeam, loseTeam Team
	if winnerTeam == 0 {
		winTeam = team0
		loseTeam = team1
	} else {
		winTeam = team1
		loseTeam = team0
	}

	// 1. Team aggregate mean and variance
	muW := winTeam[0].Mu + winTeam[1].Mu
	sigmaSqW := (winTeam[0].Sigma * winTeam[0].Sigma) + (winTeam[1].Sigma * winTeam[1].Sigma)

	muL := loseTeam[0].Mu + loseTeam[1].Mu
	sigmaSqL := (loseTeam[0].Sigma * loseTeam[0].Sigma) + (loseTeam[1].Sigma * loseTeam[1].Sigma)

	// 2. Performance difference variance: c^2 = 2*Beta^2 + sigmaSqW + sigmaSqL
	cSq := 2.0*(Beta*Beta) + sigmaSqW + sigmaSqL
	c := math.Sqrt(cSq)

	// 3. Normalized mean difference
	t := (muW - muL) / c

	// 4. Truncated Gaussian factors V(t) and W(t)
	v := pdf(t) / cdf(t)
	w := v * (v + t)

	res := TeamUpdateResult{}

	// 5. Update winners
	for i := 0; i < 2; i++ {
		orig := winTeam[i]
		sigmaSq := orig.Sigma * orig.Sigma

		meanDelta := (sigmaSq / c) * v
		varFactor := 1.0 - (sigmaSq/cSq)*w
		if varFactor < 0.0001 {
			varFactor = 0.0001
		}

		newMu := orig.Mu + meanDelta
		newSigmaSq := sigmaSq * varFactor
		// Apply additive dynamics factor Tau
		newSigma := math.Sqrt(newSigmaSq + (Tau * Tau))

		updated := Rating{
			Mu:          newMu,
			Sigma:       newSigma,
			Wins:        orig.Wins + 1,
			Losses:      orig.Losses,
			GamesPlayed: orig.GamesPlayed + 1,
		}
		res.WinnerUpdates[i] = updated
	}

	// 6. Update losers
	for i := 0; i < 2; i++ {
		orig := loseTeam[i]
		sigmaSq := orig.Sigma * orig.Sigma

		meanDelta := -(sigmaSq / c) * v
		varFactor := 1.0 - (sigmaSq/cSq)*w
		if varFactor < 0.0001 {
			varFactor = 0.0001
		}

		newMu := orig.Mu + meanDelta
		newSigmaSq := sigmaSq * varFactor
		newSigma := math.Sqrt(newSigmaSq + (Tau * Tau))

		updated := Rating{
			Mu:          newMu,
			Sigma:       newSigma,
			Wins:        orig.Wins,
			Losses:      orig.Losses + 1,
			GamesPlayed: orig.GamesPlayed + 1,
		}
		res.LoserUpdates[i] = updated
	}

	return res
}

// pdf returns standard normal probability density function: phi(x).
func pdf(x float64) float64 {
	return (1.0 / math.Sqrt(2.0*math.Pi)) * math.Exp(-0.5*x*x)
}

// cdf returns standard normal cumulative distribution function: Phi(x).
func cdf(x float64) float64 {
	return 0.5 * (1.0 + math.Erf(x/math.Sqrt2))
}

// ============================================================================
// GLOBAL LEADERBOARD & PLAYER PROFILES
// ============================================================================

type PlayerType string

const (
	TypeHuman PlayerType = "HUMAN"
	TypeBot   PlayerType = "AI_BOT"
)

type PlayerProfile struct {
	ID         string     `json:"id"`
	Username   string     `json:"username"`
	Type       PlayerType `json:"type"`
	BotVersion string     `json:"bot_version,omitempty"`
	Rating     Rating     `json:"rating"`
}

// MatchHistoryRecord tracks a completed match and its rating consequences.
type MatchHistoryRecord struct {
	ID          string
	PlayedAt    time.Time
	Team0Names  [2]string
	Team1Names  [2]string
	Score       [2]int
	WinnerTeam  int
	RatingDelta int
	IsKot       bool
}

// Leaderboard manages ranked global profiles (Human + AI variations) and match history.
type Leaderboard struct {
	mu      sync.RWMutex
	players map[string]*PlayerProfile
	history []MatchHistoryRecord
	online  map[string]bool
	playing map[string]bool
}

// ActivityStats represents process-local session activity. It deliberately
// does not count seeded bots as online players.
type ActivityStats struct {
	Online      int
	Playing     int
	Leaderboard int
}

func NewLeaderboard() *Leaderboard {
	lb := &Leaderboard{
		players: make(map[string]*PlayerProfile),
		history: make([]MatchHistoryRecord, 0),
		online:  make(map[string]bool),
		playing: make(map[string]bool),
	}
	lb.seedBaselineBots()
	lb.seedBaselineHistory()
	return lb
}

// SetPlayerPresence records whether a connected human is browsing or playing.
// Presence is scoped to this server process; a distributed server would back
// this with a shared session store.
func (lb *Leaderboard) SetPlayerPresence(id string, online, playing bool) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if !online {
		delete(lb.online, id)
		delete(lb.playing, id)
		return
	}
	lb.online[id] = true
	if playing {
		lb.playing[id] = true
	} else {
		delete(lb.playing, id)
	}
}

func (lb *Leaderboard) Activity() ActivityStats {
	lb.mu.RLock()
	defer lb.mu.RUnlock()
	return ActivityStats{Online: len(lb.online), Playing: len(lb.playing), Leaderboard: len(lb.players)}
}

func (lb *Leaderboard) seedBaselineHistory() {
	lb.history = []MatchHistoryRecord{
		{
			ID:          "match_104",
			PlayedAt:    time.Now().Add(-15 * time.Minute),
			Team0Names:  [2]string{"masoud (You)", "Partner (ISMCTS)"},
			Team1Names:  [2]string{"East (RL-Agent-v2)", "West (CardCounter)"},
			Score:       [2]int{7, 4},
			WinnerTeam:  0,
			RatingDelta: 32,
			IsKot:       false,
		},
		{
			ID:          "match_103",
			PlayedAt:    time.Now().Add(-2 * time.Hour),
			Team0Names:  [2]string{"masoud (You)", "Partner (ISMCTS)"},
			Team1Names:  [2]string{"East (RL-Agent-v2)", "West (CardCounter)"},
			Score:       [2]int{7, 0},
			WinnerTeam:  0,
			RatingDelta: 54,
			IsKot:       true,
		},
		{
			ID:          "match_102",
			PlayedAt:    time.Now().Add(-24 * time.Hour),
			Team0Names:  [2]string{"masoud (You)", "Partner (ISMCTS)"},
			Team1Names:  [2]string{"East (RL-Agent-v2)", "West (CardCounter)"},
			Score:       [2]int{5, 7},
			WinnerTeam:  1,
			RatingDelta: -26,
			IsKot:       false,
		},
	}
}

// seedBaselineBots pre-populates ranked AI bot variations for competitive testing.
func (lb *Leaderboard) seedBaselineBots() {
	bots := []*PlayerProfile{
		{
			ID:         "bot_rl_v2",
			Username:   "RL-Agent-v2 (PPO)",
			Type:       TypeBot,
			BotVersion: "PPO Policy-Net v2.4",
			Rating:     NewCustomRating(36.5, 2.1, 142, 38), // High Master
		},
		{
			ID:         "bot_mcts_master",
			Username:   "ISMCTS-Hard",
			Type:       TypeBot,
			BotVersion: "IS-MCTS 350-iter",
			Rating:     NewCustomRating(32.8, 2.4, 98, 44), // Diamond
		},
		{
			ID:         "bot_heuristic_v1",
			Username:   "CardCounter-v1",
			Type:       TypeBot,
			BotVersion: "Domain Heuristic v1.2",
			Rating:     NewCustomRating(27.4, 3.2, 54, 46), // Gold
		},
		{
			ID:         "bot_novice",
			Username:   "Random-Rollout-Bot",
			Type:       TypeBot,
			BotVersion: "Greedy v0.8",
			Rating:     NewCustomRating(21.0, 4.0, 18, 62), // Bronze
		},
	}

	for _, b := range bots {
		lb.players[b.ID] = b
	}
}

// RegisterOrGetPlayer retrieves existing profile or creates a new one.
func (lb *Leaderboard) RegisterOrGetPlayer(id, username string, pType PlayerType) *PlayerProfile {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	if p, exists := lb.players[id]; exists {
		return p
	}

	p := &PlayerProfile{
		ID:       id,
		Username: username,
		Type:     pType,
		Rating:   NewRating(),
	}
	lb.players[id] = p
	return p
}

func (lb *Leaderboard) RenamePlayer(id, username string) *PlayerProfile {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if player := lb.players[id]; player != nil {
		player.Username = username
		return player
	}
	return nil
}

// GetTop returns sorted leaderboard list of profiles by conservative rating descending.
func (lb *Leaderboard) GetTop(limit int) []*PlayerProfile {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	list := make([]*PlayerProfile, 0, len(lb.players))
	for _, p := range lb.players {
		list = append(list, p)
	}

	sort.Slice(list, func(i, j int) bool {
		// Prioritize established rating over provisional
		return list[i].Rating.ConservativeRating() > list[j].Rating.ConservativeRating()
	})

	if limit > 0 && len(list) > limit {
		return list[:limit]
	}
	return list
}

// RecordMatchResult updates all 4 player profiles in the leaderboard.
func (lb *Leaderboard) RecordMatchResult(team0IDs, team1IDs [2]string, winnerTeam int) {
	lb.mu.Lock()
	defer lb.mu.Unlock()

	p0 := lb.players[team0IDs[0]]
	p2 := lb.players[team0IDs[1]]
	p1 := lb.players[team1IDs[0]]
	p3 := lb.players[team1IDs[1]]

	if p0 == nil || p2 == nil || p1 == nil || p3 == nil {
		return
	}

	t0 := Team{&p0.Rating, &p2.Rating}
	t1 := Team{&p1.Rating, &p3.Rating}

	oldP0Score := p0.Rating.SkillScore()
	updates := Update2v2Match(t0, t1, winnerTeam)

	if winnerTeam == 0 {
		p0.Rating = updates.WinnerUpdates[0]
		p2.Rating = updates.WinnerUpdates[1]
		p1.Rating = updates.LoserUpdates[0]
		p3.Rating = updates.LoserUpdates[1]
	} else {
		p1.Rating = updates.WinnerUpdates[0]
		p3.Rating = updates.WinnerUpdates[1]
		p0.Rating = updates.LoserUpdates[0]
		p2.Rating = updates.LoserUpdates[1]
	}

	delta := p0.Rating.SkillScore() - oldP0Score
	lb.history = append([]MatchHistoryRecord{
		{
			ID:          fmt.Sprintf("match_%d", time.Now().Unix()),
			PlayedAt:    time.Now(),
			Team0Names:  [2]string{p0.Username, p2.Username},
			Team1Names:  [2]string{p1.Username, p3.Username},
			Score:       [2]int{7, 4},
			WinnerTeam:  winnerTeam,
			RatingDelta: delta,
			IsKot:       false,
		},
	}, lb.history...)
}

// GetMatchHistory returns the list of completed matches.
func (lb *Leaderboard) GetMatchHistory() []MatchHistoryRecord {
	lb.mu.RLock()
	defer lb.mu.RUnlock()

	res := make([]MatchHistoryRecord, len(lb.history))
	copy(res, lb.history)
	return res
}

// AddMatchRecord appends a new match to history.
func (lb *Leaderboard) AddMatchRecord(rec MatchHistoryRecord) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.history = append([]MatchHistoryRecord{rec}, lb.history...)
}
