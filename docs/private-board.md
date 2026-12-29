# Operating the private board

The durable board is a private research service for adult participants.
It supports play credits and optional report checkout (test mode by default) for a research CSV.
It must stay behind a private access boundary. Never route wagering through
Stripe or expose the board as a public casino. Use synthetic data locally.

## Reproducible local flow

From the checkout root, install Docker with Compose v2 and BuildKit, Bash,
OpenSSL, curl and Make. The board test target also needs Go 1.26+ and a C
compiler for the race detector. No Stripe credentials are needed.

```bash
make board-integration
make board-up
python3 -m pip install playwright==1.62.0
python3 -m playwright install chromium
make board-browser
make board-down
```

- The integration target starts a disposable loopback PostgreSQL instance,
  runs Go verification, vet and the race-enabled tests, then stops it.
  To reuse a dedicated test database, export TEST_DATABASE_URL instead.
  Never point it at participant data. The ordinary board-test target skips
  database cases if this variable is absent.
- The stack generates local credentials in a mode-600 ignored file,
  `.env.rollroom`, and uses separate PostgreSQL 17 volumes, logins and
  migration privileges. Keep the file with the volumes. Never share it or
  the expanded Compose config. Only the board publishes a loopback port,
  8091 by default. Override BOARD_PORT consistently for startup and tests.
  Use the numeric loopback address, since browser origins must match.
  A build proxy can supply BUILD_CA_BUNDLE pointing to a trusted PEM bundle.
  This trust bundle is mounted only while Go downloads dependencies.
- Each startup builds the image, waits for databases, provisions roles,
  applies migrations, starts the board and checks readiness, account mode
  and HTML. Run the same command after edits. Down retains all databases.
  The CLI guest server on 8090 is independent and disposable.
- The browser check registers a generated example.invalid participant and
  leaves synthetic history in the local database. Use CHROMIUM_BIN to
  select an installed Chromium. [Stripe sandbox setup](../board/PAYMENTS.md)
  is optional. Forward to the port of the persistent board.
- CI in [verify.yml](../.github/workflows/verify.yml) runs the integration,
  browser, manifest, simulator, statistics and dashboard checks. CI does
  not publish images, grant access or deploy to a cluster.

## Private cluster prerequisites

1. Use a dedicated Kubernetes namespace and a CNI that enforces NetworkPolicy.
   Set up an authenticated, TLS-terminating **private** ingress, size and
   rate limits, per-client account and checkout throttling, and monitoring.
   The Service is ClusterIP only. The policy admits TCP 8080 from namespaces
   labelled `rollroom-access=true`. Reserve that label for trusted ingress and
   monitoring namespaces. Keep metrics internal. Configure DNS, database
   egress, time synchronization and, only for sandbox testing, Stripe egress
   and secure webhook forwarding. Preserve browser Origin headers. Never
   expose the general board to receive webhooks.
2. Provision three empty PostgreSQL databases with backups and verified TLS.
   Restrict each role's CONNECT privilege to its own database. For each,
   provision a schema owner for migrations and a separate, unprivileged
   runtime login or inherited role from this table. Grant schema USAGE to
   the runtime and CREATE to the owner only. Use separate credentials.
   All processes must use the same schema search path for each domain.

   | Secret key | Runtime role | Main records |
   | --- | --- | --- |
   | ACCOUNTS_DATABASE_URL | rollroom_accounts | users, consent, sessions, rate limits |
   | GAMES_DATABASE_URL | rollroom_games | individual rounds, bets, credit journal, outbox |
   | PAYMENTS_DATABASE_URL | rollroom_payments | checkout orders and payment events |

3. From an external secret manager, provision Kubernetes Secrets
   `rollroom-migration` and `rollroom-runtime`. Both require the three URLs
   above and BOARD_PUBLIC_URL (the exact private HTTPS origin, without a
   path). Use owner DSNs in the former and runtime DSNs in the latter.
   Require `postgresql://…/dbname?sslmode=verify-full` with a trusted server
   certificate. For a private CA, mount its bundle in both pods and add
   sslrootcert to each URL. Only the runtime can receive the optional pair
   STRIPE_SECRET_KEY and STRIPE_WEBHOOK_SECRET. Keep STRIPE_MODE set to test
   unless the [merchant gates](../board/PAYMENTS.md) are met. Avoid secrets in Git,
   manifests, CLI arguments and logs. Apply RBAC, encryption at rest and
   rotation. Restart replicas after rotation.
4. Size each database for a maximum of 12 connections per replica plus
   rolling surge, migrations and operator headroom. The example runs two
   replicas with one surge. Load-test polling, large settlements, database
   latency, connection saturation and Argon2 memory under expected traffic.
   Autoscaling limits must respect these budgets. Replica count can be
   changed in deploy/board.yaml. Keep the same game rules during rollouts.

## Release and rollback

After CI passes, build the board image from the reviewed commit, scan and
sign it, and publish it to the approved private registry using your own
release credentials. Supply the immutable registry digest as BOARD_IMAGE
and explicitly select KUBE_CONTEXT and NAMESPACE. No latest-tag rollouts.

```bash
docker build -f board/Dockerfile -t "$REGISTRY/rollroom:$GIT_SHA" .
# After registry publication and digest verification
bash scripts/deploy-board.sh render
bash scripts/deploy-board.sh apply
```

The script checks secrets and performs server-side dry runs. It waits for a
single migration Job with `-migrate -grant-runtime` before applying the
Deployment, Service, disruption budget and ingress policy. It waits for
rollout completion. Ensure only one release runs at a time. After rollout,
verify /healthz, /readyz, /api/v1/mode, the onboarding page and login through
the private ingress. Test session continuity and credit history across
replicas. Use an isolated staging account for provider sandbox checks.

Migration files are ordered lexically inside each domain directory and
checksummed in board_schema. A PostgreSQL advisory lock serializes changes.
Each database commits independently. If one fails, stop rollout, inspect
the Job, correct the cause and rerun. Role grants are repeatable. Never
edit applied files. Ship additive changes first, backfill, and remove old
columns only after all older readers have been retired. For a bad app
release with compatible schema, roll back the Deployment and verify readiness.

```bash
kubectl --context "$KUBE_CONTEXT" -n "$NAMESPACE" rollout undo deployment/rollroom
kubectl --context "$KUBE_CONTEXT" -n "$NAMESPACE" rollout status deployment/rollroom
```

For incompatible data changes, stop writes, use a reviewed forward fix or
restore coordinated points in time, reconcile play ledgers and payment
events and verify user references before resuming. Practice encrypted
backup restoration and confirm agreed recovery objectives before launch.

## Monitoring and launch gates

Alert on readiness failures, sustained route errors, stalled settlements,
unexpected auth throttling, webhook delivery failures and pending checkouts.
Track database replication lag, disk, locks, connection queues and outbox
growth. See [game reconciliation](../board/GAMESDB.md) and
[checkout reconciliation](../board/PAYMENTS.md). The optional external event
dispatcher is outside the request path and is not installed.

Before admitting participants, review privacy, consent, abuse protection,
retention and erasure across databases, identity and recovery requirements,
and incident response. Adult self-attestation is not identity verification.
Neither a passing CI run nor a deployment authorizes public gambling or
live payments. These require separate licensing and provider review.
