#!/usr/bin/env bash
# Every number up to the one in the file "manual" needs its steps and the servers they are for.
# Without them a server would stop and nobody would know why.
#
#   infra/update/check-manual.sh [FILE]
set -euo pipefail

file=${1:-$(dirname "$0")/manual}
fail() {
  echo "$file: $*" >&2
  exit 1
}

number=$(grep -m 1 -xE '[0-9]+' "$file") || fail "there is no number"
for ((i = 1; i <= number; i++)); do
  [[ $(grep -cE "^## $i (home|vps|home vps)\$" "$file") == 1 ]] || fail "write one line \"## $i home\", \"## $i vps\" or \"## $i home vps\""
  awk -v wanted="$i" '/^## / { inside = $2 == wanted; next } inside && NF { found = 1 } END { exit !found }' "$file" ||
    fail "number $i has no steps"
done
[[ $(grep -c '^## ' "$file") == "$number" ]] || fail "there are steps with a number above $number"
echo "The steps by hand are described: $number."
