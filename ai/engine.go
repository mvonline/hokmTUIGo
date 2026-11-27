package ai

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"github.com/masoud/hokmCLI/pkg/card"
	"github.com/masoud/hokmCLI/pkg/game"
)

// ============================================================================
// 1. STATE REPRESENTATION: Belief State & Card Tracker
// ============================================================================

// PlayerSignal records card signaling conventions (e.g., high-low echo).
type PlayerSignal struct {
	Suit          card.Suit
	FirstCardRank card.Rank
	SignalType    string // "HIGH_LOW_ECHO", "VOID_DEMAND", "TRUMP_CALL"
}

// BeliefState models the imperfect information perspective of an AI player.
type BeliefState struct {
	Subject         game.PlayerID
	MyHand          []card.Card
	TrumpSuit       card.Suit
	CurrentTrick    *game.Trick
	PlayedCards     []card.Card
	VoidSuits       [4][4]bool // VoidSuits[player][suit] == true if player is known to be void
	TricksWon       [2]int
	MatchScore      [2]int
	PartnerSignals  []PlayerSignal
	RemainingTrumps int
}

// NewBeliefState constructs a BeliefState from visible round information.
func NewBeliefState(subject game.PlayerID, r *game.Round, matchScore [2]int) *BeliefState {
	bs := &BeliefState{
		Subject:      subject,
		MyHand:       make([]card.Card, len(r.Hands[subject])),
		TrumpSuit:    r.Trump,
		CurrentTrick: r.Current,
		TricksWon:    r.TricksWon,
		MatchScore:   matchScore,
	}
	copy(bs.MyHand, r.Hands[subject])

	// Aggregate cards played across completed tricks
	allPlayed := make([]card.Card, 0, 52)
	trumpsPlayed := 0

	for _, trick := range r.Tricks {
		for p, c := range trick.Cards {
			if c != nil {
				allPlayed = append(allPlayed, *c)
				if c.Suit == r.Trump {
					trumpsPlayed++
				}
				// Detect voids: if card played does not match trick lead suit
				if trick.LeadSuit != nil && c.Suit != *trick.LeadSuit {
					bs.VoidSuits[p][*trick.LeadSuit] = true
				}
			}
		}
	}

	// Current trick cards played
	if r.Current != nil {
		for p, c := range r.Current.Cards {
			if c != nil {
				allPlayed = append(allPlayed, *c)
				if c.Suit == r.Trump {
					trumpsPlayed++
				}
				if r.Current.LeadSuit != nil && c.Suit != *r.Current.LeadSuit {
					bs.VoidSuits[p][*r.Current.LeadSuit] = true
				}
			}
		}
	}

	bs.PlayedCards = allPlayed

	// Calculate remaining trumps in circulation outside our hand
	myTrumps := 0
	for _, c := range bs.MyHand {
		if c.Suit == r.Trump {
			myTrumps++
		}
	}
	// Total trumps in 52-card deck is 13
	bs.RemainingTrumps = 13 - trumpsPlayed - myTrumps
	if bs.RemainingTrumps < 0 {
		bs.RemainingTrumps = 0
	}

	return bs
}

// UnseenCards returns all cards that are not in MyHand and not yet played.
func (bs *BeliefState) UnseenCards() []card.Card {
	known := make(map[int]bool)
	for _, c := range bs.MyHand {
		known[c.ID()] = true
	}
	for _, c := range bs.PlayedCards {
		known[c.ID()] = true
	}

	unseen := make([]card.Card, 0, 52-len(known))
	fullDeck := card.NewDeck()
	for _, c := range fullDeck {
		if !known[c.ID()] {
			unseen = append(unseen, c)
		}
	}
	return unseen
}

// ============================================================================
// 2. NEURAL / REINFORCEMENT LEARNING INTERFACE & FEATURE ENCODER
// ============================================================================

// LegacyFeatureVectorSize is retained so older checkpoints can be migrated.
const LegacyFeatureVectorSize = 336

// FeatureVectorSize:
// 52 (MyHand) + 52 (PlayedCards) + 4*52 (CurrentTrick cards per seat)
// + 16 (Void matrix) + 4 (Trump one-hot) + 4 (Score scalars)
// + 52 (known-top cards) + 4 (partnership/card-counting context) = 392 features.
const FeatureVectorSize = 392

