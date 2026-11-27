package game

import (
	"errors"
	"fmt"
	"math/rand"

	"github.com/masoud/hokmCLI/pkg/card"
)

// PlayerID represents one of the four seats: 0, 1, 2, 3.
// Teams are fixed: Team 0 = {0, 2}, Team 1 = {1, 3}.
type PlayerID int

const (
	Player0 PlayerID = 0 // South (Human / Primary)
	Player1 PlayerID = 1 // East  (Opponent)
	Player2 PlayerID = 2 // North (Teammate)
	Player3 PlayerID = 3 // West  (Opponent)
)

func (p PlayerID) Next() PlayerID {
	return (p + 1) % 4
}

func (p PlayerID) Partner() PlayerID {
	return (p + 2) % 4
}

func (p PlayerID) Team() int {
	if p == 0 || p == 2 {
		return 0
	}
	return 1
}

// Trick represents a single 4-card trick in Hokm.
type Trick struct {
	Leader      PlayerID
	Cards       [4]*card.Card
	Order       []PlayerID
	LeadSuit    *card.Suit
	Winner      PlayerID
	WinningCard card.Card
	IsComplete  bool
	TrumpSuit   card.Suit
}

func NewTrick(leader PlayerID, trump card.Suit) *Trick {
	return &Trick{
		Leader:    leader,
		TrumpSuit: trump,
		Order:     make([]PlayerID, 0, 4),
	}
}

// PlayCard records a played card into the current trick.
func (t *Trick) PlayCard(p PlayerID, c card.Card) error {
	if t.Cards[p] != nil {
		return fmt.Errorf("player %d has already played in this trick", p)
	}

	cardCopy := c
	t.Cards[p] = &cardCopy
	t.Order = append(t.Order, p)

	if t.LeadSuit == nil {
		s := c.Suit
		t.LeadSuit = &s
		t.WinningCard = c
		t.Winner = p
	} else {
		// Evaluate if new card beats current winning card
		if t.cardBeats(c, t.WinningCard) {
			t.WinningCard = c
			t.Winner = p
		}
	}

	if len(t.Order) == 4 {
		t.IsComplete = true
	}
	return nil
}

// cardBeats checks if challenger card beats current winning card.
func (t *Trick) cardBeats(challenger, current card.Card) bool {
	if challenger.Suit == t.TrumpSuit {
		if current.Suit != t.TrumpSuit {
			return true // Trump beats non-trump
		}
		return challenger.Rank > current.Rank // Higher trump wins
	}

	if current.Suit == t.TrumpSuit {
		return false // Non-trump cannot beat trump
	}

	if t.LeadSuit != nil && challenger.Suit == *t.LeadSuit {
		if current.Suit != *t.LeadSuit {
			return true
		}
		return challenger.Rank > current.Rank
	}

	return false
}

// GamePhase tracks the active stage of a Hokm hand.
type GamePhase int

const (
	PhaseTrumpSelection GamePhase = iota // Hakem receives 5 cards and selects trump
	PhasePlayingTrick                    // Active 13 tricks trick-taking phase
	PhaseRoundEnded                      // Hand completed, showing trick score & Kot status
	PhaseMatchEnded                      // Match reached 7 points
)

// Round represents a single hand of Hokm (up to 13 tricks).
type Round struct {
	Phase         GamePhase
	Hakem         PlayerID
	Trump         card.Suit
	Hands         [4][]card.Card
	ReserveHands  [4][]card.Card // Remaining 8 cards dealt after trump selection
	TricksWon     [2]int
	Tricks        []*Trick
	Current       *Trick
	CurrentTurn   PlayerID
	IsComplete    bool
	WinnerTeam    int
	PointsAwarded int
	IsKot         bool
	IsHakemKot    bool
}

// NewRound initializes a round with all 13 cards already dealt and trump declared.
func NewRound(hakem PlayerID, trump card.Suit, hands [4][]card.Card) *Round {
	round := &Round{
		Phase:       PhasePlayingTrick,
		Hakem:       hakem,
		Trump:       trump,
		Hands:       hands,
		CurrentTurn: hakem,
		Tricks:      make([]*Trick, 0, 13),
	}
	round.Current = NewTrick(hakem, trump)
	return round
}

// NewRoundWithInitial5 begins a round in PhaseTrumpSelection with the first 5 cards dealt to Hakem & players.
func NewRoundWithInitial5(hakem PlayerID) *Round {
	deck := card.NewDeck()
	deck.Shuffle()
	return newRoundWithInitialDeck(hakem, deck)
}

// NewRoundWithInitial5Seeded creates a reproducible deal for benchmarks and
// evaluation. Normal gameplay should continue to use NewRoundWithInitial5.
func NewRoundWithInitial5Seeded(hakem PlayerID, rng *rand.Rand) *Round {
	deck := card.NewDeck()
	rng.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	return newRoundWithInitialDeck(hakem, deck)
}

func newRoundWithInitialDeck(hakem PlayerID, deck card.Deck) *Round {
	round := &Round{
		Phase:       PhaseTrumpSelection,
		Hakem:       hakem,
		CurrentTurn: hakem,
		Tricks:      make([]*Trick, 0, 13),
	}

	// First 5 cards dealt to each player
	for i := 0; i < 4; i++ {
		first5 := make([]card.Card, 5)
		copy(first5, deck[i*5:(i+1)*5])
		round.Hands[i] = card.SortCards(first5)

		// Remaining 8 cards held in reserve
		rem8 := make([]card.Card, 8)
		copy(rem8, deck[20+i*8:20+(i+1)*8])
		round.ReserveHands[i] = rem8
	}

	return round
}

