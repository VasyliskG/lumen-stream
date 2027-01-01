#!/usr/bin/env bash
# Makes copies of the databases, breaks the copies and the data, and returns.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

export LUMEN_BACKUP_DIR=$work/backups LUMEN_METRICS_DIR=$work/metrics KUBECTL="$PWD/infra/k8s/test/cluster.sh kubectl"
backup() { infra/k8s/lumen-backup "$@"; }
query() { k exec postgres-0 -- psql -U lumen -d "$1" -qAtX -c "$2"; }
copies() { find "$LUMEN_BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -printf '%f\n' | sort; }
# refuses WORDS COMMAND...: the command fails and says why
refuses() {
  local words=$1
  shift
  if "$@" >"$work/output" 2>&1; then fail "it should have failed: $*"; fi
  grep -q "$words" "$work/output" || fail "no \"$words\" in: $(<"$work/output")"
}

sign_up_author before
refuses 'no copies' backup status
backup daily
daily=$(copies)
backup status
[[ -z $(find "$LUMEN_BACKUP_DIR" -perm /077) ]] || fail "others can read the copies"
written=$(awk '/^lumen_backup_last_success/ { print $2 }' "$LUMEN_METRICS_DIR/backup.prom")
[[ $(($(date +%s) - written)) -lt 300 ]] || fail "the monitoring does not know about the copy"

# A copy for every day of the last 70, one of them twice.
for ((i = 1; i <= 70; i++)); do mkdir "$LUMEN_BACKUP_DIR/$(date -u -d "$i days ago" +%F)_03-30-00-daily"; done
mkdir "$LUMEN_BACKUP_DIR/$(date -u -d '2 days ago' +%F)_02-00-00-daily"
mkdir "$LUMEN_BACKUP_DIR/$(date -u -d '8 days ago' +%F)_12-00-00-hand" "$LUMEN_BACKUP_DIR/$(date -u -d '5 days ago' +%F)_12-00-00-hand"
all=$(copies)

# A failed, a cut and an empty copy are noticed and delete nothing.
broken_kubectl() { # TEXT: what happens to a dump
  printf '#!/usr/bin/env bash\nset -o pipefail\nkubectl=(%q kubectl)\nif [[ " $* " == *" pg_dump "* ]]; then %s; else exec "${kubectl[@]}" "$@"; fi\n' \
    "$PWD/infra/k8s/test/cluster.sh" "$1" >"$work/kubectl"
  chmod +x "$work/kubectl"
}
# shellcheck disable=SC2016 # the texts are for the other script
for how in 'exit 1' '"${kubectl[@]}" "$@" | { head -c 20000; cat >/dev/null; }' '"${kubectl[@]}" "${@/%lumen/postgres}"'; do
  broken_kubectl "$how"
  refuses 'lumen-backup: ' env KUBECTL="$work/kubectl" infra/k8s/lumen-backup daily
  [[ $(copies) == "$all" ]] || fail "a failed copy has changed the old ones: $how"
done

backup daily >/dev/null
expected=$(
  for ((i = 1; i <= 6; i++)); do date -u -d "$i days ago" +%F; done
  # The Sundays before the oldest of the seven days, or that day's week is already there.
  last=$(date -u -d '6 days ago' +%F)
  monday=$(date -u -d "$last -$(($(date -u -d "$last" +%u) - 1)) days" +%F)
  for i in 1 8 15 22; do date -u -d "$monday -$i days" +%F; done
)
kept=$(copies | grep daily | grep -v "^$(date -u +%F)" | cut -d _ -f 1)
[[ $kept == "$(sort <<<"$expected")" ]] || fail "other copies are left: $kept"
[[ $(copies | grep -c "^$(date -u +%F).*daily") == 1 ]] || fail "one copy a day is enough"
[[ $(copies | grep -c hand) == 1 ]] || fail "a copy made by hand stays for a week"
[[ ! -e $LUMEN_BACKUP_DIR/$daily ]] || fail "the older copy of today is left"
echo "OK: 7 days and 4 weeks are left, failed copies delete nothing"

backup now
copy=$(copies | grep hand | tail -n 1)
clients=$(query moderation 'SELECT count(*) FROM clients')
sign_up_author after
query lumen 'DROP TABLE users CASCADE' >/dev/null 2>&1
query moderation 'DELETE FROM clients' >/dev/null
if as before GET /me >/dev/null 2>&1; then fail "the data is not spoiled"; fi

refuses 'nothing is changed' backup restore "$copy" <<<yes
[[ -z $(query lumen "SELECT to_regclass('users')") ]] || fail "it returned without a confirmation"
start=$(now)
backup restore "$copy" <<<"$copy"
echo "the return took $(since "$start") s"
as before GET /me | jq -e '.channelId != null' >/dev/null || fail "the account or its channel is not back"
if as after GET /me >/dev/null 2>&1; then fail "the data is newer than the copy"; fi
[[ $(query moderation 'SELECT count(*) FROM clients') == "$clients" ]] || fail "the client of moderation is not back"
[[ $(k get deployment worker -o jsonpath='{.status.readyReplicas}') == 2 ]] || fail "not all workers are back"
backup status | grep -q '^lumen_before_' || fail "the replaced data is not kept"

# The platform has to work, not only show the old rows.
make_video 5 640x360 "$work/file.mp4"
video=$(upload before "$work/file.mp4")
until_ok 120 has_status before "$video" published
watch guest "$video" || fail "a new video does not play"

printf x | dd of="$LUMEN_BACKUP_DIR/$copy/lumen.dump" bs=1 seek=5000 conv=notrunc status=none
refuses damaged backup check "$copy"
refuses damaged backup restore "$copy" <<<"$copy"
echo "OK: the data is back, a new video works, a damaged copy is refused"
