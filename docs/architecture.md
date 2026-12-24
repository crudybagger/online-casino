# Architecture and separation of concerns

## Current data flow

```text
simulator (C++20)                    stats (Python)                       dashboard (TypeScript)
──────────────────                   ──────────────                       ──────────────────────
game configuration
        │
        ▼
weighted RNG sampling  ──►  CSV: round,stake,gross_payout,net,outcome
        │                   JSON: model parameters + theoretical RTP
        │                                   │
        │                                   ▼
        │                         load + validate samples
        │                         round metrics + CIs
        │                         session resampling
        │                         JSON + Markdown reports  ─────────────►  read reports/*.json
        │                                                                  charts, filters,
        │                                                                  comparison matrix
```

The boundary is intentionally strict:

- **C++ owns simulation:** RNG, weighted sampling, paytable/bet evaluation, sample rows, model metadata.
- **Python owns inference and reporting:** it never generates game outcomes or changes model weights. It reads CSV/metadata and computes estimates, intervals, and session behavior.
- **TypeScript owns presentation/orchestration only:** the dashboard reads report JSON and renders/compares it. It must call the simulator/statistics tools rather than reimplementing their math.

## Repository layout

```text
online-casino/
├── simulator/
│   ├── CMakeLists.txt
│   ├── include/casino_sim/rng.hpp    # xoshiro256** + weighted sampler
│   └── src/main.cpp                  # CLI, three game models, CSV/metadata writers
├── stats/
│   ├── pyproject.toml
│   ├── src/casino_stats/
│   │   ├── cli.py                    # analyze command
│   │   ├── io.py                     # CSV/metadata loading + validation
│   │   ├── metrics.py                # RTP, volatility, win rates, tails, CIs
│   │   ├── session.py                # bankroll/session Monte Carlo
│   │   └── report.py                 # JSON + Markdown rendering
│   └── tests/
├── dashboard/                        # React + TypeScript + Vite
│   ├── src/App.tsx                   # data load, filters, selection, layout
│   ├── src/types.ts                  # typed report JSON consumption
│   ├── src/components/               # RTP, session, return, scatter, table, config
│   ├── vite.config.ts                # reports API middleware + build snapshot
│   └── README.md
├── docs/
│   ├── research/                     # findings and source notes
│   ├── game-models.md                # equations and current model definitions
│   └── architecture.md               # this document
├── scripts/
│   └── run_experiment.sh             # C++ simulation -> Python analysis
├── data/                             # generated CSV + metadata (ignored)
├── reports/                          # generated JSON + Markdown (ignored)
└── Makefile
```

## Data contracts

### Sample CSV

Header:

```csv
round,stake,gross_payout,net,outcome
```

- `round`: 1-based round index
- `stake`: integer credits wagered
- `gross_payout`: integer credits returned, including returned stake
- `net`: `gross_payout - stake`
- `outcome`: human-readable outcome detail (symbols, pocket:color, or dice category)

### Metadata JSON

Written by `--meta-out`:

- `game`, `rounds`, `seed`, `stake`
- `theoretical_rtp`, `theoretical_house_edge`
- `theoretical_payout_frequency`, `theoretical_net_win_rate`
- `parameters` (weights, paytable, bet selection, or dice config)
- `observed_total_gross_payout_from_simulator` (sanity/reconciliation only)
- `output`

Python prefers `--expected-rtp` if explicitly supplied, otherwise it reads `theoretical_rtp` from metadata. Mismatches between metadata and CSV rounds/stake are surfaced as report notes.

### Report JSON

Written by `casino-stats analyze` to `reports/<experiment>.json` and consumed by the dashboard:

- `input`: `samples` and `metadata` paths
- `model`: `game`, `rounds`, `seed`, `stake`, `parameters`, and theoretical RTP/house edge/win-rate values
- `round_metrics`: empirical RTP, CI bounds, house edge, volatility, payout/net-win rates with intervals, return quantiles, tail multipliers, totals, and RTP delta/z-score
- `session_metrics` (or `null`): simulated session count, rounds per session, starting bankroll, session profit/loss/flat rates, bankruptcy rate, ending-net quantiles, and mean/median ending net
- `notes`: assumptions and caveats rendered by the dashboard

The TypeScript types in `dashboard/src/types.ts` mirror this contract.

## Dashboard contract

- **Development:** the Vite middleware in `dashboard/vite.config.ts` serves `/api/reports.json` by reading `reports/*.json` on each request (`Cache-Control: no-store`). The **Refresh data** button re-fetches this endpoint.
- **Production:** `vite build` emits a static snapshot at `dashboard/dist/api/reports.json`, so the bundle is self-contained. Rebuild after generating or changing reports.
- **Presentation only:** the dashboard formats and positions values from reports; it does not recompute RTP, confidence intervals, or session behavior. Empty/invalid report files are skipped by the server plugin; an empty reports directory renders a `make demo` prompt.
- **Experiment labels:** current run names are inferred from filenames (for example `slots_fair` → “Slots · Fair”; a run without `fair` in its name is marked as a bias profile). Profile manifests should eventually carry explicit display names and labels.

## Current modeling assumptions

- **Round-level RTP CI:** normal approximation using per-round return ratios; assumes independent, identically distributed rounds and (for aggregate RTP) constant stake.
- **Payout/net-win CIs:** Wilson intervals.
- **Session model:** resamples observed round outcomes with replacement at the median observed stake; stops if the bankroll cannot cover the next stake. This is a stylized model, not a behavioral prediction.
- **RNG:** research-grade deterministic `xoshiro256**`; not a certified production RNG.
- **Outcome bias only:** current "rigging" changes outcome probabilities/paytables explicitly. Presentation effects (near misses, LDW feedback) are not yet modeled.

## Extension points

1. **Profile manifests:** declarative JSON/TOML files describing a run; the orchestrator passes them to the simulator and stats CLI. This will support reproducible sweeps without moving math into Python or TypeScript.
2. **More games:** add a game model module in C++ and a matching CLI branch; statistical code should not need game-specific branches except for optional metadata display.
3. **Presentation/harm modes:** add near-miss/LDW flagging to sample rows and metadata, then compute rates and session effects in Python.
4. **Sequential monitoring:** Python reads ordered sample batches and runs fixed-window and sequential tests (e.g., SPRT/CUSUM) against the known theoretical RTP.
5. **Dashboard evolution:** the read-only report dashboard is implemented; next additions are manifest/sweep views and optional launch controls that invoke the existing C++/Python CLIs while keeping all calculations out of TypeScript.

## Non-goals for this research repo

- Public or real-money deployment.
- Licensing, AML/KYC, payment processing, account systems, or certified RNG integration.
- Jurisdiction-specific compliance certification.
- Per-player adaptive odds/RTP.

If the project moves toward any public or real-money use, the simulation math and presentation should be separated from a production-grade, audited platform built to the target jurisdiction's requirements.
