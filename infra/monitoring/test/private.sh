#!/usr/bin/env bash
# People leave their email, password, comment and links in the platform, also in requests with
# errors, and then nothing of it may be in the logs. Needs vps.sh up.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

mark=$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')
email=private$mark@example.com secret=password-$mark text="коментар$mark"
request() { # METHOD PATH [BODY]: any answer is right, also an error
  curl -sS --max-time 10 -b "$work/jar" -c "$work/jar" -X "$1" "$site/api/v1$2" -o "$work/answer" -H "X-Forwarded-For: 10.77.1.1" \
    -H 'Content-Type: application/json' ${3:+-d "$3"}
}
request POST /auth/register "{\"email\":\"$email\",\"password\":\"$secret\",\"displayName\":\"Глядач\"}"
request POST /auth/register "{\"email\":\"$email\",\"password\":\"$secret\",\"displayName\":\"Глядач\"}"
request POST /auth/login "{\"email\":\"$email\",\"password\":\"wrong-$secret\"}"
request POST /auth/login "{\"email\":\"$email\",\"password\":\"$secret\"}"
session=$(awk 'END { print $NF }' "$work/jar")
request GET "/videos?q=search$mark"
video=$(curl -fsS "$site/api/v1/videos" -H 'X-Forwarded-For: 10.77.1.1' | jq -er '.items[0].id')
request POST "/videos/$video/comments" "{\"body\":\"$text\"}"
link=$(curl -fsS "$site/api/v1/videos" -H 'X-Forwarded-For: 10.77.1.1' | jq -r '[.. | strings | select(contains("X-Amz-Signature"))][0]')
signature=$(grep -oE 'X-Amz-Signature=[0-9a-f]+' <<<"$link" | cut -d = -f 2)
[[ ${#session} -ge 20 && -n $signature ]] || fail "no session or no signed link, so the test means nothing"
curl -s -o /dev/null "$link"
curl -s -o /dev/null "${link/thumbnails/nothing}" || true
address=$(docker inspect lumen-vps -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}')
curl -ks -o /dev/null --resolve "edge.test:443:$address" "https://edge.test/media/x?edge-signature=$mark&X-Amz-Signature=$signature"
# The last line of the log: everything above is there by now.
curl -fsS -o /dev/null "$site/end-$mark"
there() { [[ $(lines "_msg:\"end-$mark\"") -gt 0 ]]; }
until_ok 60 there
sleep 5
contains() { lines "* | format \"<_msg> <error> <path> <reason>\" as all | filter all:~$(jq -n --arg text "$1" '$text')"; }
[[ $(contains "nd-$mark") -gt 0 ]] || fail "this search finds nothing at all, so the test means nothing"
for private in "$email" "$secret" "$text" "search$mark" "$session" "$signature" "edge-signature=$mark"; do
  # Every field of every line, also a part of a word.
  found=$(contains "$private")
  [[ $found == 0 ]] || fail "the log has ${private/$mark/...} in $found lines"
done
found=$(lines '_msg:~"[a-z0-9]@example.com" or error:~"[a-z0-9]@example.com"')
[[ $found == 0 ]] || fail "the log has emails in $found lines"
echo "The logs have no emails, passwords, sessions, comments, searches or signed links."
