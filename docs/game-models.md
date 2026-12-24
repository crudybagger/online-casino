# Game models and bias controls

All games use an integer stake \(s\) in credits per round, gross payout \(W \ge 0\), and net result \(X = W - s\). The simulator emits one CSV row per round; Python computes all reported statistics from those rows.

## Common definitions

- **RTP:** \(\mathbb{E}[W]/s\)
- **House edge:** \(1 - \text{RTP}\)
- **Payout frequency:** \(P(W > 0)\)
- **Net win rate:** \(P(W > s)\)
- **Sub-stake payout rate:** \(P(0 < W < s)\)
- **Volatility:** standard deviation of \(W/s\) per round

Payout frequency and net win rate coincide in the current slot and roulette defaults because those games have no pushes and no sub-stake payouts. They differ for the dice game, which has pushes, and they will differ more once multi-line or feature payouts are added.

## 1. Slots

Model: three independent reels, six symbols, single payline, triple-symbol payouts only.

| Symbol | Default weight | Gross multiplier on triple |
|---|---:|---:|
| Cherry | 32 | 11x |
| Lemon | 24 | 17x |
| Bell | 18 | 28x |
| Bar | 12 | 55x |
| Seven | 8 | 102x |
| Diamond | 6 | 250x |

Let \(p_k = w_k / \sum_j w_j\). With independent reels:

\[
\text{RTP} = \sum_k p_k^3 m_k
\]

\[
P(W > 0) = \sum_k p_k^3
\]

Defaults (weights sum to 100):

- **Theoretical RTP:** `0.960016` (house edge `3.9984%`)
- **Theoretical payout frequency / net win rate:** `0.05488` (5.488%)
- **Theoretical volatility (SD):** `5.971999`
- **Max gross multiplier:** `250x`

CLI options:

- `--symbol-weights W1,...,W6` — replace the weight vector (same vector for each reel).
- `--paytable M1,...,M6` — gross payout multiplier for a triple of each symbol.

Examples:

```bash
# Fair baseline
./simulator/build/casino-sim slots --out data/slots_fair.csv --meta-out data/slots_fair.meta.json

# Lower-RTP profile (RTP 0.862944)
./simulator/build/casino-sim slots --paytable 10,15,25,50,92,225 \
  --out data/slots_low_rtp.csv --meta-out data/slots_low_rtp.meta.json

# Heavily bias toward high-paying symbols.
# This example is player-favorable: RTP rises to 1.227875.
./simulator/build/casino-sim slots --symbol-weights 20,20,20,15,15,10 \
  --out data/slots_high_symbol_biased.csv --meta-out data/slots_high_symbol_biased.meta.json
```

Changing one symbol's weight changes all triple probabilities nonlinearly because the same symbol weights are used on all three reels.

## 2. European roulette

Model: 37 pockets (`0` plus `1–36`). `0` is green; 18 pockets are red and 18 are black.

Per-pocket weights are controlled by `--color-weights red,black,zero` (default `1,1,1`). The total pocket weight is:

\[
T = 18 w_r + 18 w_b + w_z
\]

Bets:

| Bet | Win condition | Gross payout on win | Theoretical RTP |
|---|---|---:|---:|
| `red` | red pocket | 2x stake | \(2 \cdot 18w_r/T\) |
| `black` | black pocket | 2x stake | \(2 \cdot 18w_b/T\) |
| `zero` | pocket 0 | 36x stake | \(36 \cdot w_z/T\) |
| `number` | chosen pocket 0–36 | 36x stake | \(36 \cdot w_{\text{pocket}}/T\) |

Fair defaults (`w_r = w_b = w_z = 1`):

- **Theoretical RTP:** `36/37 = 0.972973` (house edge `2.7027%`)
- **Payout frequency / net win rate (red or black):** `18/37 = 0.486486`
- **Theoretical volatility (SD):** `0.999635`

CLI options: `--bet red|black|zero|number`, `--number N`, `--color-weights r,b,z`.

Examples:

```bash
# Fair red bet
./simulator/build/casino-sim roulette --bet red --out data/roulette_red.csv

# Red-favoring bias: red RTP becomes 0.997361 while black/zero RTP changes too
./simulator/build/casino-sim roulette --bet red --color-weights 1.05,1,1 \
  --out data/roulette_red_biased.csv --meta-out data/roulette_red_biased.meta.json
```

Note: color weights apply per pocket. A straight-up bet on a red number uses the red per-pocket weight, so the same bias mechanism affects those bets.

## 3. Dice throw

Model: a categorical high/low dice game based on two six-sided dice. The default outcome weights `15,6,15` correspond to:

- **Low / lose:** sums 2–6 (15 of 36 combinations)
- **Seven / push:** sum 7 (6 of 36 combinations)
- **High / win:** sums 8–12 (15 of 36 combinations)

Let outcome weights be \((w_L, w_P, w_W)\), total \(T = w_L + w_P + w_W\). A win returns:

\[
W_{\text{win}} = s + \left\lfloor \frac{s \cdot P}{100} \right\rfloor
\]

where \(P\) is `--win-profit-pct` (default `95`, i.e. a 0.95:1 profit or 1.95x gross return). A push returns the stake; a loss returns 0.

\[
\text{RTP} = \frac{w_P \cdot 1 + w_W \cdot (W_{\text{win}}/s)}{T}
\]

Defaults:

- **Theoretical RTP:** `0.979167` (house edge `2.0833%`)
- **Payout frequency:** `(6 + 15)/36 = 0.583333`
- **Net win rate:** `15/36 = 0.416667`
- **Theoretical volatility (SD):** `0.890098`

CLI options: `--outcome-weights lose,push,win`, `--win-profit-pct P`.

Examples:

```bash
# Fair baseline
./simulator/build/casino-sim dice --out data/dice_fair.csv --meta-out data/dice_fair.meta.json

# House-favoring outcome bias: RTP becomes 0.8325
./simulator/build/casino-sim dice --outcome-weights 20,6,14 \
  --out data/dice_house_biased.csv --meta-out data/dice_house_biased.meta.json
```

## Bias / rigging model

Current "rigging" is implemented as explicit probability/paytable parameter changes:

- biased outcome or symbol weights;
- altered paytables;
- altered win profit percentage;
- altered bet selection.

Every run writes its parameters and theoretical RTP into the metadata JSON. Bias is therefore visible and reproducible rather than hidden. Presentation-level mechanisms (near misses, losses disguised as wins, false celebratory feedback) are not implemented yet; they are planned as separate, clearly labeled research profiles.

## RNG

The simulator uses `xoshiro256**` seeded through `splitmix64` expansion. It is deterministic for a given seed and fast enough for large simulation batches, but it is **not** a certified production gambling RNG.
