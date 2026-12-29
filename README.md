# Online Casino Research & Simulation

A private research sandbox for studying casino game mathematics, outcome bias, player win rates, volatility, session behavior, and house-edge trade-offs.

> **Research only.** This repository is not a certified gambling platform. It uses a research RNG and deliberately supports biased/rigged game configurations for experiments. Do not expose it to the public or use it for real-money play. Any public or real-money deployment would require jurisdiction-specific licensing, legal review, and independently certified RNG/game math.

## Architecture

```text
C++ simulator ──► CSV samples + JSON metadata ──► Python statistics ──► JSON/Markdown reports
   (game math,       (one row per round)              (RTP, volatility,          │
    RNG, bias)                                         win rates, sessions)       ▼
                                                                     TypeScript dashboard
                                                                     (reads report JSON; charts,
                                                                      filters, comparisons)
```

- **`board/` — private play-credit board.** Go serves the onboarding UI and API. Three PostgreSQL databases hold participant accounts, game runs and payment transactions. Optional Stripe report checkout unlocks an aggregate CSV only.
- **`simulator/` — C++20 simulation engine.** Owns game mechanics, RNG, weighted outcomes, paytable evaluation, and sample generation. It knows nothing about statistical inference.
- **`stats/` — Python statistics package.** Owns descriptive statistics, confidence intervals, session resampling, and report generation. It reads simulator output but never generates game outcomes.
- **`dashboard/` — TypeScript simulation dashboard.** React + Vite app that consumes `reports/*.json` and renders RTP intervals, KPI cards, return profiles, session outcomes, risk/return scatter, and a comparison matrix. It does not reimplement game math or statistical inference.
- **`docs/research/` — research baseline.** Hyperparameters, regulatory/player-protection findings, statistical modeling notes, and sources.
- **`docs/game-models.md` — exact current game definitions.** Equations and default parameters for slots, roulette, and dice.
- **`docs/architecture.md` — boundaries and extension plan.** How C++, Python, and TypeScript fit together.

TypeScript is a presentation layer only: it reads generated report JSON and never recomputes RTP, CIs, or session metrics.

## Quickstart

Requirements: CMake 3.20+, a C++20 compiler, Python 3.11–3.13 (pinned to 3.12), [`uv`](https://docs.astral.sh/uv/), and Node.js 22+ with npm for the dashboard.

```bash
make bootstrap        # configure/build C++ simulator + sync Python environment
make demo             # run 200k fair rounds of slots, roulette, and dice; analyze all three
make demo-biased      # explicit biased configurations for adversarial/house-edge research
make test             # build simulator and run Python test suite
make dashboard-dev    # install dashboard deps and serve at http://localhost:5173
make dashboard-build  # produce a self-contained bundle in dashboard/dist/
make dashboard-preview # preview the production bundle at http://localhost:4173
make board-test       # run board domain and HTTP/API tests (Go 1.26+)
make board-run        # disposable guests on loopback port 8090
make board-up         # account board and three PostgreSQL stores on loopback port 8091
make board-browser    # Playwright smoke test against the running stack
make board-integration # run Go tests under the race detector with PostgreSQL
make board-down       # stop the Compose stack and retain volumes
```

Reports are written to `reports/<experiment>.json` and `reports/<experiment>.md`; raw samples and metadata go to `data/`. Both directories are ignored by Git except for `.gitkeep`. Run `make demo` and/or `make demo-biased` before opening the dashboard.

Run any experiment directly:

```bash
bash ./scripts/run_experiment.sh slots slots_fair --rounds 200000 --seed 42 --stake 100
bash ./scripts/run_experiment.sh roulette roulette_red_fair --rounds 200000 --seed 42 --bet red
bash ./scripts/run_experiment.sh dice dice_fair --rounds 200000 --seed 42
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

## Multiplayer play-credit board

### Persistent account mode

With Docker Compose v2, Make, Bash, curl and OpenSSL, run `make board-up`.
Open port 8091 on 127.0.0.1, register with an email and passphrase,
and confirm the adult and research terms. Each account starts with 10,000
free credits. The profile provides sign-out and, when configured, a Stripe
checkout (test mode by default) for a USD 5 CSV of the three fair baselines. This download
never funds the game wallet. No card information reaches the board.

See [private deployment and verification](docs/private-board.md),
[accounts](board/ACCOUNTS.md), [game storage](board/GAMESDB.md),
[payments](board/PAYMENTS.md) and [project memory](memory-bank/projectbrief.md).
The [older demo manifests](docs/deployment.md) run disposable guests.

### Guest mode

With Go 1.26+ and no database or payment environment variables set, run from the repository root:

```bash
cd board
go test ./...
go run .
```

Open http://127.0.0.1:8090 in a normal and a private browser window to play as two guests. Tabs with the same cookie share a wallet. `BOARD_ADDR` overrides the listen address. Each guest starts with 10,000 play credits. The wallet’s **+** button calls a toy top-up endpoint, with no external payment service. Guests, balances and recent results live in one server process and reset on restart.

The Go server implements the default models in `docs/game-models.md` independently of the research CLI. Each table draws once per deadline for all players. The server validates and debits one bet per player per table per round, then credits gross payouts, even if a player leaves. The browser polls the versioned `GET /api/v1/board-state` endpoint every second; `POST /api/v1/bets` and `POST /api/v1/wallet/top-ups` require an `Idempotency-Key` to make retried commands safe. Legacy `/api/state`, `/api/bet`, and `/api/add` aliases remain temporarily available for existing clients.

The board now has request IDs, structured API errors, origin checks on commands, security headers, graceful shutdown, `GET /healthz`, `GET /readyz`, and a Prometheus-compatible `GET /metrics` endpoint. See [board architecture](board/ARCHITECTURE.md) for mode selection, durability and event handling.

To add a game, register a `Game` in `board/games.go` with its unique ID, rules, stake limits, duration, allowed picks and draw function. The outcome maps winning picks to gross payout percentages (100 for a push). Supply `board/web/<id>.png` for the card. The lobby, room form, shared timer, settlement and history use the registry automatically. Optional result graphics go in `tiles()` in `board/web/app.js`.

## Simulation dashboard

The dashboard in [`dashboard/`](dashboard/) turns the JSON reports into an interactive observatory:

- **Experiment library** — filter by slots, roulette, or dice, and switch between fair baselines and bias profiles.
- **Selected-run header and KPIs** — empirical RTP against the configured model, house edge, payout frequency, net win rate, volatility, session profit rate, and max gross win.
- **RTP vs configured model** — observed RTP with 95% confidence intervals and configured-RTP diamonds across runs.
- **Session outcomes** — share of simulated sessions ending in profit, loss, or flat, plus bankruptcy and mean ending net.
- **Net return profile** — per-round return quantiles in multiples of stake.
- **Risk vs session profit** — scatter of volatility against session profit rate.
- **Experiment matrix and audit view** — side-by-side metrics, active model parameters, method notes, and sample/metadata provenance.

In development the Vite server reads `reports/*.json` on request through `/api/reports.json`, so the **Refresh data** button picks up new runs without restarting. A production build embeds a snapshot at `dashboard/dist/api/reports.json`; rebuild with `make dashboard-build` after generating new reports.

The dashboard expects one JSON report per experiment. It supports reports without `session_metrics` by showing an empty session panel. The intended flow remains: C++ generates samples, Python computes and validates statistics, TypeScript only presents results.

See [docs/architecture.md](docs/architecture.md) for the data contract and [dashboard/README.md](dashboard/README.md) for dashboard-specific notes.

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
5. Extend the dashboard with profile/sweep views and launch controls backed by the C++ and Python CLIs.
