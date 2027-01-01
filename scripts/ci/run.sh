#!/usr/bin/env bash
# Runs the commands of one check from checks.py, line by line until the first failure, and
# writes how long each of them took into the summary of the job.
#
#   COMMANDS=$'first\nsecond' scripts/ci/run.sh
set -euo pipefail

summary=${GITHUB_STEP_SUMMARY:-/dev/null}
printf '| Seconds | Command |\n| --- | --- |\n' >>"$summary"
while IFS= read -r line; do
  line="${line#"${line%%[![:space:]]*}"}"
  [[ -n $line ]] || continue
  echo "::group::$line"
  start=$SECONDS status=0
  # The input is the list itself, so a command must not read it.
  bash -eo pipefail -c "$line" </dev/null || status=$?
  echo "::endgroup::"
  echo "$((SECONDS - start)) s: $line"
  # shellcheck disable=SC2016 # the backquotes are Markdown
  printf '| %d | `%s` |\n' "$((SECONDS - start))" "${line//|/\\|}" >>"$summary"
  if ((status)); then
    echo "::error::failed with $status: $line"
    exit "$status"
  fi
done <<<"$COMMANDS"
