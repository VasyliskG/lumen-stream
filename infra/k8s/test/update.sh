#!/usr/bin/env bash
# Replaces api and web under 50 requests a second and then returns to the old version.
# Fails when a request fails.
set -euo pipefail
source "$(dirname "$0")/lib.sh"
images=ghcr.io/vasyliskg/lumen-stream

# The new version of the api shows its name, the new web is the same files.
docker build -q --target api --build-arg VERSION=next -t $images-backend:next backend
docker tag $images-frontend:ci $images-frontend:next
.tools/k3d image import -c lumen-k8s $images-{backend,frontend}:next >/dev/null
version() { curl -fsS $site/api/v1/version | jq -r .version; }
before=$(version)

docker run --rm --network host -e DURATION="${DURATION:-50s}" -v "$PWD/infra/k8s/test/update.js:/update.js:ro" \
  grafana/k6:2.4.0 run --quiet --no-usage-report /update.js >"$work/load" 2>&1 &
load=$!
sleep 5

start=$(now)
k set image deployment/api "api=$images-backend:next"
k set image deployment/web "web=$images-frontend:next"
k rollout status deployment/api --timeout=120s >/dev/null
k rollout status deployment/web --timeout=120s >/dev/null
echo "the new version works after $(since "$start") s"
sleep 12 # the old copies answer for some seconds more, until nginx leaves them
[[ $(version) == next ]] || fail "the old version still answers"

start=$(now)
k rollout undo deployment/api deployment/web
k rollout status deployment/api --timeout=120s >/dev/null
k rollout status deployment/web --timeout=120s >/dev/null
echo "the old version is back after $(since "$start") s"
sleep 12
[[ $(version) == "$before" ]] || fail "the new version still answers"

wait "$load" || true
cat "$work/load"
grep -q ' 0 failed' "$work/load" || fail "requests failed during the update"
