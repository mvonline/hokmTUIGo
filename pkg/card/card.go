package card

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// Suit represents one of the four card suits.
type Suit int

const (
	Spades Suit = iota
	Hearts
	Diamonds
	Clubs
)

func (s Suit) String() string {
	switch s {
	case Spades:
		return "♠"
	case Hearts:
		return "♥"
	case Diamonds:
		return "♦"
	case Clubs:
		return "♣"
	default:
		return "?"
	}
}

func (s Suit) Name() string {
	switch s {
	case Spades:
		return "Spades"
	case Hearts:
		return "Hearts"
	case Diamonds:
		return "Diamonds"
	case Clubs:
		return "Clubs"
	default:
		return "Unknown"
	}
}

// Rank represents standard card ranks (2 through 14/Ace).
type Rank int

const (
	Two   Rank = 2
	Three Rank = 3
	Four  Rank = 4
	Five  Rank = 5
	Six   Rank = 6
	Seven Rank = 7
	Eight Rank = 8
	Nine  Rank = 9
	Ten   Rank = 10
	Jack  Rank = 11
	Queen Rank = 12
	King  Rank = 13
	Ace   Rank = 14
)

func (r Rank) String() string {
	switch r {
	case Two:
		return "2"
	case Three:
		return "3"
	case Four:
		return "4"
	case Five:
		return "5"
	case Six:
		return "6"
	case Seven:
		return "7"
	case Eight:
		return "8"
	case Nine:
		return "9"
	case Ten:
		return "10"
	case Jack:
		return "J"
	case Queen:
		return "Q"
	case King:
		return "K"
	case Ace:
		return "A"
	default:
		return fmt.Sprintf("%d", r)
	}
}

// Card represents a single playing card.
type Card struct {
	Suit Suit
	Rank Rank
}

func New(s Suit, r Rank) Card {
	return Card{Suit: s, Rank: r}
}

func (c Card) ID() int {
	return int(c.Suit)*13 + (int(c.Rank) - 2)
}

func FromID(id int) Card {
	return Card{
		Suit: Suit(id / 13),
		Rank: Rank((id % 13) + 2),
	}
}

func (c Card) String() string {
	return fmt.Sprintf("%s%s", c.Rank.String(), c.Suit.String())
}

// Color returns Lipgloss color appropriate for the card suit.
func (c Card) Color() lipgloss.TerminalColor {
	switch c.Suit {
	case Hearts, Diamonds:
		return lipgloss.Color("#FF4D6D") // Neon crimson
	case Spades:
		return lipgloss.Color("#48CAE4") // Cyan
	case Clubs:
		return lipgloss.Color("#52B788") // Emerald
	default:
		return lipgloss.Color("#E0E1DD")
	}
}

// Styled returns a colored inline string of the card.
func (c Card) Styled() string {
	style := lipgloss.NewStyle().
		Foreground(c.Color()).
		Bold(true)
	return style.Render(c.String())
}

// RenderMiniCard renders a compact 3x3 terminal card box.
func (c Card) RenderMiniCard(selected bool) string {
	borderCol := lipgloss.Color("#4A4E69")
	if selected {
		borderCol = lipgloss.Color("#FFE66D")
	}

	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderCol).
		Foreground(c.Color()).
		Width(5).
		Height(3).
		Align(lipgloss.Center)

	rankStr := c.Rank.String()
	if len(rankStr) == 1 {
		rankStr = rankStr + " "
	}
	content := fmt.Sprintf("%s\n %s \n%s", rankStr, c.Suit.String(), strings.TrimSpace(rankStr))
	return style.Render(content)
}

// RenderCardBox renders a wide, spacious 9x5 card with distinct borders and glow.
func (c Card) RenderCardBox(selected bool, legal bool) string {
	borderCol := lipgloss.Color("#30363D")
	textCol := c.Color()
	bgCol := lipgloss.Color("#161B22")

	if selected {
		borderCol = lipgloss.Color("#FFE66D") // Gold glow
		bgCol = lipgloss.Color("#21262D")
	} else if !legal {
		borderCol = lipgloss.Color("#21262D")
		textCol = lipgloss.Color("#484F58") // Dimmed
	}

	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderCol).
		Foreground(textCol).
		Background(bgCol).
		Width(7).
		Height(3).
		Bold(selected)

	rStr := c.Rank.String()
	if len(rStr) == 1 {
		rStr = rStr + " "
	}
	rRight := strings.TrimSpace(rStr)
	if len(rRight) == 1 {
		rRight = " " + rRight
	}

	content := fmt.Sprintf("%s     \n   %s   \n     %s", rStr, c.Suit.String(), rRight)
	return style.Render(content)
}

// RenderHandCard renders a clean, compact card designed for the 13-card hand tray.
func (c Card) RenderHandCard(selected bool, legal bool) string {
	borderCol := lipgloss.Color("#30363D")
	textCol := c.Color()
	bgCol := lipgloss.Color("#161B22")

	if selected {
		borderCol = lipgloss.Color("#FFE66D") // Gold glow
		bgCol = lipgloss.Color("#2B271A")
	} else if !legal {
		borderCol = lipgloss.Color("#21262D")
		textCol = lipgloss.Color("#484F58") // Dimmed
	}

	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderCol).
		Foreground(textCol).
		Background(bgCol).
		Width(4).
		Height(2).
		Bold(selected)

	rStr := c.Rank.String()
	content := fmt.Sprintf("%-2s%s\n  %2s", rStr, c.Suit.String(), rStr)
	return style.Render(content)
}

// Deck represents standard 52 playing cards.
type Deck []Card

// NewDeck returns a complete 52-card deck.
func NewDeck() Deck {
	deck := make(Deck, 0, 52)
	for s := Spades; s <= Clubs; s++ {
		for r := Two; r <= Ace; r++ {
			deck = append(deck, Card{Suit: s, Rank: r})
		}
	}
	return deck
}

// Shuffle randomizes deck cards using cryptographic or seeded PRNG.
func (d Deck) Shuffle() {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	for i := len(d) - 1; i > 0; i-- {
		j := r.Intn(i + 1)
		d[i], d[j] = d[j], d[i]
	}
}

// SortCards sorts cards by Suit then Rank descending.
func SortCards(cards []Card) []Card {
	sorted := make([]Card, len(cards))
	copy(sorted, cards)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[i].Suit > sorted[j].Suit ||
				(sorted[i].Suit == sorted[j].Suit && sorted[i].Rank < sorted[j].Rank) {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	return sorted
}

// Contains checks if card slice contains target card.
func Contains(cards []Card, target Card) bool {
	for _, c := range cards {
		if c.Suit == target.Suit && c.Rank == target.Rank {
			return true
		}
	}
	return false
}

// RemoveCard removes first instance of card from slice.
func RemoveCard(cards []Card, target Card) []Card {
	res := make([]Card, 0, len(cards))
	removed := false
	for _, c := range cards {
		if !removed && c.Suit == target.Suit && c.Rank == target.Rank {
			removed = true
			continue
		}
		res = append(res, c)
	}
	return res
}
