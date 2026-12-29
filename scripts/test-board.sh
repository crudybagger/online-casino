#!/usr/bin/env bash
# The integration target never silently skips database tests.
set -euo pipefail
cd "$(dirname "$0")/../board"
if [[ -z ${TEST_DATABASE_URL:-} ]]; then
  export POSTGRES_PASSWORD
  POSTGRES_PASSWORD=$(openssl rand -hex 24)
  db=$(docker run --rm -d -e POSTGRES_PASSWORD -p 127.0.0.1::5432 \
    postgres:17-alpine@sha256:84962f84a57fd2e6333de040999ad81cb6497e10bbf428579955fec06c5db325)
  trap 'docker stop "$db" >/dev/null' EXIT
  for _ in {1..60}; do
    if docker exec "$db" pg_isready -q -h 127.0.0.1 -U postgres; then break; fi
    sleep 1
  done
  docker exec "$db" pg_isready -q -h 127.0.0.1 -U postgres
  addr=$(docker port "$db" 5432/tcp)
  export TEST_DATABASE_URL="postgres://postgres:$POSTGRES_PASSWORD@$addr/postgres?sslmode=disable"
fi
go mod verify
go vet ./...
go test -race -count=1 -cover -v ./...
