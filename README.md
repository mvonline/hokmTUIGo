# Hokm CLI (Competitive 2v2 Terminal Card Game)

An SSH-based, competitive 2v2 **Hokm** (Persian Trick-Taking Card Game) client and server built in Go with **Charm Wish**, **Bubbletea**, and **Lipgloss**, inspired by the visual polish and ranked systems of `cli.poker`.

---

## Key Architectural Highlights

### 1. Hybrid AI Engine (`ai/engine.go`)
- **Belief State Representation (`BeliefState`)**: Models the imperfect information view of each agent, tracking visible cards, cards played across past and current tricks, remaining trumps in circulation, partner signals, and an opponent void matrix ($4 \times 4$ tracking suits players failed to follow).
- **Information Set Determinization (`Determinizer`)**: Samples plausible hidden distributions of cards among other players respecting card counts and demonstrated void constraints.
- **IS-MCTS Decision Loop (`ISMCTSEngine`)**: Monte Carlo Tree Search across sampled worlds with UCB1 exploration and robust child selection.
- **Reinforcement Learning Feature Representation**: A 336-dimensional state vector ready for DQN, PPO, or Actor-Critic inference via the `InferenceEngine` interface.
- **Adaptive Strategic Heuristics**:
  - *Trump Bleeding / Drawing*: Pulling enemy trumps early when holding trump dominance.
  - *Partner Protection*: Holding back high cards and discarding low trash when partner's lead or trick-winning card is secure.
  - *Third-Hand High & Second-Hand Low*: Classical trick-taking principles adapted to Persian Hokm.
  - *Kot Pressure*: Aggressive line taking when leading 6-0 to secure 2x/3x round score multipliers.

### 2. 2v2 TrueSkill Ranked System (`ranking/trueskill.go`)
- **Bayesian Gaussian Inference**: Every player has a skill distribution $\mathcal{N}(\mu, \sigma^2)$.
- **Team Aggregation**: Computes team skill difference and applies truncated Gaussian belief propagation update factors $V(t)$ and $W(t)$, distributing updates proportional to individual variance.
- **UI Metrics (cli.poker-style)**:
  - `Skill Score`: Conservative rating scaled to competitive score ($1000 - 3000+$).
  - `Confidence Meter`: Visual progress bar $[████████░░]\ 82\%$ based on variance drop.
  - `Provisional Status`: Players with $<10$ games or $<70\%$ confidence display `[PROVISIONAL]`.
  - `Global Leaderboard`: Live rankings benchmarked against AI agents (`RL-Agent-v2 (PPO)`, `ISMCTS-Hard`, `CardCounter-v1`).

### 3. Terminal UI & SSH Server (`tui/menu.go`, `cmd/hokm/main.go`)
- **Main Dashboard**: Sleek dark aesthetic with neon accents, dynamic player card, navigation menu, and bot matchmaking toggles.
- **Card Table View**: 4-seat layout (North, East, West, South) with interactive trick carpet, trump indicator, real-time trick score, and colored card glyphs (`♠`, `♥`, `♦`, `♣`).
- **Dual Mode**: Can be played locally in the terminal or served over SSH using Charm Wish (`ssh user@your-host -p 2222`).

---

## Quick Start

### Running Locally
```bash
go run ./cmd/hokm
```

### Running as an SSH Server
```bash
go run ./cmd/hokm --ssh :2222
```
Then connect from any terminal without installing anything:
```bash
ssh localhost -p 2222
```

### Running Tests
```bash
go test -v ./...
```
