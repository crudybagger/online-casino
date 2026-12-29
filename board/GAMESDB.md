# Game runs and play credits

The board uses a dedicated PostgreSQL database at `GAMES_DATABASE_URL`.
Run `go run . -migrate` from `board/` with all three database URLs configured.
The migrations for this domain are in `migrations/games/`. The service takes
an authenticated account UUID, displays a generated player alias, and creates
a wallet and its initial ledger entry atomically on first use. These credits
are free, have no cash value and cannot be purchased or withdrawn.

## Consistency across replicas

- Each game run has a durable key `(game_id, round_no)`. A partial unique
  index allows only one open round per game. Its deadline uses database time.
  The closed row preserves the outcome, payout rates, participant count and
  total stake. Each player can have one wager per round.
- A bet takes a shared round lock, checks the deadline again when inserting
  the wager and debits only if sufficient credits remain. Top-ups and wagers
  update the wallet, ledger, command record and outbox atomically.
  For retries, use the same operation, body and `Idempotency-Key` of 1–128
  visible ASCII characters. A matching retry returns current state. Changed
  arguments return HTTP 409. This also covers a lost reply after commit.
- Every replica can settle expired rounds. Workers acquire exclusive locks
  with `SKIP LOCKED`, lock participants in UUID order and batch all payouts
  in one transaction. A rollback leaves the round open for a future attempt.
  Only committed outcomes are visible. A process restart resumes overdue
  work and opens a fresh timed round after each settlement.
- Reads use a repeatable-read snapshot. Each table includes the latest 12
  results and at most 100 current bets, including the caller's bet. The
  separate player count covers the full round. Personal history returns up
  to 50 settled wagers. The online count uses a 10-second presence window
  with at most one timestamp update per player every five seconds.

## Operations

Monitor readiness, which fails when an open round is over 30 seconds late.
Investigate database availability, blocked transactions and worker errors.
Keep game IDs, picks and payout rules consistent across replicas. Drain open
wagers before changing rules or retiring a game, as the worker uses the
active registry in `games.go`.

The application records domain events transactionally in `outbox_events`.
External delivery is optional and requires a separate dispatcher. Consumers
must deduplicate by event ID. Monitor disk usage and archive settled history,
ledger and outbox records according to the deployment's retention policy.
Deleting command records can invalidate replay guarantees.

The following reconciliation query should return zero rows.

```sql
SELECT w.user_id, w.balance, coalesce(sum(l.delta), 0) AS journal_total
FROM play_wallets w LEFT JOIN play_ledger l USING (user_id)
GROUP BY w.user_id, w.balance
HAVING w.balance <> coalesce(sum(l.delta), 0);
```

With `TEST_DATABASE_URL` set to a disposable PostgreSQL database that permits
temporary schemas, run `go test -race -count=1 -run '^TestGamesDB' ./...`
from `board/`. Tests cover retries, round closure, rollback on outbox failure,
concurrent settlement, shared-wallet overdraft protection and busy tables.
