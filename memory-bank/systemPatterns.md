# Boundaries and decisions

- Use separate PostgreSQL databases for accounts, games and payments. User
  UUIDs bridge them without cross-database writes. Use the games database
  for play-credit entries and settlement so they commit atomically.
- Each game run has its own durable record in the games database. Creating
  a database per short-lived round would make pooling, backups and migrations
  impractical. Scale reads with indexes, then partition history by time as needed.
- Protect each command with the account session and a bounded retry key.
  Lock rows and enforce uniqueness in SQL across replicas. Use separate
  mechanisms for session security, Stripe signatures and browser origin checks.
- Stripe mode is explicit and the order, event, and object must agree.
  Test and live entitlements are separate. No raw card data enters the app. A signed event updates the payment
  ledger and report access. Keep the report outside the static web root.
- Migrations are append-only and applied before rolling out compatible binaries.
  Do not enable a guest fallback after a storage or migration failure.
