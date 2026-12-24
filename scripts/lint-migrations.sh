#!/usr/bin/env bash
# Checks the migrations of both services with Squawk (scripts/install-tools.sh squawk).
# Only the "Up" parts are checked: rolling back has to drop things.
set -euo pipefail

root=$(git rev-parse --show-toplevel)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cd "$root"
for file in {backend,moderation}/migrations/*.sql; do
  mkdir -p "$work/$(dirname "$file")"
  # Nothing is removed above the marker, so the line numbers stay right.
  sed '/^-- +goose Down/,$d' "$file" >"$work/$file"
done
cd "$work"
"$root/.tools/squawk" --config "$root/.squawk.toml" {backend,moderation}/migrations/*.sql
