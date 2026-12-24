#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 2 ]]; then
  echo "usage: $0 <slots|roulette|dice> <experiment-name> [simulator options...]" >&2
  exit 2
fi

game="$1"
name="$2"
shift 2

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

sim="simulator/build/casino-sim"
if [[ ! -x "$sim" ]]; then
  echo "simulator binary not found; run 'make build' first" >&2
  exit 1
fi

mkdir -p data reports

samples="data/${name}.csv"
meta="data/${name}.meta.json"
json_report="reports/${name}.json"
md_report="reports/${name}.md"

"$sim" "$game" --out "$samples" --meta-out "$meta" "$@"
uv run --project stats casino-stats analyze "$samples" --meta "$meta" \
  --json-out "$json_report" --markdown-out "$md_report"
