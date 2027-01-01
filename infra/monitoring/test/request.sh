#!/usr/bin/env bash
# One request of a viewer goes through the gateway, the web server, the api, the worker and the
# moderation service, and all of them write the same number. A broken video shows its reason.
# The tests of the panels need what this script leaves. Needs vps.sh up.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

address=$(docker inspect lumen-vps -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}')
# edge PERSON METHOD PATH: a request through the gateway with the session of the person
edge() {
  curl -ksS --max-time 20 --resolve "edge.test:443:$address" -X "$2" "https://edge.test$3" \
    -b <(sed 's/localhost/edge.test/' "$work/$1") -o /dev/null -w '%{http_code}'
}
# send FILE: uploads it, but the last step goes through the gateway; prints the id
send() {
  local id url code
  id=$(as author POST /studio/videos '{"title":"Моніторинг","description":"","categoryId":1,"tags":[]}' | jq -er .id)
  url=$(as author POST "/studio/videos/$id/upload" "{\"contentType\":\"video/mp4\",\"sizeBytes\":$(stat -c %s "$1")}" | jq -er .url)
  curl -fsS -T "$1" -H 'Content-Type: video/mp4' "$url"
  code=$(edge author POST "/api/v1/studio/videos/$id/upload/complete")
  [[ $code == 2* ]] || fail "the gateway answers $code"
  echo "$id"
}

sign_up_author author
make_video 20 640x360 "$work/video"
head -c 300000 /dev/urandom >"$work/broken"
video=$(send "$work/video")
broken=$(send "$work/broken")
until_ok 120 has_status author "$video" published
until_ok 60 has_status author "$broken" failed

written() { [[ $(lines "$1") -gt 0 ]]; }
until_ok 30 written "CONTAINER_NAME:=\"lumen-edge\" _msg:\"$video/upload/complete\""
number=$(ask "$(jq -n --arg expr "CONTAINER_NAME:=\"lumen-edge\" _msg:\"$video/upload/complete\" | extract \"request=<number>\" from _msg | fields number" \
  '{ refId: "A", datasource: { uid: "logs", type: "victoriametrics-logs-datasource" }, expr: $expr, queryType: "instant" }')" |
  grep -oE '[0-9a-f]{32}' | head -n 1)
for service in 'CONTAINER_NAME:="lumen-edge"' kubernetes.container_name:={web,api,worker,moderation}; do
  until_ok 30 written "$service (request:=\"$number\" or _msg:\"$number\")"
done
echo "The request $number is in the logs of the gateway, web, api, worker and moderation."
until_ok 30 written "video:=\"$broken\" error:* _msg:=\"video rejected by processing\""
echo "The broken video $broken is in the log with its reason."
