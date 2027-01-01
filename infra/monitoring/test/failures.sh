#!/usr/bin/env bash
# Breaks the parts one after another and measures how soon the panels and a message show it.
# Every failure must give one message and one more when it is over. Needs vps.sh up.
#
#   failures.sh [video] [tunnel] [worker] [moderation] [database], all of them by default
#
# The database is the last one: for 6 minutes after it smaller messages wait.
set -euo pipefail
source "$(dirname "$0")/lib.sh"
[[ $# -gt 0 ]] || set -- video tunnel worker moderation database

is() { [[ $(number "$1") == "$2" ]]; }
# messages STATUS: the alerts of the messages since the start of the failure
messages() {
  m logs mailbox --since-time="$began" | jq -rR --arg status "$1" \
    'fromjson? | select(.status == $status) | .commonLabels.alertname'
}
came() { [[ -n $(messages "$1") ]]; }
notices() { docker exec lumen-vps journalctl -u lumen-edge --since "$began_vps" -o cat | grep -c "$1" || true; }
noticed() { [[ $(notices "$1") -gt 0 ]]; }
start_clock() {
  began=$(date -u +%Y-%m-%dT%H:%M:%SZ) began_vps=$(docker exec lumen-vps date '+%F %T')
  start=$(now)
}
# once NAME: exactly one message about the failure and one about its end, and nothing else
once() {
  sleep 75 # one more round of the messages
  [[ $(messages firing) == "$1" ]] || fail "messages about the failure: $(messages firing | paste -sd ,)"
  [[ $(messages resolved) == "$1" ]] || fail "messages about the end: $(messages resolved | paste -sd ,)"
}

# stop KIND/NAME COPIES QUERY ALERT WORD: QUERY is the one of the panel, 1 when all is well,
# WORD is in the text of the message
stop() {
  local name=${1#*/} text
  until_ok 60 is "$3" 1 # all is well before the test
  start_clock
  k scale "$1" --replicas=0 >/dev/null
  until_ok 90 is "$3" 0
  echo "$name: red on the panel after $(since "$start") s"
  until_ok 300 came firing
  text=$(m logs mailbox --since-time="$began" | jq -rR 'fromjson? | .alerts[].annotations.summary')
  [[ $text =~ $5 && $text != *'{{'* ]] || fail "the message says: $text"
  echo "$name: the message comes after $(since "$start") s"
  start=$(now)
  k scale "$1" --replicas="$2" >/dev/null
  until_ok 240 is "$3" 1
  echo "$name: green again $(since "$start") s after the repair"
  until_ok 300 came resolved
  echo "$name: the message about the end comes after $(since "$start") s"
  once "$4"
}

service() { echo "clamp_max(max(kube_deployment_status_replicas_available{deployment=\"$1\"}), 1)"; }
for what in "$@"; do
  case $what in
    video)
      sign_up_author author
      head -c 300000 /dev/urandom >"$work/broken"
      start=$(now)
      id=$(upload author "$work/broken")
      shown() { [[ $(lines "video:=\"$id\" _msg:=\"video rejected by processing\" error:*") -gt 0 ]]; }
      until_ok 60 shown
      echo "video: on the panel with its reason after $(since "$start") s"
      ;;
    tunnel)
      until_ok 60 is 'max(up{job="edge"})' 1
      start_clock
      docker exec lumen-vps-home wg-quick down lumen-edge 2>/dev/null
      until_ok 90 is 'max(up{job="edge"})' 0
      echo "tunnel: red on the panel after $(since "$start") s"
      until_ok 200 noticed 'home does not answer: its computer is off or the tunnel is broken'
      echo "tunnel: the VPS reports after $(since "$start") s"
      sleep 100 # longer than the alert about a VPS that is off
      [[ -z $(messages firing) ]] || fail "home has sent the same: $(messages firing)"
      start=$(now)
      docker exec lumen-vps-home wg-quick up lumen-edge 2>/dev/null
      until_ok 200 noticed 'home answers again'
      echo "tunnel: the VPS reports the end after $(since "$start") s"
      [[ $(notices 'home does not answer') == 1 && $(notices 'home answers again') == 1 ]] || fail "the VPS repeats itself"
      # The log of this time was waiting on the disk of the VPS.
      late() { [[ $(lines "server:=vps _msg:\"home does not answer\" _time:>=\"$began\"") -gt 0 ]]; }
      until_ok 120 late
      echo "tunnel: the log of that time has come too"
      ;;
    worker) stop deployment/worker 2 "$(service worker)" 'Сервіс не працює або перезапускається' worker ;;
    moderation) stop deployment/moderation 1 "$(service moderation)" 'Сервіс не працює або перезапускається' moderation ;;
    database) stop statefulset/postgres 1 'min(lumen_web_up) * min(lumen_dependency_up) or vector(0)' 'Сайт не відповідає' 'база даних|API|веб-сервер' ;;
    *) fail "unknown: $what" ;;
  esac
done
