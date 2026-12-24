# Research notes: game hyperparameters, player win rates, and house edge

**Snapshot date:** December 2026  
**Method:** targeted review of regulator guidance and peer-reviewed gambling research, plus mathematical modeling. This is not an exhaustive systematic review.

## Scope

This repository studies three questions:

1. Which parameters actually determine game returns and player outcomes?
2. How can outcomes be modeled statistically so results are reproducible and comparable?
3. How do RTP, payout frequency, volatility, and session length interact with house revenue and player-protection metrics?

The simulator also supports deliberate bias/rigging parameters. These are research instruments for studying skewed games, detection methods, and harm mechanics. They are not designed to be hidden or deployed against real players.

## Key findings

### 1. RTP is a fixed, certified property in regulated markets

The **UK Gambling Commission** defines a game's *theoretical RTP* as its designed/advertised RTP and requires live monitoring of *actual RTP*. The acceptable tolerance depends on the game's volatility: it is wide at low sample volume and narrows as play accumulates. For example, the published guidance shows a 95% tolerance of roughly ±4.9% at 50,000 plays versus about ±1.1% at 1,000,000 plays for a volatility-5.6 example. Operators are expected to monitor by game, stake level, channel, and major feature components such as bonus games or progressive jackpots. See [UKGC live RTP monitoring](https://www.gamblingcommission.gov.uk/licensees-and-businesses/guide/live-return-to-player-performance-monitoring-of-games-of-chance).

The **Malta Gaming Authority** lowered the minimum online RTP for repetitive-RNG games from 92% to 85% in 2021. This is a floor example, not a target; current licence conditions should always be checked. See [MGA announcement](https://mga.org.mt/the-mga-streamlines-the-return-to-player-percentage-applicable-to-both-remote-and-land-based-sectors).

Implication for this repo: **game-level RTP and paytable should be versioned, explicit, and separately validated**. Any dynamic or per-player change to odds/RTP is out of scope for the research baseline and should be treated as a high-risk fairness issue.

### 2. Player-protection rules constrain design, not just disclosure

For Great Britain, the online slots technical standards prohibit autoplay, turbo/quick-spin/slam-stop features, simultaneous multi-slot play, and celebrations for returns at or below the stake. They require at least 2.5 seconds between game cycles, display of net position, display of elapsed session time, and no reverse withdrawals. See [UKGC RTS changes summary](https://www.gamblingcommission.gov.uk/consultation-response/online-games-design-and-reverse-withdrawals/ogdrw-annex-1-summary-of-changes-to-rts).

Even in a private research simulator, these are useful guardrails to model because they define which design levers are legitimate and which are harm-enabling "dark patterns."

### 3. Payout frequency and true win rate are different variables

For a round with stake \(s\), gross payout \(W\), and net result \(X = W - s\):

- **RTP:** \(\mathbb{E}[W]/s\)
- **House edge:** \(1 - \text{RTP}\)
- **Payout frequency:** \(P(W > 0)\)
- **Net win rate:** \(P(W > s)\)
- **Sub-stake payout rate:** \(P(0 < W < s)\)

In games with pushes or multi-line/sub-stake returns, `P(W > 0)` can be much larger than the rate at which players actually finish ahead. Reporting only a headline "win frequency" can therefore mislead. Session-level win probability \(P(\sum X_i > 0)\) depends on RTP, volatility, session length, and bankroll, not just spin hit rate.

### 4. Structural features matter as much as headline RTP

A systematic review of 51 experiments found that near misses can motivate continued play and are associated with elevated arousal, while losses disguised as wins (LDWs) are linked to overestimating how much a player is winning. See [Barton et al. (2017)](https://pmc.ncbi.nlm.nih.gov/articles/PMC5663799/).

Implication: near-miss weighting, sub-stake celebratory feedback, and LDW-heavy presentations should be modeled explicitly as **harm mechanics**, not quietly used to "moderate win rate" while preserving a low RTP.

### 5. AI/ML belongs primarily in protection and monitoring

A 2025 systematic review of deep technologies in safer gambling identifies behavioral monitoring, predictive risk modeling, decision support, AI classifiers, limit-setting, and self-exclusion as the main application areas. See [Deep technologies and safer gambling](https://doi.org/10.1016/j.actpsy.2025.106140).

Implication: use predictive models to identify risk and prompt support/limits, not to change certified RTP, paytables, or odds for individual players.

### 6. Evidence gap on "optimal" house edge versus win rate

The targeted review did not find credible peer-reviewed evidence for a universal formula that maximizes long-run operator revenue while setting an "optimal" win rate. Much public discussion of RTP and hit frequency is industry-produced. The defensible approach is to:

- model revenue as a function of handle and effective edge, not edge alone;
- treat player win rate as a distribution across sessions, not a single spin-level number;
- evaluate candidate game designs under fixed RTP and explicit harm/guardrail constraints;
- validate results with reproducible simulation and live-style RTP monitoring.

## Hyperparameter control matrix

| Layer | Parameters | Why it matters | Control in this repo |
|---|---|---|---|
| Core math | RTP, paytable multipliers, symbol/pocket/outcome weights, max win, bet range | Determines expected return and liability | Explicit per-run inputs; saved in metadata |
| Volatility / shape | Standard deviation, skew, jackpot tail, feature frequency, free-spin/multiplier distributions | Drives session swings, ruin risk, and loss tails | Simulator + Python volatility/quantile/session metrics |
| Win-rate presentation | Payout frequency, net win rate, push rate, sub-stake payout rate | Determines player perception and actual session outcomes | Separate metrics with Wilson intervals |
| Integrity | RNG algorithm, seed, entropy, game version, audit trail | Fairness and reproducibility | Deterministic `xoshiro256**` + splitmix64 seed expansion; research only |
| Presentation / harm | Near misses, LDW feedback, spin cadence, autoplay/turbo, celebrations | Can distort perceived wins and encourage excessive play | Planned as explicit research profiles |
| Safeguards | Time/net-position display, stake/loss/time limits, cool-off, self-exclusion | Reduces harm; often mandatory | Planned; session model currently covers bankroll depletion |
| Commercial | Bonuses, wagering, VIP rules, taxes, jackpot funding, payment/fraud costs | Turns gross edge into net revenue; can create harm or abuse | Planned in revenue/NGR model |

## Modeling framework

### Round-level model

For each round \(i\), the simulator emits `(stake, gross_payout, net, outcome)`. Python computes:

- empirical RTP and house edge;
- normal-approximation CI for RTP using per-round return ratios;
- Wilson CIs for payout frequency and net win rate;
- volatility (standard deviation of gross return per unit stake);
- net-return quantiles (`p01`, `p05`, `p50`, `p95`, `p99`);
- sub-stake payout rate, push rate, and zero-payout rate;
- z-score of empirical RTP versus the theoretical RTP from metadata.

### Session-level model

The session module resamples observed round outcomes with replacement for a fixed number of rounds and starting bankroll. It estimates:

- session profit rate \(P(\sum X_i > 0)\);
- bankruptcy/completion rates;
- mean/median/quantile ending net;
- mean rounds played and handle.

This is intentionally simple and will be extended with correlated feature rounds, bet-size escalation, time limits, and behavior rules.

### Revenue and guardrail view

A first-order net revenue identity is:

\[
\text{NGR} \approx \text{handle} \times (1 - \text{RTP}_{\text{effective}})
- \text{bonuses} - \text{taxes} - \text{payment/fraud costs}
- \text{jackpot funding}
\]

Lower RTP raises margin per unit wagered but may reduce handle, increase harm, or fail player-protection constraints. Future work should run constrained sweeps over game profiles to find Pareto fronts between:

- projected NGR,
- session loss tails / bankruptcy risk,
- payout frequency and volatility,
- deceptive-presentation metrics (near-miss and LDW rates).

## What is implemented now

- C++20 simulator with deterministic RNG and three game models: slots, European roulette, dice throw.
- Explicit bias/rigging controls through weights, paytables, and bet-specific options.
- CSV round samples plus JSON metadata; theoretical RTP is derived from the configured model.
- Python statistics package with RTP/volatility/win-rate/session reports.
- Tests for metrics, session behavior, input validation, and CLI output.

## Planned next

1. **Profile manifests** so experiments are declarative and comparable across runs.
2. **Near-miss/LDW presentation modes** and detection/analysis metrics.
3. **Sequential monitoring** (SPRT/CUSUM and fixed-window checks) against theoretical RTP.
4. **Richer session behavior** including limits, loss-chasing proxies, and feature volatility.
5. **TypeScript dashboard** for viewing reports and comparing experiments.