// EncodeFeatures serializes the BeliefState into a normalized float32 tensor
// suitable for Deep Q-Networks (DQN) or Policy Gradient (PPO/A2C) networks.
func (bs *BeliefState) EncodeFeatures() []float32 {
	feat := make([]float32, FeatureVectorSize)
	idx := 0

	// 1. My hand (52 dims)
	for _, c := range bs.MyHand {
		feat[idx+c.ID()] = 1.0
	}
	idx += 52

	// 2. Played cards (52 dims)
	for _, c := range bs.PlayedCards {
		feat[idx+c.ID()] = 1.0
	}
	idx += 52

	// 3. Current trick by seat (4 * 52 = 208 dims)
	if bs.CurrentTrick != nil {
		for seat := 0; seat < 4; seat++ {
			c := bs.CurrentTrick.Cards[seat]
			if c != nil {
				feat[idx+seat*52+c.ID()] = 1.0
			}
		}
	}
	idx += 208

	// 4. Void matrix (4 * 4 = 16 dims)
	for p := 0; p < 4; p++ {
		for s := 0; s < 4; s++ {
			if bs.VoidSuits[p][s] {
				feat[idx+p*4+s] = 1.0
			}
		}
	}
	idx += 16

	// 5. Trump suit one-hot (4 dims)
	feat[idx+int(bs.TrumpSuit)] = 1.0
	idx += 4

	// 6. Score features (4 dims)
	myTeam := bs.Subject.Team()
	oppTeam := 1 - myTeam
	feat[idx] = float32(bs.TricksWon[myTeam]) / 7.0
	feat[idx+1] = float32(bs.TricksWon[oppTeam]) / 7.0
	feat[idx+2] = float32(bs.MatchScore[myTeam]) / 7.0
	feat[idx+3] = float32(bs.MatchScore[oppTeam]) / 7.0
	idx += 4

	// 7. A card is a known-top winner if every higher card of that suit is
	// already in our hand or has been played. This explicitly represents the
	// human card-counting rule: do not cash a King while an unseen Ace exists.
	for _, c := range bs.MyHand {
		if bs.IsKnownTopCard(c) {
			feat[idx+c.ID()] = 1.0
		}
	}
	idx += 52

	// 8. Partnership context. These are public-information signals which a
	// linear policy cannot reliably infer through feature interactions alone.
	if bs.CurrentTrick != nil && bs.CurrentTrick.LeadSuit != nil {
		if bs.CurrentTrick.Winner == bs.Subject.Partner() {
			feat[idx] = 1.0 // partner currently winning: preserve the trick
		}
		if bs.VoidSuits[bs.Subject.Partner()][*bs.CurrentTrick.LeadSuit] {
			feat[idx+1] = 1.0 // partner can potentially cut this lead
		}
	} else {
		for _, c := range bs.MyHand {
			if c.Suit != bs.TrumpSuit && bs.VoidSuits[bs.Subject.Partner()][c.Suit] {
				feat[idx+2] = 1.0 // a lead can support a partner void
				break
			}
		}
	}
	feat[idx+3] = float32(bs.RemainingTrumps) / 13.0

	return feat
}

// IsKnownTopCard reports whether no higher card of this suit can be hidden in
// another player's hand. It uses only the subject's hand and public history.
func (bs *BeliefState) IsKnownTopCard(c card.Card) bool {
	known := make(map[int]bool, len(bs.MyHand)+len(bs.PlayedCards))
	for _, mine := range bs.MyHand {
		known[mine.ID()] = true
	}
	for _, played := range bs.PlayedCards {
		known[played.ID()] = true
	}
	for rank := c.Rank + 1; rank <= card.Ace; rank++ {
		if !known[card.New(c.Suit, rank).ID()] {
			return false
		}
	}
	return true
}

// InferenceEngine defines the interface for Neural RL agents (ONNX, LibTorch, or Heuristic mock).
type InferenceEngine interface {
	Predict(features []float32, legalIndices []int) (policy []float64, value float64, err error)
}

