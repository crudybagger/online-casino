# Board service architecture

The Go board is a **play-credit research demo**. It is not a real-money gambling
platform and must not accept payment credentials or be publicly deployed as one.

## Runtime layers

```text
HTTP transport -> BoardService -> BoardRepository / EventPublisher / Metrics
```

- `http.go` owns versioned HTTP routes, JSON/body validation, structured errors,
  request IDs, response security headers, origin protection, and cookie setup.
- `service.go` owns session lifecycle, commands, settlement orchestration,
  idempotency enforcement, and domain-event publication.
- `board.go` owns in-memory game, wager, and settlement rules.
- `ports.go` defines infrastructure boundaries. No game code imports Kafka,
  Prometheus client packages, or database drivers.
- `adapters.go` contains the current in-memory development adapters.
- `metrics.go` exposes a dependency-free Prometheus text-format endpoint.

## API

| Method | Route | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Process liveness |
| `GET` | `/readyz` | Dependency readiness |
| `GET` | `/metrics` | Prometheus metrics |
| `POST` | `/api/v1/sessions/guest` | Create a guest session |
| `GET` | `/api/v1/board-state` | Read current player/table state |
| `POST` | `/api/v1/bets` | Place one wager; requires `Idempotency-Key` |
| `POST` | `/api/v1/wallet/top-ups` | Add demo credits; requires `Idempotency-Key` |

Legacy `/api/state`, `/api/bet`, and `/api/add` aliases are retained temporarily
for compatibility. New clients must use `/api/v1`.

Errors use this envelope:

```json
{"error":{"code":"ROUND_CLOSED","message":"...","request_id":"..."}}
```

## Production adapter path

`migrations/001_initial.sql` describes the PostgreSQL persistence model. The
future `PostgresBoardRepository` must execute a command and its resulting
`outbox_events` insert in **one database transaction**. A separate dispatcher
then publishes unpublished rows to Kafka and marks them published only after the
producer acknowledges them.

Stable event names are already defined:

- `board.bet.accepted.v1`
- `board.wallet.credited.v1`
- `board.round.settled.v1`

Use `partition_key` as the Kafka message key; table IDs preserve table/round
ordering. Consumers must deduplicate on event `id` and tolerate retries.

## Metrics

`/metrics` currently publishes request counts/duration, accepted/rejected bets,
settled rounds, event publish outcomes, and recently active guests. Replace only
the `Metrics` adapter if a full Prometheus client/registry is introduced.