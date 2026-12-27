#!/usr/bin/env bash
# Measures every model in a fresh container, one after another: parallel runs
# would disturb each other. Run it on an idle machine, it takes about half an hour.
set -euo pipefail
cd "$(dirname "$0")/.."

bench() { docker run --rm -v "$PWD/data:/data:ro" speech-probe bench -runs 5 "$@"; }

models=(whisper-tiny cpp-tiny whisper-base cpp-base whisper-small cpp-small parakeet)
for model in "${models[@]}"; do
  for threads in 1 4 8; do
    bench -model "$model" -threads "$threads"
  done
  bench -model "$model" -threads 4 -input phrases
done