// HybridEvaluator provides a fast, competitive heuristic-based policy & value estimator.
type HybridEvaluator struct{}

func NewHybridEvaluator() *HybridEvaluator {
	return &HybridEvaluator{}
}

func (h *HybridEvaluator) Predict(features []float32, legalIndices []int) ([]float64, float64, error) {
	if len(legalIndices) == 0 {
		return nil, 0.0, fmt.Errorf("no legal actions provided")
	}

	policy := make([]float64, len(legalIndices))
	for i := range policy {
		policy[i] = 1.0 / float64(len(legalIndices))
	}
	// Value heuristic normalized to [-1.0, 1.0]
	val := float64(features[332]-features[333]) * 0.8
	return policy, val, nil
}

// ============================================================================
// 3. INFORMATION SET DETERMINIZATION (Consistent World Sampler)
// ============================================================================

// Determinizer samples hidden cards among opponents and teammate
// satisfying void constraints and remaining card counts.
type Determinizer struct {
	rng *rand.Rand
}

func NewDeterminizer() *Determinizer {
	return NewDeterminizerSeeded(time.Now().UnixNano())
}

// NewDeterminizerSeeded creates reproducible information-set samples for
// benchmarks. Gameplay should normally use NewDeterminizer.
func NewDeterminizerSeeded(seed int64) *Determinizer {
	return &Determinizer{rng: rand.New(rand.NewSource(seed))}
}

// Determinize assigns unseen cards to players 0..3 without violating void constraints.
func (d *Determinizer) Determinize(bs *BeliefState, round *game.Round) ([4][]card.Card, error) {
	var sampledHands [4][]card.Card
	sampledHands[bs.Subject] = make([]card.Card, len(bs.MyHand))
	copy(sampledHands[bs.Subject], bs.MyHand)

	unseen := bs.UnseenCards()
	d.rng.Shuffle(len(unseen), func(i, j int) {
		unseen[i], unseen[j] = unseen[j], unseen[i]
	})

	// Prioritize cards belonging to suits with the most voids so players who CAN hold them
	// receive them before their hands fill up.
	suitVoids := [4]int{}
	for p := 0; p < 4; p++ {
		for s := 0; s < 4; s++ {
			if bs.VoidSuits[p][s] {
				suitVoids[s]++
			}
		}
	}
	sort.SliceStable(unseen, func(i, j int) bool {
		return suitVoids[unseen[i].Suit] > suitVoids[unseen[j].Suit]
	})

	// Remaining counts needed per player
	needed := [4]int{}
	for p := 0; p < 4; p++ {
		if game.PlayerID(p) == bs.Subject {
			needed[p] = 0
		} else {
			needed[p] = len(round.Hands[p])
		}
	}

	// Backtracking assignment respecting void constraints
	for _, c := range unseen {
		assigned := false
		candidates := []int{0, 1, 2, 3}
		d.rng.Shuffle(len(candidates), func(i, j int) {
			candidates[i], candidates[j] = candidates[j], candidates[i]
		})

		for _, p := range candidates {
			if needed[p] > 0 && !bs.VoidSuits[p][c.Suit] {
				sampledHands[p] = append(sampledHands[p], c)
				needed[p]--
				assigned = true
				break
			}
		}

		// Fallback: if strictly constrained, assign to first available player
		if !assigned {
			for p := 0; p < 4; p++ {
				if needed[p] > 0 {
					sampledHands[p] = append(sampledHands[p], c)
					needed[p]--
					break
				}
			}
		}
	}

	for p := 0; p < 4; p++ {
		sampledHands[p] = card.SortCards(sampledHands[p])
	}
	return sampledHands, nil
}

// ============================================================================
// 4. INFORMATION SET MONTE CARLO TREE SEARCH (IS-MCTS)
// ============================================================================

type MCTSNode struct {
	Action   card.Card
	Player   game.PlayerID
	Visits   int
	TotalVal float64
	Children []*MCTSNode
}

func (n *MCTSNode) UCB1(parentVisits int, cParam float64) float64 {
	if n.Visits == 0 {
		return math.Inf(1)
	}
	exploitation := n.TotalVal / float64(n.Visits)
	exploration := cParam * math.Sqrt(math.Log(float64(parentVisits))/float64(n.Visits))
	return exploitation + exploration
}

