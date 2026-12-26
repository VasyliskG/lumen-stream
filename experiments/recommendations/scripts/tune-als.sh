#!/usr/bin/env bash
# Chooses the parameters of ALS on the validation part and writes every try to
# results/tuning-als.tsv. The test is never used. There are 28 tries, as many as
# tune.sh makes for the item-based methods.
# Every run needs up to 2 GB of memory; JOBS is how many work at the same time.
# Finished tries stay in data/tuning-als.log, so after a failure the script goes
# on from there. Delete the file after a change of the code.
set -euo pipefail
cd "$(dirname "$0")/.."

data=$PWD/data/${1:-ml-32m}.zip
jobs=${JOBS:-2}
log=$PWD/data/tuning-als.log
touch "$log"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(cd ../../backend && go build -o "$work/receval" ./cmd/receval)

# Arguments: factors, regularization, weight, steps.
measure() {
  set -o pipefail
  grep -P "^$1\t$2\t$3\t$4\t" "$log" && return
  "$work/receval" -data "$data" -validation -method als -threads 4 \
    -factors "$1" -regularization "$2" -weight "$3" -steps "$4" |
    awk -v OFS='\t' -v row="$1 $2 $3 $4" '
      $1 == "NDCG@10" { ndcg[++n] = $2 }
      END { split(row, p, " "); print p[1], p[2], p[3], p[4], ndcg[1], ndcg[2] }' |
    tee -a "$log"
}
export -f measure
export work data log

run() { xargs -P "$jobs" -L 1 bash -c 'measure "$@"' _; }
# The best try; of equal ones the cheapest.
best() { sort -t$'\t' -k5,5gr -k1,1n -k4,4n -k2,2n -k3,3n "$@" | head -n 1; }

for regularization in 10 30 100 300 1000; do
  for weight in 5 10 20 40; do
    echo "64 $regularization $weight 10"
  done
done | run > "$work/first"

read -r _ regularization weight _ < <(best "$work/first")
for factors in 16 32 128 256; do
  echo "$factors $regularization $weight 10"
done | run > "$work/second"

read -r factors _ < <(best "$work/first" "$work/second")
for steps in 5 15 20 30; do
  echo "$factors $regularization $weight $steps"
done | run > "$work/third"

{
  printf 'factors\tregularization\tweight\tsteps\tndcg\tndcgSmallHistory\n'
  sort -n -k2,2 -k3,3 "$work/first"
  sort -n -k1,1 "$work/second"
  sort -n -k4,4 "$work/third"
} > results/tuning-als.tsv
best <(tail -n +2 results/tuning-als.tsv)
