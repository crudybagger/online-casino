# Simulation dashboard

React 19 + TypeScript + Vite presentation layer for the casino research reports. It renders `reports/*.json`; it does not simulate rounds or calculate inferential statistics.

## Run

```bash
# from the repository root
make demo             # generate fair reports (also make demo-biased)
make dashboard-dev    # npm ci + Vite dev server on http://localhost:5173
make dashboard-build  # type-check and build into dashboard/dist/
make dashboard-preview
```

The dev server exposes `/api/reports.json` via a small Vite middleware plugin that reads `../reports/*.json` from disk whenever the dashboard refreshes. No restart is needed after a new `run_experiment.sh` or `make demo` run.

The production build emits the same payload as a static asset, `dist/api/reports.json`, so `make dashboard-preview` works without a backend. Rebuild after generating new reports.

## Data flow

```text
simulator (C++) ──► data/*.csv + *.meta.json
                         │
stats (Python) ──────────┴──► reports/*.json ──► /api/reports.json ──► dashboard (React)
```

The client trusts the JSON report shape from `casino-stats analyze`; report fields used by the UI are typed in `src/types.ts`.

## Structure

```text
dashboard/
├── index.html
├── vite.config.ts             # React plugin + reports middleware/static emit
├── src/
│   ├── App.tsx                # data loading, filters, selection, layout
│   ├── types.ts               # report JSON contract used by the UI
│   ├── lib/format.ts          # formatting, experiment labels, RTP domain
│   ├── styles.css             # responsive dark analytics theme
│   └── components/
│       ├── RtpIntervalPlot.tsx    # CI range plot vs configured RTP
│       ├── SessionDonut.tsx       # session outcome distribution (Recharts)
│       ├── ReturnProfileChart.tsx # net return quantiles (Recharts)
│       ├── RiskReturnScatter.tsx  # volatility vs session profit scatter
│       ├── ComparisonTable.tsx    # experiment matrix
│       ├── ModelDetails.tsx       # parameters, notes, provenance
│       ├── KpiCard.tsx            # panel + KPI primitives
│       └── GameIcon.tsx
└── public/favicon.svg
```

## Current interaction model

- Reports are sorted by game (`slots`, `roulette`, `dice`), with fair baselines before bias profiles.
- `slots_fair` is selected initially when present.
- Clicking a sidebar card, RTP interval row, experiment-matrix row, or scatter point updates the selected run.
- Game filter pills restrict every chart and table to that game family.
- **Refresh data** re-fetches `/api/reports.json`.
- An empty `reports/` directory shows a prompt to run `make demo`.
- Runs without `session_metrics` still render round-level panels with an empty session state.

## Adding a new report field

1. Include it in `reports/<name>.json` from the Python stats layer (keep statistical computation there).
2. Extend the matching interface in `src/types.ts`.
3. Add the presentation in the relevant component; do not recalculate RTP or CIs in TypeScript.

## Notes

- Generated `reports/` content is gitignored at the repository root; build output (`dashboard/dist/`) and `node_modules/` are ignored too.
- RNG and game math live only in `simulator/`; statistics and session resampling live only in `stats/`.
- The dashboard is research-facing tooling, not a real-money product surface.