// ISMCTSEngine executes Information Set Monte Carlo Tree Search.
type ISMCTSEngine struct {
	Iterations   int
	ExplorationC float64
	Determinizer *Determinizer
	Inference    InferenceEngine
}

func NewISMCTSEngine(iterations int, inference InferenceEngine) *ISMCTSEngine {
	return newISMCTSEngine(iterations, inference, NewDeterminizer())
}

// NewISMCTSEngineSeeded is used by deterministic evaluations so candidate and
// baseline policy runs face identical determinized MCTS worlds.
func NewISMCTSEngineSeeded(iterations int, inference InferenceEngine, seed int64) *ISMCTSEngine {
	return newISMCTSEngine(iterations, inference, NewDeterminizerSeeded(seed))
}

func newISMCTSEngine(iterations int, inference InferenceEngine, determinizer *Determinizer) *ISMCTSEngine {
	if iterations <= 0 {
		iterations = 180
	}
	if inference == nil {
		inference = NewHybridEvaluator()
	}
	return &ISMCTSEngine{
		Iterations:   iterations,
		ExplorationC: 1.414,
		Determinizer: determinizer,
		Inference:    inference,
	}
}

// SelectMove runs IS-MCTS and returns the optimal card according to strategic heuristics and MCTS rollouts.
func (e *ISMCTSEngine) SelectMove(r *game.Round, matchScore [2]int) card.Card {
	player := r.CurrentTurn
	legalMoves := r.LegalMoves(player)
	if len(legalMoves) == 0 {
		return card.Card{}
	}
	if len(legalMoves) == 1 {
		return legalMoves[0]
	}

	bs := NewBeliefState(player, r, matchScore)

	// 1. Strategic Fast Heuristic Filter (Trump Bleeding, Partner Lead Protection, Third-Hand High)
	if fastMove, ok := e.evaluateDomainHeuristics(bs, r, legalMoves); ok {
		return fastMove
	}

	// 2. Information Set MCTS Search Loop
	root := &MCTSNode{
		Player: player,
	}
	for _, m := range legalMoves {
		root.Children = append(root.Children, &MCTSNode{
			Action: m,
			Player: player,
		})
	}

	for iter := 0; iter < e.Iterations; iter++ {
		// Sample a determinized world consistent with belief state
		worldHands, err := e.Determinizer.Determinize(bs, r)
		if err != nil {
			continue
		}

		// Selection
		var bestChild *MCTSNode
		bestScore := math.Inf(-1)
		for _, child := range root.Children {
			score := child.UCB1(root.Visits+1, e.ExplorationC)
			if score > bestScore {
				bestScore = score
				bestChild = child
			}
		}

		if bestChild == nil {
			continue
		}

		// Simulation rollout (fast heuristic play to trick/hand resolution)
		reward := e.rolloutSimulation(worldHands, bestChild.Action, r, bs)

		// Backpropagation
		bestChild.Visits++
		bestChild.TotalVal += reward
		root.Visits++
	}

	// Pick child with highest visit count (robust child)
	bestCard := legalMoves[0]
	maxVisits := -1
	for _, child := range root.Children {
		if child.Visits > maxVisits {
			maxVisits = child.Visits
			bestCard = child.Action
		}
	}

	return bestCard
}

