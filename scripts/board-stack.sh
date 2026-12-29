#!/usr/bin/env bash
# The local stack retains its volumes and generated credentials across restarts.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
file=.env.rollroom
if [[ ! -e "$file" ]]; then
  ( set -C
    for name in DB_ADMIN ACCOUNTS GAMES PAYMENTS; do
      password=$(openssl rand -hex 24)
      printf '%s_PASSWORD=%s\n' "$name" "$password"
    done > "$file"
    for name in ACCOUNTS GAMES PAYMENTS; do
      password=$(openssl rand -hex 24)
      printf '%s_RUNTIME=%s\n' "$name" "$password"
    done >> "$file"
  )
fi
compose=(docker compose --env-file "$file")
case ${1:-up} in
  down|ps) exec "${compose[@]}" "$1" ;;
  up) ;;
  *) echo "Usage: $0 [up|down|ps]" >&2; exit 2 ;;
esac
build_args=()
if [[ -n ${BUILD_CA_BUNDLE:-} ]]; then
  build_args+=(--secret "id=proxy_ca,src=$BUILD_CA_BUNDLE")
fi
docker build "${build_args[@]}" -t rollroom-board:dev -f board/Dockerfile .
"${compose[@]}" up -d --wait --wait-timeout 90 accounts games payments
for db in accounts games payments; do
  "${compose[@]}" exec -T "$db" psql -X -v ON_ERROR_STOP=1 -U postgres -d "$db" <<'SQL'
\getenv pass MIGRATION_PASSWORD
\getenv runtime RUNTIME_PASSWORD
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L', 'rollroom_' || current_database(), :'runtime')
 WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='rollroom_' || current_database()) \gexec
SELECT format('CREATE ROLE rollroom LOGIN PASSWORD %L', :'pass')
 WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname='rollroom') \gexec
GRANT CREATE, USAGE ON SCHEMA public TO rollroom;
SQL
done
"${compose[@]}" run --rm --no-deps migrate
"${compose[@]}" up -d --no-deps board
base="http://127.0.0.1:${BOARD_PORT:-8091}"
curl --retry 20 --retry-delay 1 --retry-connrefused --retry-all-errors --max-time 4 -fsS "$base/readyz"
curl --max-time 4 -fsS "$base/api/v1/mode" | grep -q '"accounts":true'
curl --max-time 4 -fsS "$base/" | grep -q 'id="welcome"'
echo "Account board ready on loopback port ${BOARD_PORT:-8091}"
