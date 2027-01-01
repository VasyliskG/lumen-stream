# Helpers of the test scripts: people who use the site as the pages do. Needs curl and jq.
# shellcheck shell=bash
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."

site=http://localhost:${LUMEN_SITE_PORT:-30081}
node=k3d-${LUMEN_CLUSTER:-lumen-k8s}-server-0
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

k() { infra/k8s/test/cluster.sh kubectl "$@"; }
fail() {
  echo "FAIL $*" >&2
  exit 1
}
now() { date +%s%N; }
# since START: seconds with one digit
since() { awk -v ns=$(($(now) - $1)) 'BEGIN { printf "%.1f", ns / 1e9 }'; }

# until_ok SECONDS COMMAND...: repeats the command until it succeeds.
until_ok() {
  local limit=$1 start
  start=$(now)
  shift
  until "$@" >/dev/null 2>&1; do
    (($(now) - start < limit * 1000000000)) || fail "no success in $limit s: $*"
    sleep 0.1
  done
}

# as PERSON METHOD PATH [BODY]: a request to the API. Everybody has an own address,
# so the limits of requests stay on and do not interfere.
as() {
  local person=$1 method=$2 path=$3
  [[ -f $work/$person.address ]] || echo "10.$((RANDOM % 256)).$((RANDOM % 256)).$((RANDOM % 256))" >"$work/$person.address"
  curl -fsS --max-time 10 -b "$work/$person" -c "$work/$person" -X "$method" "$site/api/v1$path" \
    -H "X-Forwarded-For: $(<"$work/$person.address")" -H 'Content-Type: application/json' ${4:+-d "$4"}
}

# sign_up_author PERSON
sign_up_author() {
  local id
  id=$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')
  as "$1" POST /auth/register "{\"email\":\"$id@example.com\",\"password\":\"only for the test cluster\",\"displayName\":\"Автор\"}" >/dev/null
  as "$1" POST /auth/login "{\"email\":\"$id@example.com\",\"password\":\"only for the test cluster\"}" >/dev/null
  as "$1" POST /channels "{\"handle\":\"c$id\",\"title\":\"Канал\",\"description\":\"\"}" >/dev/null
}

# make_video SECONDS SIZE FILE: FFmpeg of the worker draws it.
make_video() {
  k exec deployment/worker -- ffmpeg -v error -f lavfi -i "testsrc2=size=$2:rate=25:duration=$1" \
    -preset ultrafast -f mp4 -movflags +frag_keyframe+empty_moov pipe:1 >"$3"
}

# Signed links have the port from ../ci/kustomization.yaml, a second cluster has another one.
open_link() { curl -fsS --connect-to "localhost:30081:${site#http://}" "$@"; }

# upload PERSON FILE: prints the id of the video
upload() {
  local id url
  id=$(as "$1" POST /studio/videos '{"title":"Перевірка","description":"","categoryId":1,"tags":[]}' | jq -er .id)
  url=$(as "$1" POST "/studio/videos/$id/upload" "{\"contentType\":\"video/mp4\",\"sizeBytes\":$(stat -c %s "$2")}" | jq -er .url)
  open_link -T "$2" -H 'Content-Type: video/mp4' "$url"
  as "$1" POST "/studio/videos/$id/upload/complete" >/dev/null
  echo "$id"
}

status() { as "$1" GET "/studio/videos/$2" | jq -r .status; }
has_status() { [[ $(status "$1" "$2") == "$3" ]]; }

# watch PERSON VIDEO: reads the playlists and the first segment, as the player does
watch() {
  local hls="/videos/$2/hls" list segment
  list=$(as "$1" GET "$hls/master.m3u8" | grep -m 1 '\.m3u8$')
  segment=$(as "$1" GET "$hls/$list" | grep -m 1 '^http')
  open_link -o "$work/segment" "$segment"
  [[ $(head -c 1 "$work/segment") == G ]] # MPEG-TS starts with 0x47
}

# The pods that convert a video now, one line for each FFmpeg.
converting() {
  k get pods -l app=worker -o name | while read -r pod; do
    if k exec "$pod" -- pgrep ffmpeg >/dev/null 2>&1; then echo "$pod"; fi
  done
}
