#!/usr/bin/env bash
# The experiment about films without likes. Argument:
#   tune  tries the parameters on the validation part, results/tuning-cold.tsv
#   test  measures the chosen ones on the test, results/cold.json
# The vectors come from experiments/embeddings/scripts/vectors.sh.
set -euo pipefail
cd "$(dirname "$0")/.."

vectors=$PWD/../embeddings/data/ml-32m
files=
for name in e5-float32-title-genres e5-float32-title e5-float32-title-year-genres e5-float32-title-genres-tags \
  e5-int8-title-genres minilm-float32-title-genres minilm-int8-title-genres; do
  files+=${files:+,}$vectors/$name.vec
done
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(cd ../../backend && go build -o "$work/receval" ./cmd/receval)

case ${1:-} in
  tune) set -- -tune results/tuning-cold.tsv ;;
  test) set -- -als -json results/cold.json ;;
  *) echo "usage: cold.sh tune|test" >&2; exit 1 ;;
esac
"$work/receval" cold -data data/ml-32m.zip -vectors "$files" "$@" 2>&1