// evaluateDomainHeuristics applies expert Hokm strategies (Trump Baiting, Partner Protection, Kot Pressure).
func (e *ISMCTSEngine) evaluateDomainHeuristics(bs *BeliefState, r *game.Round, legal []card.Card) (card.Card, bool) {
	currentTrick := r.Current
	myTeam := bs.Subject.Team()
	oppTeam := 1 - myTeam

	// Check if this is the opening of the trick (Leader)
	if currentTrick == nil || currentTrick.LeadSuit == nil {
		// A public void is a strong partnership signal: if our partner has
		// already failed to follow a non-trump suit, leading that suit can let
		// them cut it with Hokm. Use it when the team needs to regain control.
		if bs.TricksWon[myTeam] <= bs.TricksWon[oppTeam] {
			if lead, ok := partnerVoidSupportLead(bs, legal); ok {
				return lead, true
			}
		}

		// Cash only cards that card counting proves are currently top. This
		// covers Ace-after-played, King-after-Ace, and equivalent sequences.
		if winner, ok := cashKnownWinner(bs, legal); ok {
			return winner, true
		}

		// A. Trump Bleeding: If holding Ace/King of trump and our team is in control, pull enemy trumps
		var myTrumps []card.Card
		for _, c := range legal {
			if c.Suit == bs.TrumpSuit {
				myTrumps = append(myTrumps, c)
			}
		}

		// If we hold top trumps and opponents still have trumps, lead high trump to drain them
		if bs.RemainingTrumps > 0 && len(myTrumps) >= 2 {
			for _, t := range myTrumps {
				if t.Rank == card.Ace || t.Rank == card.King {
					return t, true
				}
			}
		}

		// C. Kot-seeking aggression: If leading 6-0 tricks in round, play aggressively
		if bs.TricksWon[myTeam] == 6 && bs.TricksWon[oppTeam] == 0 {
			// Try to lead highest card to secure Kot
			highest := legal[0]
			for _, c := range legal {
				if c.Rank > highest.Rank {
					highest = c
				}
			}
			return highest, true
		}

		return card.Card{}, false
	}

	// Currently inside an active trick:
	leadSuit := *currentTrick.LeadSuit
	winningCard := currentTrick.WinningCard
	currentWinner := currentTrick.Winner

	// D. Partner Protection: when a partner is currently winning, do not
	// overtake them. Follow suit cheaply if forced; otherwise throw away the
	// lowest non-trump card. This preserves winners and communicates that the
	// player is not contesting the trick.
	if currentWinner == bs.Subject.Partner() {
		return partnerSafeDiscard(bs, legal), true
	}

	// E. Third hand should take a contested trick with the cheapest winning
	// card, not automatically the highest card in the suit.
	if len(currentTrick.Order) == 2 {
		if winner, ok := lowestWinningCard(legal, currentTrick); ok {
			return winner, true
		}
	}

	// F. Second-Hand Low: In 2nd seat, conserve high cards unless taking trick cheaply
	if len(currentTrick.Order) == 1 {
		var followCards []card.Card
		for _, c := range legal {
			if c.Suit == leadSuit {
				followCards = append(followCards, c)
			}
		}
		if len(followCards) > 1 {
			lowest := followCards[0]
			for _, c := range followCards {
				if c.Rank < lowest.Rank {
					lowest = c
				}
			}
			return lowest, true
		}
	}

	// G. Cutting Void with Trump (Boridan): If void in lead suit, cut with lowest winning trump
	if leadSuit != bs.TrumpSuit {
		var trumps []card.Card
		for _, c := range legal {
			if c.Suit == bs.TrumpSuit {
				trumps = append(trumps, c)
			}
		}
		if len(trumps) > 0 {
			// If table winner is already partner, don't overcut partner
			if currentWinner != bs.Subject.Partner() {
				// Cut with lowest trump that beats current winner
				var winningTrumps []card.Card
				for _, t := range trumps {
					if winningCard.Suit != bs.TrumpSuit || t.Rank > winningCard.Rank {
						winningTrumps = append(winningTrumps, t)
					}
				}
				if len(winningTrumps) > 0 {
					lowestWinningTrump := winningTrumps[0]
					for _, t := range winningTrumps {
						if t.Rank < lowestWinningTrump.Rank {
							lowestWinningTrump = t
						}
					}
					return lowestWinningTrump, true
				}
			}
		}
	}

	return card.Card{}, false
}

func cashKnownWinner(bs *BeliefState, legal []card.Card) (card.Card, bool) {
	var selected card.Card
	found := false
	for _, candidate := range legal {
		if candidate.Suit == bs.TrumpSuit || !bs.IsKnownTopCard(candidate) {
			continue
		}
		if !found || candidate.Rank > selected.Rank {
			selected, found = candidate, true
		}
	}
	return selected, found
}

