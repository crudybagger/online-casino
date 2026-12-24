# Online Casino Research & Simulation

A private research sandbox for studying casino game mathematics, outcome bias, player win rates, volatility, session behavior, and house-edge trade-offs.

> **Research only.** This repository is not a certified gambling platform. It uses a research RNG and deliberately supports biased/rigged game configurations for experiments. Do not expose it to the public or use it for real-money play. Any public or real-money deployment would require jurisdiction-specific licensing, legal review, and independently certified RNG/game math.

## Architecture

```text
C++ simulator ──► CSV samples + JSON metadata ──► Python statistics ──► JSON/Markdown reports
   (game math,       (one row per round)              (RTP, volatility,          (human + machine
    RNG, bias)                                         win rates, sessions)       readable results)
                                                                                        │
                                                                                        ▼
                                                                     TypeScript dashboard/UI (later)
```

- **`simulator/` — C++20 simulation engine.** Owns game mechanics, RNG, weighted outcomes, paytable evaluation, and sample generation. It knows nothing about statistical inference.
- **`stats/` — Python statistics package.** Owns descriptive statistics, confidence intervals, session resampling, and report generation. It reads simulator output but never generates game outcomes.
- **`docs/research/` — research baseline.** Hyperparameters, regulatory/player-protection findings, statistical modeling notes, and sources.
- **`docs/game-models.md` — exact current game definitions.** Equations and default parameters for slots, roulette, and dice.
- **`docs/architecture.md` — boundaries and extension plan.** How C++, Python, and future TypeScript fit together.

TypeScript is intentionally not added yet. The planned later layer is an experiment dashboard/UI that reads report JSON; it should not reimplement game math or statistics.

## Quickstart

Requirements: CMake 3.20+, a C++20 compiler, Python 3.11–3.13 (pinned to 3.12), and [`uv`](https://docs.astral.sh/uv/).

```bash
make bootstrap      # configure/build C++ simulator + sync Python environment
make demo           # run 200k fair rounds of slots, roulette, and dice; analyze all three
make test           # build simulator and run Python test suite
make demo-biased    # explicit biased configurations for adversarial/house-edge research
```

Reports are written to `reports/<experiment>.json` and `reports/<experiment>.md`; raw samples and metadata go to `data/`. Both directories are ignored by Git except for `.gitkeep`.

Run any experiment directly:

```bash
./scripts/run_experiment.sh slots slots_fair --rounds 200000 --seed 42 --stake 100
./scripts/run_experiment.sh roulette roulette_red_fair --rounds 200000 --seed 42 --bet red
./scripts/run_experiment.sh dice dice_fair --rounds 200000 --seed 42
```

Manual two-stage execution keeps the separation explicit:

```bash
./simulator/build/casino-sim slots \
  --rounds 200000 --seed 42 --stake 100 \
  --out data/slots_fair.csv --meta-out data/slots_fair.meta.json

uv run --project stats casino-stats analyze \
  data/slots_fair.csv --meta data/slots_fair.meta.json \
  --json-out reports/slots_fair.json --markdown-out reports/slots_fair.md
```

## Current game models

| Game | Default configuration | Theoretical RTP | Theoretical payout frequency | Net win rate |
|---|---|---:|---:|---:|
| Slots | 3 reels, 6 symbols, triple-symbol paytable | 96.0016% | 5.488% | 5.488% |
| European roulette | Single zero, red/black bet | 97.2973% | 48.649% | 48.649% |
| Dice throw | High/low with push on seven, 0.95:1 win profit | 97.9167% | 58.333% | 41.667% |

All games support explicit bias/rigging parameters through the CLI. Biases are recorded in metadata so results remain reproducible and auditable. See [docs/game-models.md](docs/game-models.md) for equations and CLI examples.

## Research focus

The initial research notes cover:

- which game hyperparameters matter: RTP, volatility, payout frequency, net win rate, paytable shape, max win, feature/bonus rates, near-miss/LDW presentation, and platform safeguards;
- why “hit frequency” and “true win rate” must be reported separately;
- how payout shape can change session win probability and loss tails at a fixed RTP;
- how to model house revenue as handle × effective edge minus bonuses, taxes, jackpot funding, and other costs;
- why regulator and player-protection evidence argues against per-player dynamic RTP/odds and deceptive near-miss/LDW mechanics.

See [docs/research/README.md](docs/research/README.md) and [docs/research/sources.md](docs/research/sources.md).

## Near-term roadmap

1. Add CSV/config-driven experiment manifests and batch comparison.
2. Add near-miss and loss-disguised-as-win presentation modes for behavioral-harm simulation.
3. Add variance-reduction methods and sequential RTP monitoring.
4. Add multi-profile sweeps over RTP, volatility, payout frequency, and session guardrails.
5. Add a TypeScript experiment dashboard backed by the JSON reports.
