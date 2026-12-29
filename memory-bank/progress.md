# Verification log

Baseline on 51bf877 passed 11 Python tests, 9 Go tests and the dashboard
build. The three fair demo games generated 200,000 rounds each with seed 42.

## Persistent board release candidate

- Built and ran a non-root image using Docker Compose with three private
  PostgreSQL 17 instances. Applied and replayed migrations, including
  upgrade of an existing sandbox payments database. Restricted runtime
  roles passed the browser flow. Checked wallet balances against the
  credit journal and found no mismatches.
- 31 Go tests passed with the race detector against PostgreSQL, including
  concurrent settlement and retries, rollback, migration drift, shared
  sessions, cross-origin rejection and checkout fulfillment and refunds.
  Tests use synthetic provider keys, signed events and a local SDK double.
  Sandbox and live-mode records are isolated. No outside charges were made.
- Chromium desktop and mobile viewport checks covered registration,
  top-up, wagering, history, logout, login and protected download denial.
  Regression checks include the 11 Python tests, C++ demo and dashboard build.
- The CI workflow passed actionlint. Five deployment resources passed
  Kubernetes 1.34 schema validation. Hosted CI, real merchant access,
  cluster rollout, performance targets and restore drills require separate
  release evidence.
- Restarted the Compose board container after signup and a top-up.
  The same cookie restored the account and 10,900 credit balance. Retrying
  with the original idempotency key preserved that balance. Checkout was
  disabled without provider credentials.
