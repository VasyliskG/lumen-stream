#!/usr/bin/env bash
# Starts the platform with infra/compose.yaml, as README.md says, and goes through it: rights of
# the containers, headers, limits, moderation, a video from the upload to HLS, migrations.
# Only for CI: it writes into the stack "lumen-stream", which on another computer has real data.
#
#   scripts/check-platform.sh    with SKIP_BUILD=1 the images are already there
set -e
cd "$(dirname "$0")/.."
[[ -n ${CI:-} ]] || { echo "only for CI, it would change the data of the stack lumen-stream" >&2; exit 1; }

work=$(mktemp -d)
current=''
trap 'status=$?; rm -rf "$work"; ((status == 0)) || echo "FAIL $current" >&2' EXIT
step() { current=$1 && echo "--- $1"; }
build=--build
[[ -z ${SKIP_BUILD:-} ]] || build=--no-build

step "Download the images"
scripts/retry.sh docker compose -f infra/compose.yaml pull -q --ignore-buildable
scripts/retry.sh docker pull -q amazon/aws-cli

step "Start the stack"
docker compose -f infra/compose.yaml up -d "$build" --wait --wait-timeout 300

step "Only the web server can be opened, containers have no extra rights"
scripts/check-stack.sh

step "Security headers"
site=http://127.0.0.1:3000
headers() { curl -s -o /dev/null -D - "$@" | tr -d '\r'; }
for path in / /assets/none /api/v1/me; do
  page=$(headers "$site$path")
  grep -q "^Content-Security-Policy: .*script-src 'self';.*frame-ancestors 'none'" <<<"$page"
  grep -q '^X-Content-Type-Options: nosniff' <<<"$page"
  grep -q '^Referrer-Policy: same-origin' <<<"$page"
  if grep -qE "unsafe-|^Strict-Transport-Security" <<<"$page"; then exit 1; fi
done
for path in /media/x /moderation/00000000-0000-0000-0000-000000000000/x/0; do
  headers "$site$path" | grep -q '^Content-Security-Policy: sandbox;'
done
headers -H 'X-Forwarded-Proto: https' "$site/" | grep -q '^Strict-Transport-Security: max-age='

step "Production does not start with the passwords from the repository"
for service in api worker moderation; do
  if log=$(docker compose -f infra/compose.yaml run --rm --no-deps -T -e APP_ENV=production "$service" 2>&1); then
    exit 1
  fi
  grep -q 'POSTGRES_PASSWORD.*public one from .env.example' <<<"$log"
done

