#!/usr/bin/env bash
# The way of a viewer through the application on an emulator or a phone with adb.
#
#   tests/scripts/stack.sh up && mobile/e2e/run.sh lumen-dev.apk [folder for screenshots]
#
# The phone opens the stack at its own localhost, so the signed links to media, which
# contain this address, work on the phone and on the computer.
set -euo pipefail
apk=$(realpath "$1")
shots=${2:-/tmp/lumen-screenshots}
mkdir -p "$shots"
shots=$(realpath "$shots")
cd "$(dirname "$0")"
app=ua.lumenstream.dev
api=http://localhost:3100/api/v1

flow() {
  echo "== $1"
  # Maestro saves the screenshots into the current folder.
  local file="$PWD/flows/$1.yaml"
  (cd "$shots" && maestro test --no-ansi --debug-output "$shots/debug/$1" "$file")
}
sql() { ../../tests/scripts/stack.sh compose exec -T postgres psql -qAt -U lumen -d lumen -c "$1"; }
language() { adb shell cmd locale set-app-locales "$app" --locales "$1"; }

# What the phone saw, for the case that a flow fails.
finish() {
  adb logcat -d >"$shots/phone.log" || true
  adb exec-out screencap -p >"$shots/last.png" || true
  grep -E 'ReactNativeJS|AndroidRuntime|FATAL' "$shots/phone.log" | tail -60 || true
}
trap finish EXIT

node seed.ts
adb reverse tcp:3100 tcp:3100
adb install -r "$apk"
adb shell pm clear "$app" # also forgets the language, so it goes first
language uk-UA

flow watch
# What the site shows to the same viewer. The application was left with the Home button.
token=$(curl -fsS -H 'Content-Type: application/json' "$api/auth/token" \
  -d '{"email":"mobile-viewer@example.com","password":"only for the test stack","deviceName":"check"}' | jq -er .token)
sleep 2
history=$(curl -fsS -H "Authorization: Bearer $token" "$api/history")
jq -c '.items[] | {title: .video.title, views: .video.viewCount, positionMs, isFinished}' <<<"$history"
jq -e '.items | length == 1 and .[0].positionMs >= 10000 and .[0].video.viewCount == 1' <<<"$history" >/dev/null
video=$(jq -er '.items[0].video.id' <<<"$history")
before=$(jq -er '.items[0].positionMs' <<<"$history")

flow history
sleep 2
history=$(curl -fsS -H "Authorization: Bearer $token" "$api/history")
jq -c '.items[] | {title: .video.title, views: .video.viewCount, positionMs, isFinished}' <<<"$history"
# The second viewing went on from the first one and did not count as another view.
jq -e --argjson before "$before" \
  '.items[0] | (.isFinished or .positionMs >= $before) and .video.viewCount == 1' <<<"$history" >/dev/null

flow probe
adb logcat -c
try() { # name x1 y1 x2 y2 ms
  adb shell log -t REELTEST "$1"
  adb shell input swipe "$2" "$3" "$4" "$5" "$6"
  sleep 4
}
for _ in 1 2 3; do try long-up 432 1700 432 300 300; done
for _ in 1 2 3; do try long-down 432 400 432 1700 300; done
for _ in 1 2 3; do try short-up 540 1400 540 700 150; done
for _ in 1 2 3; do try short-down 540 700 540 1400 150; done
adb shell log -t REELTEST maestro
flow probe-swipes
adb logcat -d | grep -E 'REEL' | cut -c1-160
exit 1
sleep 2
history=$(curl -fsS -H "Authorization: Bearer $token" "$api/history")
jq -c '.items[] | {title: .video.title, isShort: .video.isShort, positionMs, isFinished}' <<<"$history"
# Three moves through the feed: four videos were watched, and one of them is liked.
jq -e '[.items[] | select(.video.isShort)] | length >= 4' <<<"$history" >/dev/null
likes=$(sql "SELECT count(*) FROM likes JOIN videos ON videos.id = video_id WHERE is_short")
[[ $likes == 1 ]] || { echo "short videos have $likes likes, not 1" >&2; exit 1; }

adb shell cmd uimode night yes
adb shell settings put system font_scale 1.5
language en-US
flow dark
adb shell cmd uimode night no
adb shell settings put system font_scale 1.0
language uk-UA

# An open application would notice it at once, and the notice would not outlive the restart.
adb shell am force-stop "$app"
sql "DELETE FROM sessions"
flow closed
sql "UPDATE videos SET status = 'rejected' WHERE id = '$video'"
flow hidden

adb reverse --remove tcp:3100
flow offline
flow settings

# The key of the session is in no log and in no file that can be read without the phone.
if adb logcat -d | grep -F 'Bearer '; then
  echo 'The log of the phone has a key' >&2
  exit 1
fi
