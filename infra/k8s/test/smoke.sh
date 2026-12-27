#!/usr/bin/env bash
# The short scenario: an author signs in and uploads a video, a guest watches it.
# With two workers two videos are converted at the same time.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

sign_up_author first
sign_up_author second
make_video "${SECONDS_OF_VIDEO:-40}" 1280x720 "$work/file.mp4"
start=$(now)
one=$(upload first "$work/file.mp4")
two=$(upload second "$work/file.mp4")
both() { [[ $(converting | wc -l) == 2 ]]; }
until_ok 60 both
echo "two videos are converted at the same time by $(converting | tr '\n' ' ')"
until_ok 300 has_status first "$one" published
until_ok 300 has_status second "$two" published
echo "both are published after $(since "$start") s"
watch guest "$one" || fail "the first video does not play"
watch guest "$two" || fail "the second video does not play"
echo "OK: signed in, uploaded, converted, checked, watched."
