#!/usr/bin/env bash
# Runs all checks of quality, four at a time with two threads each. The results do
# not depend on the speed, so they may share the processor. More than an hour.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p data/results

check() { # command model [flags]
  local file
  file=data/results/$(tr ' ' '_' <<<"$*").txt
  docker run --rm -v "$PWD/data:/data:ro" speech-probe "$1" -model "$2" -threads 2 -v "${@:3}" >"$file" 2>&1 || echo "failed: $file"
}
export -f check

{
  for command in words quality; do
    printf "$command %s\n" whisper-small cpp-small parakeet whisper-base cpp-base whisper-tiny cpp-tiny
  done
  printf 'quality %s -vad=false\n' cpp-small parakeet
  printf 'quality %s -part women\n' whisper-small cpp-small parakeet
  printf 'quality parakeet -gain %s\n' -20 -40
  for model in cpp-small parakeet; do
    printf "%s $model -level\n" words quality "quality -part women" silence times | sed 's/ -part women \(.*\)/ \1 -part women/'
  done
  echo 'quality parakeet -gain -20 -level'
  for model in whisper-small cpp-small parakeet whisper-base cpp-base whisper-tiny cpp-tiny; do
    printf "%s $model\n" silence "silence -vad=false" times | sed 's/ -vad=false \(.*\)/ \1 -vad=false/'
  done
} | xargs -P 4 -I{} bash -c 'check {}'
grep -hv '^  ' data/results/*.txt
