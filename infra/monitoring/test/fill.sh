#!/usr/bin/env bash
# What the panels show on a real site and the other tests do not leave: a bot, a file through
# the cache, errors of the server, a long conversion. The numbers of the moderation models and
# the time of a copy are written by hand, because neither the models nor the timer are here.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

address=$(docker inspect lumen-vps -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}')
path=/media/videos/none/a.ts expires=$(($(date +%s) + 3600))
signature=$(printf '%s\n%s' "$path" "$expires" |
  openssl dgst -sha256 -hmac 'only for the tests of the monitoring' -binary | basenc --base64url | tr -d '=')
curl -ks -o /dev/null --resolve "edge.test:443:$address" "https://edge.test$path?edge-expires=$expires&edge-signature=$signature"
# An own address for the bot: the gateway blocks it for an hour.
docker run --rm --network "${node%-server-0}" --add-host "edge.test:$address" alpine:3.23 sh -c \
  'for i in $(seq 45); do wget -q -T 2 --no-check-certificate -O /dev/null https://edge.test/wp-login.php; done' >/dev/null 2>&1 || true

docker exec "$node" sh -c 'mkdir -p /srv/lumen-stream/metrics &&
  echo "lumen_backup_last_success_timestamp_seconds $(date +%s)" >/srv/lumen-stream/metrics/backup.prom'

# Without the database the api answers with an error of the server.
k scale statefulset/postgres --replicas=0 >/dev/null
errors() {
  curl -s -o /dev/null -m 5 "$site/api/v1/videos" || true
  [[ $(number 'sum(increase(lumen_http_requests_total{status=~"5.."}[10m]))') -gt 0 ]]
}
until_ok 60 errors
k scale statefulset/postgres --replicas=1 >/dev/null
k rollout status statefulset/postgres --timeout=120s >/dev/null
until_ok 60 curl -fsS -o /dev/null "$site/api/v1/videos"

m port-forward deployment/victoria-metrics 18428:8428 >/dev/null &
forward=$!
until_ok 20 curl -fs http://127.0.0.1:18428/health
curl -fsS http://127.0.0.1:18428/api/v1/import/prometheus --data-binary @- <<'END'
moderation_model_memory_bytes{analyzer="toxicity"} 400000000
moderation_analysis_seconds_bucket{analyzer="toxicity",result="done",vmrange="1.000e-01...1.136e-01"} 1
END
sleep 20
echo 'moderation_analysis_seconds_bucket{analyzer="toxicity",result="done",vmrange="1.000e-01...1.136e-01"} 9' |
  curl -fsS http://127.0.0.1:18428/api/v1/import/prometheus --data-binary @-
kill $forward

sign_up_author author
make_video 240 1280x720 "$work/long"
upload author "$work/long" >/dev/null
busy() { [[ $(number 'count(lumen_conversion_running_seconds)') -gt 0 ]]; }
until_ok 60 busy
echo "The panels have something to show."
