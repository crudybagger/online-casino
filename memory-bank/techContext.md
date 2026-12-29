# Technical context

Board builds use Go 1.26+, pgx via database/sql and PostgreSQL 17.
Start in board/ for Go commands. Run go test ./... for unit tests. Set
TEST_DATABASE_URL to an isolated PostgreSQL instance and run go test -race
-count=1 ./... for full integration tests. Each test owns a unique schema.
Never point tests at a deployed database.

Use make test for C++20 and Python 3.12 with uv, make demo for generated
reports and make dashboard-build for Vite/TypeScript under Node 22+.
The standalone dashboard consumes JSON from reports/ and has no access to
board credentials or private payment information.
