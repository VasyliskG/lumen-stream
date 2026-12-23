#!/usr/bin/env bash
# Commit subject format: "DYP-<number>: <summary>", at most 72 characters.
# The issue number links the commit to its task.
set -euo pipefail

subject=$(head -n 1 "$1")

if [[ $subject =~ ^(Merge|Revert|fixup!|squash!)\  ]]; then
  exit 0
fi
if [[ ! $subject =~ ^DYP-[0-9]+:\ [^\ ].*$ ]]; then
  echo "Commit subject must look like \"DYP-67: add git hooks\", got: $subject" >&2
  exit 1
fi
if ((${#subject} > 72)); then
  echo "Commit subject is ${#subject} characters long, the limit is 72." >&2
  exit 1
fi
