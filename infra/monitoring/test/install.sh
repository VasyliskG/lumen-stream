#!/usr/bin/env bash
# The command of the home server: install, install again, remove, and the platform stays as it is.
# At the end the monitoring works, for the other tests.
#
#   install.sh [once]    "once" only installs it, when another test checks the rest
set -euo pipefail
source "$(dirname "$0")/../../k8s/test/lib.sh"

monitor() {
  VARIANT=ci KUBECTL=$PWD/.tools/kubectl KUBECONFIG=$PWD/infra/k8s/test/kubeconfig infra/monitoring/lumen-monitor "$@"
}
platform() { k get deployments,statefulsets,services,secrets,configmaps,networkpolicies,resourcequotas -o name; }
# Any bot will do: the variant "ci" sends the messages into a pod.
bot() {
  k create namespace monitoring --dry-run=client -o yaml | k apply -f - >/dev/null 2>&1
  k -n monitoring create secret generic telegram --from-literal=token=none --from-literal=chat=1 >/dev/null
}
install() { monitor install >"$work/install" 2>&1 || { tail -20 "$work/install" >&2 && fail "the installation"; }; }

if [[ ${1:-} != once ]]; then
  monitor uninstall >/dev/null # of the last run
  before=$(platform)
  bot
  start=$(now)
  install
  echo "Installed in $(since "$start") s."
  password=$(monitor password)
  [[ ${#password} -ge 20 ]] || fail "the password is short"

  install
  [[ $(monitor password) == "$password" ]] || fail "an update changes the password"
  [[ $(k -n monitoring get configmaps -o name | grep -c -E '/(scrape|log-door|grafana|dashboards)-') == 4 ]] || fail "old settings are left"

  # A host port has no test of its own in the cluster, so the panels are asked as from the house.
  curl -fsS -o /dev/null http://127.0.0.1:30301/login || fail "the panels do not open"

  monitor uninstall >/dev/null
  [[ $(platform) == "$before" ]] || fail "the platform is changed: $(diff <(echo "$before") <(platform))"
  left=$(k get clusterroles,clusterrolebindings,priorityclasses,namespaces,roles,rolebindings -o name | grep monitoring | grep -v "/system:" || true)
  [[ -z $left ]] || fail "left after the removal: $left"
  curl -fsS -o /dev/null "$site/api/v1/videos" || fail "the site does not work"
  echo "An update keeps the password, the removal leaves nothing, the platform is not touched."
fi

# There is no timer for copies here, and without a copy an alert would come after some minutes.
docker exec "$node" sh -c 'mkdir -p /srv/lumen-stream/metrics &&
  echo "lumen_backup_last_success_timestamp_seconds $(date +%s)" >/srv/lumen-stream/metrics/backup.prom
  printf "lumen_update_%s\n" "info{version=\"1234567\"} 1" "installed_timestamp_seconds $(date +%s)" "paused 0" \
    "needs_person 0" >/srv/lumen-stream/metrics/update.prom'
bot
install
if [[ ${1:-} == once ]]; then
  # For 6 minutes after the site was down the alerts about its services say nothing, and before
  # the first numbers it looks down. So these ten minutes are written by hand: all was well.
  k -n monitoring port-forward deployment/victoria-metrics 18428:8428 >/dev/null &
  forward=$!
  until_ok 20 curl -fs http://127.0.0.1:18428/health
  for ((t = $(date +%s) - 600; t <= $(date +%s); t += 15)); do
    printf '%s 1 %s000\n' lumen_web_up "$t" 'lumen_dependency_up{name="postgres"}' "$t" 'lumen_dependency_up{name="redis"}' "$t"
  done | curl -fsS http://127.0.0.1:18428/api/v1/import/prometheus --data-binary @-
  sleep 10 # new numbers are not found at once, and the cache may keep an answer without them
  curl -fsS -X POST -o /dev/null http://127.0.0.1:18428/internal/resetRollupResultCache
  kill $forward
fi
echo "The monitoring works."
