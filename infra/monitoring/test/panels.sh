#!/usr/bin/env bash
# Asks Grafana every query of every panel, as a browser does, and fails when one of them has
# an error or no data.
#
#   infra/monitoring/test/panels.sh [PANEL...]   titles of panels that may be empty
set -euo pipefail
source "$(dirname "$0")/lib.sh"

failed=0 checked=0
for file in infra/monitoring/base/grafana/dashboards/*.json; do
  while IFS=$'\t' read -r title query; do
    checked=$((checked + 1))
    answer=$(ask "$query")
    rows=$(jq '[.results[].frames[]?.data.values[0]? | length] | add // 0' <<<"$answer")
    error=$(jq -r '[.results[]?.error // empty] | join("; ")' <<<"$answer")
    [[ -z $error && $rows -gt 0 ]] && continue
    for empty in "$@"; do [[ -n $error || $title != "$empty" ]] || continue 2; done
    echo "FAIL $(jq -r .title "$file") / $title: ${error:-no data}: $(jq -r .expr <<<"$query")" >&2
    failed=1
  done < <(jq -r '.panels[] | .title as $title | .targets[]? | [$title, tojson] | @tsv' "$file" | sed 's/\\\\/\\/g')
done
((checked > 50)) || fail "only $checked queries are found"
[[ $failed == 1 ]] || echo "All $checked queries of the panels return data."
exit "$failed"