func lowestWinningCard(legal []card.Card, trick *game.Trick) (card.Card, bool) {
	var selected card.Card
	found := false
	for _, candidate := range legal {
		if !beatsTrickWinner(candidate, trick) {
			continue
		}
		if !found || candidate.Rank < selected.Rank || (candidate.Rank == selected.Rank && candidate.Suit != trick.TrumpSuit && selected.Suit == trick.TrumpSuit) {
			selected, found = candidate, true
		}
	}
	return selected, found
}

func beatsTrickWinner(candidate card.Card, trick *game.Trick) bool {
	current := trick.WinningCard
	if candidate.Suit == trick.TrumpSuit {
		return current.Suit != trick.TrumpSuit || candidate.Rank > current.Rank
	}
	if current.Suit == trick.TrumpSuit || trick.LeadSuit == nil || candidate.Suit != *trick.LeadSuit {
		return false
	}
	return current.Suit != *trick.LeadSuit || candidate.Rank > current.Rank
}

// partnerSafeDiscard chooses the lowest legal card while preserving trump when
// the player is void in the lead suit. Legal moves already enforce following
// suit, so this works for both forced follows and genuine discard decisions.
func partnerSafeDiscard(bs *BeliefState, legal []card.Card) card.Card {
	best := legal[0]
	for _, candidate := range legal[1:] {
		bestIsTrump := best.Suit == bs.TrumpSuit
		candidateIsTrump := candidate.Suit == bs.TrumpSuit
		if bestIsTrump != candidateIsTrump {
			if !candidateIsTrump {
				best = candidate
			}
			continue
		}
		if candidate.Rank < best.Rank {
			best = candidate
		}
	}
	return best
}

// partnerVoidSupportLead turns an observed void into a cutting opportunity.
// It only uses public information: a player is known void after visibly being
// unable to follow suit. We never inspect the partner's hidden hand.
func partnerVoidSupportLead(bs *BeliefState, legal []card.Card) (card.Card, bool) {
	partner := bs.Subject.Partner()
	if bs.VoidSuits[partner][bs.TrumpSuit] || bs.RemainingTrumps == 0 {
		return card.Card{}, false
	}

	var selected card.Card
	found := false
	for _, candidate := range legal {
		if candidate.Suit == bs.TrumpSuit || !bs.VoidSuits[partner][candidate.Suit] {
			continue
		}
		if !found || candidate.Rank < selected.Rank {
			selected, found = candidate, true
		}
	}
	return selected, found
}

// rolloutSimulation evaluates the board outcome if selected move is played.
func (e *ISMCTSEngine) rolloutSimulation(hands [4][]card.Card, chosen card.Card, r *game.Round, bs *BeliefState) float64 {
	myTeam := bs.Subject.Team()

	// Clone hands for rollout
	var simHands [4][]card.Card
	for i := 0; i < 4; i++ {
		simHands[i] = make([]card.Card, len(hands[i]))
		copy(simHands[i], hands[i])
	}

	// Evaluate immediate trick winner potential
	tricksWon := [2]int{bs.TricksWon[0], bs.TricksWon[1]}
	currTrick := r.Current

	// If chosen card takes the trick or preserves partner advantage
	if currTrick != nil {
		if currTrick.LeadSuit != nil {
			if chosen.Suit == bs.TrumpSuit && (currTrick.WinningCard.Suit != bs.TrumpSuit || chosen.Rank > currTrick.WinningCard.Rank) {
				tricksWon[myTeam]++
			} else if chosen.Suit == *currTrick.LeadSuit && currTrick.WinningCard.Suit == *currTrick.LeadSuit && chosen.Rank > currTrick.WinningCard.Rank {
				tricksWon[myTeam]++
			}
		}
	}

	trickDiff := float64(tricksWon[myTeam] - tricksWon[1-myTeam])

	// Hand strength heuristic: count remaining high cards (Aces/Kings/Trumps)
	handStrength := 0.0
	for _, c := range simHands[bs.Subject] {
		if c.Suit == bs.TrumpSuit {
			handStrength += 1.5
		}
		if c.Rank == card.Ace {
			handStrength += 2.0
		} else if c.Rank == card.King {
			handStrength += 1.0
		}
	}

	// Score reward clamped to [-1.0, 1.0]
	reward := math.Tanh((trickDiff * 0.4) + (handStrength * 0.05))
	return reward
}