step "A forged address does not get around the limit of sign-in"
for i in $(seq 11); do
  status=$(curl -s -o /dev/null -w '%{http_code}' -H "X-Forwarded-For: 9.9.9.$i" -H 'Content-Type: application/json' \
    http://127.0.0.1:3000/api/v1/auth/login -d '{"email":"nobody@example.com","password":"wrong password"}')
done
test "$status" = 429

step "API answers through the web proxy"
body=$(curl -fsS http://127.0.0.1:3000/api/v1/version)
grep -q '"name":"lumen-stream"' <<<"$body"

step "Only files of the build are compressed"
site=http://127.0.0.1:3000
compressed() { curl -fsS -o /dev/null -D - -H 'Accept-Encoding: gzip' "$site$1" | grep -qi '^Content-Encoding: gzip'; }
compressed /
compressed "$(curl -fsS "$site/" | grep -o '/assets/index-[^"]*\.js')"
if compressed /api/v1/videos; then exit 1; fi

step "Sign up and sign in through the web proxy"
auth=http://127.0.0.1:3000/api/v1
curl -fsS -c "$work/jar" -H 'Content-Type: application/json' "$auth/auth/register" \
  -d '{"email":"ci@example.com","password":"long enough password","displayName":"CI"}'
curl -fsS -b "$work/jar" "$auth/me"
docker compose -f infra/compose.yaml exec -T api /api grant-role ci@example.com admin
curl -fsS -b "$work/jar" "$auth/admin/users"

step "Moderation service lets only API keys in"
api=http://127.0.0.1:8090/v1
moderation() { docker compose -f infra/compose.yaml exec -T moderation /moderation "$@"; }
test "$(curl -s -o /dev/null -w '%{http_code}' "$api/thresholds")" = 401
key=$(moderation create-client platform --scopes check,review,configure,admin)
echo "::add-mask::$key"
call() { curl -fsS -H "Authorization: Bearer $key" -H 'Content-Type: application/json' "$@"; }
call "$api/clients" | jq -e '.[0].name == "platform"'
call -X PUT "$api/thresholds" -d '[{"category":"spam","reviewAt":0.5,"rejectAt":0.9}]'
call "$api/thresholds" | jq -e '. == [{"category":"spam","reviewAt":0.5,"rejectAt":0.9}]'
call "$api/rules" -d '{"kind":"stop_word","value":"привіт","action":"reject","isEnabled":true}'
check() { call -H "Idempotency-Key: $1" "$api/checks" -d "{\"items\":[{\"kind\":\"text\",\"text\":\"$2\"}]}"; }
check ci-1 'Добрий день' | jq -e '.verdict == "allow" and .findings == []'
check ci-2 'Ну пpивііт!' | jq -e '.verdict == "reject" and .findings[0].category == "stop_word"' # Latin p
check ci-1 'Ну привіт!' | jq -e '.verdict == "allow"' # the same key returns the first result
image=$(printf '\x89PNG\r\n\x1a\n' | base64)
call -H 'Idempotency-Key: ci-3' "$api/checks" -d "{\"items\":[{\"kind\":\"image\",\"data\":\"$image\"}]}" |
  jq -e '.verdict == "review"'
url=$(call "$api/checks?state=awaiting_decision" | jq -er '.items[0].items[0].imageUrl')
curl -fsS "$url" | cmp - <(base64 -d <<<"$image")

step "Upload a video through the web proxy and process it"
site=http://localhost:3000
call() { curl -fsS -b "$work/jar" -H 'Content-Type: application/json' "$@"; }
sed -i 's/127\.0\.0\.1/localhost/' "$work/jar"
call "$site/api/v1/channels" -d '{"handle":"ci-channel","title":"CI","description":""}'
id=$(call "$site/api/v1/studio/videos" \
  -d '{"title":"CI","description":"","categoryId":1,"tags":[]}' | jq -er .id)
docker compose -f infra/compose.yaml exec -T worker ffmpeg -v error -f lavfi \
  -i testsrc2=size=640x360:rate=25:duration=10 -f mp4 -movflags +frag_keyframe+empty_moov pipe:1 >"$work/file.mp4"
size=$(stat -c %s "$work/file.mp4")
url=$(call "$site/api/v1/studio/videos/$id/upload" \
  -d "{\"contentType\":\"video/mp4\",\"sizeBytes\":$size}" | jq -er .url)
curl -fsS -T "$work/file.mp4" -H 'Content-Type: video/mp4' "$url"
call -X POST "$site/api/v1/studio/videos/$id/upload/complete" | jq -e '.status == "uploaded"'
test "$(curl -s -o /dev/null -w '%{http_code}' "$site/media/videos/$id/source")" = 403
for _ in $(seq 1 60); do
  video=$(call "$site/api/v1/studio/videos/$id")
  [[ $(jq -r .status <<<"$video") =~ ^(uploaded|processing)$ ]] || break
  sleep 2
done
jq -e '.status == "moderation" and .durationMs == 10000' <<<"$video"
curl -fsS -o /dev/null "$(jq -er .thumbnailUrl <<<"$video")"
hls="$site/api/v1/videos/$id/hls"
# The smallest quality comes first, the others are added later.
for _ in $(seq 1 60); do
  master=$(call "$hls/master.m3u8")
  if grep -q '^360.m3u8$' <<<"$master"; then break; fi
  sleep 2
done
grep -q '^360.m3u8$' <<<"$master"
segment=$(grep -m 1 '^http' <<<"$(call "$hls/360.m3u8")")
curl -fsS -o "$work/segment.m4s" "$segment"
grep -q moof "$work/segment.m4s" # a fragment of MP4
test "$(curl -s -o /dev/null -w '%{http_code}' "$hls/360.m3u8")" = 404 # not published

step "PostgreSQL accepts queries"
docker compose -f infra/compose.yaml exec -T postgres psql -U lumen -d lumen -c 'select 1'

step "Migrations apply and roll back"
psql() { docker compose -f infra/compose.yaml exec -T postgres psql -q -U lumen -v ON_ERROR_STOP=1 "$@"; }
for module in backend moderation; do
  psql -d lumen -c "create database check_$module"
  for file in "$module"/migrations/*.sql; do
    sed '/+goose Down/,$d' "$file" | psql -d "check_$module"
  done
  for file in $(printf '%s\n' "$module"/migrations/*.sql | sort -r); do
    sed '1,/+goose Down/d' "$file" | psql -d "check_$module"
  done
done

step "Redis answers"
test "$(docker compose -f infra/compose.yaml exec -T redis redis-cli ping)" = PONG

step "S3 bucket is available"
export AWS_ACCESS_KEY_ID=lumen
export AWS_SECRET_ACCESS_KEY=lumen-dev-secret
export AWS_DEFAULT_REGION=us-east-1
for _ in $(seq 1 30); do
  if docker run --rm --network host -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      amazon/aws-cli --endpoint-url http://127.0.0.1:8333 s3 ls s3://media; then
    exit 0
  fi
  sleep 2
done
exit 1
