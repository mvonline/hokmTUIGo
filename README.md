# Hokm CLI (Competitive 2v2 Terminal Card Game)

An SSH-based, competitive 2v2 **Hokm** (Persian Trick-Taking Card Game) client and server built in Go with **Charm Wish**, **Bubbletea**, and **Lipgloss**, inspired by the visual polish and ranked systems of `cli.poker`.

---

## Key Architectural Highlights

### 1. Hybrid AI Engine (`ai/engine.go`)
- **Belief State Representation (`BeliefState`)**: Models the imperfect information view of each agent, tracking visible cards, cards played across past and current tricks, remaining trumps in circulation, partner signals, and an opponent void matrix ($4 \times 4$ tracking suits players failed to follow).
- **Information Set Determinization (`Determinizer`)**: Samples plausible hidden distributions of cards among other players respecting card counts and demonstrated void constraints.
- **IS-MCTS Decision Loop (`ISMCTSEngine`)**: Monte Carlo Tree Search across sampled worlds with UCB1 exploration and robust child selection.
- **Reinforcement Learning**: A 336-dimensional observation encoder plus a legal-action-masked, shared actor-critic policy for headless self-play training.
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
- **Main Dashboard**: Sleek dark aesthetic with neon accents, dynamic player card, navigation menu, bot matchmaking toggles, live session activity, and a top-three leaderboard preview.
- **Card Table View**: 4-seat layout (North, East, West, South) with interactive trick carpet, trump indicator, real-time trick score, and colored card glyphs (`♠`, `♥`, `♦`, `♣`).
- **Dual Mode**: Can be played locally in the terminal or served over SSH using Charm Wish (`ssh user@your-host -p 2222`).

### 4. Headless Self-Play Training (`cmd/train`, `ai/rl.go`)
- **Fast simulation**: Plays complete Hokm hands without Bubble Tea or terminal rendering.
- **Team learning**: One shared policy acts from each seat's own private hand plus public information; each action receives its team's final result as reward.
- **Safe action selection**: The policy is always masked to legal cards.
- **Checkpointing**: Training writes a JSON model that can be resumed in a later run and loaded by bots with `--model`.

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

### Deploying the SSH/TUI Server

Hokm CLI is a terminal UI delivered over raw SSH. Deploy it to a host that permits a public inbound TCP port, such as a VPS or another TCP-capable platform. Render web services are HTTP-only, so they cannot expose this game's SSH listener to players.

1. Start the service on a non-privileged port:

   ```bash
   go run ./cmd/hokm --ssh :2222
   ```

2. Allow inbound TCP traffic on port `2222` in the host firewall or security group.

3. Tell players to connect with:

   ```bash
   ssh player@your-host -p 2222
   ```

4. Persist `.ssh/hokm_ed25519` on the host's disk or a mounted volume. This prevents the SSH host key from changing after a restart or deployment.

### Train with Headless Self-Play

Start with a short run to verify your machine and create a checkpoint:

```bash
go run ./cmd/train --games 10000 --workers 4 --batch-size 256 --progress-every 1000 --model models/hokm-linear.json
```

Run one million complete self-play hands. Increase `--workers` up to the number of CPU cores available to the process:

```bash
go run ./cmd/train --games 1000000 --workers 12 --batch-size 512 --progress-every 10000 --model models/hokm-linear.json
```

Resume from an existing checkpoint:

```bash
go run ./cmd/train --games 1000000 --workers 12 --resume models/hokm-linear.json --model models/hokm-linear.json
```

Older 336-feature checkpoints are migrated automatically when resumed. The new card-counting and partnership features start with zero weights, so resume training is required for the model to learn them.

### Play Against a Trained Policy

Load a checkpoint for bot turns in the local client or SSH server:

```bash
go run ./cmd/hokm --model models/hokm-linear.json
```

The trained model selects the highest-probability legal card. If inference fails, the bot safely falls back to the existing MCTS player.

### Evaluate a Checkpoint Against MCTS

Evaluate the trained policy as the South/North team against the existing MCTS bot as East/West:

```bash
go run ./cmd/eval --model models/hokm-linear.json --games 10000 --mcts-iterations 160
```

The current trainer uses a compact linear actor-critic baseline. Use this evaluation before replacing the MCTS baseline in competitive play.

### Scheduled RL Improvement

`.github/workflows/rl-self-play.yml` runs every six hours (at minute 17 UTC) and can also be started manually from the GitHub Actions tab. Each run resumes `models/hokm-linear.json`, trains a candidate, evaluates the candidate and accepted checkpoint against the same seeded MCTS benchmark, and commits the candidate only if it does not regress.

The workflow needs the repository setting **Actions → General → Workflow permissions → Read and write permissions** so its `GITHUB_TOKEN` can commit an accepted checkpoint. Scheduled GitHub workflows run from the default branch and can occasionally be delayed during high platform load.

### Running Tests
```bash
go test -v ./...
```
