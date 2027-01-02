#!/usr/bin/env bash
# One part of the tests of the backend. The package httpapi takes more time than all others
# together, so its tests are dealt to all parts but the last, and the last has the other packages.
#
#   scripts/ci/backend-tests.sh <part> <parts>
set -euo pipefail
cd "$(dirname "$0")/../../backend"

part=$1 parts=$2
run=(go test -race -count=1 -coverpkg=./internal/... "-coverprofile=coverage.out")
if ((part == parts)); then
  packages=$(go list ./... | grep -v '/internal/httpapi$')
  mapfile -t packages <<<"$packages"
  exec "${run[@]}" "${packages[@]}"
fi
listed=$(go test -race -coverpkg=./internal/... -list . ./internal/httpapi)
names=$(awk -v part="$part" -v parts="$((parts - 1))" '/^(Test|Example|Fuzz)/ && n++ % parts == part - 1' <<<"$listed" | paste -sd '|')
[[ -n $names ]] || { echo "no tests in part $part" >&2; exit 1; }
exec "${run[@]}" -run "^($names)\$" ./internal/httpapi
