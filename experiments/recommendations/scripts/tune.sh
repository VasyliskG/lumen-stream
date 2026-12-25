#!/usr/bin/env bash
# Chooses the parameters of the item-based methods on the validation part and
# writes every try to results/tuning.tsv. The test is never used.
# Every run needs up to 2.3 GB of memory; JOBS is how many work at the same time.
set -euo pipefail
cd "$(dirname "$0")/.."

data=$PWD/data/${1:-ml-32m}.zip
jobs=${JOBS:-2}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(cd ../../backend && go build -o "$work/receval" ./cmd/receval)

# Arguments: neighbours, shrinkage, weight of the content.
measure() {
  set -o pipefail
  "$work/receval" -data "$data" -validation -method item-based-content -threads 4 \
    -neighbours "$1" -shrinkage "$2" -content "$3" |
    awk -v OFS='\t' -v row="$1 $2 $3" '
      $1 == "NDCG@10" { ndcg[++n] = $2 }
      END { split(row, p, " "); print p[1], p[2], p[3], ndcg[1], ndcg[2] }'
}
export -f measure
export work data

{
  for neighbours in 50 100 200 400 800; do
    for shrinkage in 0 5 20 100; do
      echo "$neighbours $shrinkage 0"
    done
  done
} | xargs -P "$jobs" -L 1 bash -c 'measure "$@"' _ > "$work/first"

read -r neighbours shrinkage _ < <(sort -t$'\t' -k4,4gr -k1,1n -k2,2n "$work/first")
for content in 0.02 0.05 0.1 0.2 0.3 0.4 0.5 0.7; do
  echo "$neighbours $shrinkage $content"
done | xargs -P "$jobs" -L 1 bash -c 'measure "$@"' _ > "$work/second"

{
  printf 'neighbours\tshrinkage\tcontentWeight\tndcg\tndcgSmallHistory\n'
  sort -n -k1,1 -k2,2 "$work/first"
  sort -n -k3,3 "$work/second"
} > results/tuning.tsv
sort -t$'\t' -k4,4gr results/tuning.tsv | head -n 1