// DeclareTrump finalizes the Trump suit chosen by Hakem, deals the remaining 8 cards, and starts trick play.
func (r *Round) DeclareTrump(trump card.Suit) {
	r.Trump = trump

	// Distribute remaining 8 cards to each player's hand
	for i := 0; i < 4; i++ {
		fullHand := append(r.Hands[i], r.ReserveHands[i]...)
		r.Hands[i] = card.SortCards(fullHand)
		r.ReserveHands[i] = nil
	}

	r.CurrentTurn = r.Hakem
	r.Current = NewTrick(r.Hakem, trump)
	r.Phase = PhasePlayingTrick
}

// LegalMoves returns all cards the given player can legally play.
func (r *Round) LegalMoves(player PlayerID) []card.Card {
	hand := r.Hands[player]
	if len(hand) == 0 {
		return nil
	}

	// If leading trick, any card in hand is valid
	if r.Current == nil || r.Current.LeadSuit == nil {
		return hand
	}

	lead := *r.Current.LeadSuit
	var followCards []card.Card
	for _, c := range hand {
		if c.Suit == lead {
			followCards = append(followCards, c)
		}
	}

	// Must follow suit if player has at least one card of that suit
	if len(followCards) > 0 {
		return followCards
	}

	// Otherwise void, can play any card (ruff or discard)
	return hand
}

// PlayCard plays a card for the current player.
func (r *Round) PlayCard(p PlayerID, c card.Card) error {
	if r.IsComplete {
		return errors.New("round is already complete")
	}
	if p != r.CurrentTurn {
		return fmt.Errorf("not player %d's turn; expected player %d", p, r.CurrentTurn)
	}

	legal := r.LegalMoves(p)
	if !card.Contains(legal, c) {
		return fmt.Errorf("illegal move: card %s is not permitted", c.String())
	}

	// Remove card from hand
	r.Hands[p] = card.RemoveCard(r.Hands[p], c)

	// Play to current trick
	if err := r.Current.PlayCard(p, c); err != nil {
		return err
	}

	// If trick complete, score it
	if r.Current.IsComplete {
		winner := r.Current.Winner
		team := winner.Team()
		r.TricksWon[team]++
		r.Tricks = append(r.Tricks, r.Current)

		// Check if round won (first to 7 tricks)
		if r.TricksWon[team] >= 7 {
			r.IsComplete = true
			r.WinnerTeam = team

			otherTeam := 1 - team
			if r.TricksWon[otherTeam] == 0 {
				r.IsKot = true
				if r.Hakem.Team() == otherTeam {
					// Non-hakem team kot-ed the Hakem ("Kot-e Hakem" = 3 points)
					r.IsHakemKot = true
					r.PointsAwarded = 3
				} else {
					// Hakem team kot-ed the non-hakem team (2 points)
					r.PointsAwarded = 2
				}
			} else {
				// Normal win
				r.PointsAwarded = 1
			}
			return nil
		}

		// Next trick starts with trick winner
		r.CurrentTurn = winner
		r.Current = NewTrick(winner, r.Trump)
	} else {
		r.CurrentTurn = p.Next()
	}

	return nil
}

// Match represents a multi-round match to 7 game points.
type Match struct {
	MatchScore   [2]int
	Hakem        PlayerID
	CurrentRound *Round
	RoundHistory []*Round
	TargetScore  int
	IsComplete   bool
	WinnerTeam   int
}

func NewMatch(targetScore int) *Match {
	if targetScore <= 0 {
		targetScore = 7
	}
	m := &Match{
		Hakem:       Player0,
		TargetScore: targetScore,
	}
	m.StartNewRound()
	return m
}

// DealRandomHands shuffles standard 52 cards and deals 13 to each player.
func DealRandomHands() [4][]card.Card {
	deck := card.NewDeck()
	deck.Shuffle()

	var hands [4][]card.Card
	for i := 0; i < 4; i++ {
		hand := make([]card.Card, 13)
		copy(hand, deck[i*13:(i+1)*13])
		hands[i] = card.SortCards(hand)
	}
	return hands
}

// ChooseBestTrumpForHakem selects the suit with highest count and rank weight in the 5 initial cards.
func ChooseBestTrumpForHakem(hand []card.Card) card.Suit {
	scores := [4]int{}
	count := [4]int{}

	for _, c := range hand {
		count[c.Suit]++
		scores[c.Suit] += int(c.Rank)
	}

	bestSuit := card.Spades
	bestScore := -1

	for s := card.Spades; s <= card.Clubs; s++ {
		suitScore := count[s]*15 + scores[s]
		if suitScore > bestScore {
			bestScore = suitScore
			bestSuit = s
		}
	}
	return bestSuit
}

// StartNewRound initializes a round in PhaseTrumpSelection with 5 cards dealt to Hakem.
func (m *Match) StartNewRound() {
	m.CurrentRound = NewRoundWithInitial5(m.Hakem)
}

// FinishRound records round score and updates Hakem for the next round.
func (m *Match) FinishRound() {
	if !m.CurrentRound.IsComplete {
		return
	}

	team := m.CurrentRound.WinnerTeam
	m.MatchScore[team] += m.CurrentRound.PointsAwarded
	m.RoundHistory = append(m.RoundHistory, m.CurrentRound)

	if m.MatchScore[team] >= m.TargetScore {
		m.IsComplete = true
		m.WinnerTeam = team
		return
	}

	// In Hokm: if Hakem's team wins, Hakem remains unchanged.
	// If the opposing team wins, Hakem shifts clockwise to Hakem.Next().
	if m.CurrentRound.Hakem.Team() != team {
		m.Hakem = m.Hakem.Next()
	}

	m.StartNewRound()
}
