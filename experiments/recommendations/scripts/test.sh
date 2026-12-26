#!/usr/bin/env bash
# Measures all methods on the test, each one against simpler ones, and writes
# results/ and results/by-date/. Arguments: methods, all by default. They run
# one after another, so that the times and the memory in the output are right.
set -euo pipefail
cd "$(dirname "$0")/.."

data=$PWD/data/ml-32m.zip
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(cd ../../backend && go build -o "$work/receval" ./cmd/receval)

declare -A baseline=(
  [popular-recent]=popular
  [item-based]=popular-recent
  [item-based-content]=item-based,popular-recent
  [als]=item-based-content,popular-recent
)
if [[ $# -eq 0 ]]; then
  set -- popular popular-recent item-based item-based-content als
fi
mkdir -p results/by-date
for method in "$@"; do
  for split in user date; do
    output=results/$method.json
    if [[ $split == date ]]; then
      output=results/by-date/$method.json
    fi
    echo "== $method, split by $split"
    "$work/receval" -data "$data" -method "$method" -baseline "${baseline[$method]:-}" -split "$split" -json "$output" 2>&1
  done
done
