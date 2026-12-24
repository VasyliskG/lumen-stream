#!/usr/bin/env bash
# Measures every model in a fresh container, one after another: parallel runs
# would disturb each other. Arguments: numbers of threads.
set -euo pipefail
cd "$(dirname "$0")/.."

bench() { docker run --rm -v "$PWD/data:/data:ro" onnx-probe bench "$@"; }

(($#)) || set -- 1 4 8
for threads in "$@"; do
  for precision in float32 int8; do
    bench -model text -precision "$precision" -threads "$threads" -input dataset -runs 300
    bench -model text -precision "$precision" -threads "$threads" -input long -runs 100
    bench -model image -precision "$precision" -threads "$threads" -runs 200
  done
done
