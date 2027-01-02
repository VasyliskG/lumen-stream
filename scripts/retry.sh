#!/usr/bin/env bash
# Repeats a command that downloads something, when the network breaks. Not for tests: a test
# that passes only the second time has found something.
#
#   scripts/retry.sh <command> [argument]...
set -euo pipefail

for pause in 5 15 30; do
  ! "$@" || exit 0
  echo "retry.sh: failed, again in $pause s: $*" >&2
  sleep "$pause"
done
exec "$@"
