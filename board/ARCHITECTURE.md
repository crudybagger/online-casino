# Board service architecture

The board is a private research service for play credits. Hosted Stripe
report checkout is isolated from the games. It can unlock the immutable
report in `fair.csv` (seed 42, 200,000 rounds per game) through the authenticated
download API. It cannot grant game credits. Card details stay with Stripe.

## Runtime layers

```text
              ┌─ accounts.go ───────────────── PostgreSQL accounts
HTTP / web ───┼─ BoardAPI ─── gamesdb*.go ──── PostgreSQL games + outbox
              └─ payments*.go / report.go ──── PostgreSQL payments + Stripe
```

- `main.go` selects one mode at startup. The in-memory BoardService,
  BoardRepository and EventPublisher run only for disposable guests.
  All three database URLs enable persistent mode. Partial configurations
  fail startup. Production always requires persistent mode.
- `http.go` embeds the web client, validates JSON and origins, resolves
  identity, and records bounded route metrics. The webhook authenticates
  signed raw bodies independently. All other account-mode POST requests
  require the browser Origin, including legacy aliases.
- [Accounts](ACCOUNTS.md) owns registration, sessions and rate limits.
  The server resolves an opaque account UUID for each request.
- [Game runs](GAMESDB.md) uses row locks and atomic commands in place of
  a serialized board snapshot. Shared game rules are defined in games.go.
  Play-credit journal entries commit with their corresponding operations.
- [Checkout](PAYMENTS.md) holds a separate payments ledger. Access is
  recalculated from order state on each download. User email and game
  activity are never sent to the payment provider.
- [Private deployment](../docs/private-board.md) explains schema rollout,
  runtime grants, TLS, monitoring and recovery.

## API

| Method | Route | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Process liveness |
| `GET` | `/readyz` | Dependency readiness |
| `GET` | `/metrics` | Prometheus metrics |
| `GET` | `/api/v1/mode` | Discover whether accounts are required |
| `POST` | `/api/v1/sessions/guest` | Create a session in guest mode only |
| `GET` | `/api/v1/board-state` | Read current player/table state |
| `POST` | `/api/v1/bets` | Place one wager; requires `Idempotency-Key` |
| `POST` | `/api/v1/wallet/top-ups` | Add demo credits; requires `Idempotency-Key` |

Legacy `/api/state`, `/api/bet`, and `/api/add` aliases are retained temporarily
for compatibility. New clients must use `/api/v1`.

Errors use this envelope:

```json
{"error":{"code":"ROUND_CLOSED","message":"...","request_id":"..."}}
```

## Storage and events

Only SQL files in migrations/accounts, migrations/games and migrations/payments
are applied. The original top-level 001_initial.sql was an unapplied
single-database design sketch. It is excluded from the runner. Start with
empty stores or plan an explicit data conversion for any manual prototype.

The games adapter writes outbox_events with each command and settlement.
An optional external dispatcher can forward the payload, recording published_at
only after acknowledgement. No broker is required for board operation.

Stable event names are already defined:

- `board.bet.accepted.v1`
- `board.wallet.credited.v1`
- `board.round.settled.v1`

Partition by the payload’s `partition_key` to preserve table order. Consumers must deduplicate on event `id` and tolerate retries.

## Metrics

`/metrics` currently publishes request counts/duration, accepted/rejected bets,
settled rounds, event publish outcomes, and recently active players. Replace only
the `Metrics` adapter if a full Prometheus client/registry is introduced.
