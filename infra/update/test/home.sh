#!/usr/bin/env bash
# The home server updates itself from a small GitHub: good and bad versions, a power cut, a
# pause, steps by hand. Uses its own cluster next to the one of the other tests.
#
#   infra/update/test/home.sh         about 20 minutes, needs make tools
#   infra/update/test/home.sh 1|2     only a half: 1 is ordinary and bad versions, 2 is the rest
#   infra/update/test/home.sh down    after a failure everything stays for a look
set -euo pipefail
export LUMEN_CLUSTER=lumen-update LUMEN_SITE_PORT=${LUMEN_SITE_PORT:-30082} LUMEN_PANELS_PORT=${LUMEN_PANELS_PORT:-30302}
source "$(dirname "$0")/lib.sh"

down() {
  docker rm -fv "$server" "$github" "$registry" >/dev/null 2>&1 || true
  infra/k8s/test/cluster.sh down >/dev/null 2>&1 || true
}
down
[[ ${1:-} != down ]] || exit 0
part=${1:-}

printf 'mirrors:\n  ghcr.io:\n    endpoint: ["http://%s:5000"]\n' "$registry" >"$work/registries.yaml"
LUMEN_REGISTRIES=$work/registries.yaml infra/k8s/test/cluster.sh up >"$work/up" 2>&1 || fail "$(tail -n 30 "$work/up")"
start_github "k3d-$LUMEN_CLUSTER"
place=$(docker port "$registry" 5000)/${images#*/}

# publish [SERVICE]: images of $new; every version has its own, and the Dockerfile from the input
# replaces the one of SERVICE
publish() {
  local service
  [[ -z ${1:-} ]] || cat >"$work/Dockerfile"
  for service in backend worker moderation frontend; do
    if [[ $service == "${1:-}" ]]; then
      docker build -q -t "$place-$service:$new" - <"$work/Dockerfile" >/dev/null
    else
      printf 'FROM %s-%s:ci\nLABEL version=%s\n' "$images" "$service" "$new" | docker build -q -t "$place-$service:$new" - >/dev/null
    fi
    docker push -q "$place-$service:$new" >/dev/null
  done
}
# good TEXT: a version that works
good() {
  echo "$1" >"$source/backend/change"
  commit "$1"
  publish
  ci success
}
# strange_api COMMANDS: a shell before the real api
strange_api() { printf 'FROM alpine:3.23\nCOPY --from=%s-backend:ci /api /api\nUSER 65532:65532\nENTRYPOINT ["/bin/sh", "-c", "%s", "sh"]\n' "$images" "$1"; }
runs_image() { [[ $(k get deployment "$1" -o jsonpath='{.spec.template.spec.containers[0].image}') == *"$(on "sed -n 's/^$2 //p' /var/lib/lumen-update/releases/$3/images")" ]]; }
pods() { k get pods -l 'app in (api,worker,moderation,web)' --field-selector status.phase=Running -o name | sort; }
catalog() { curl -fsS --max-time 2 -H "X-Forwarded-For: 10.8.$((RANDOM % 256)).$((RANDOM % 256))" "$site/api/v1/videos"; }
metric() { on "sed -n 's/^$1 //p' /srv/lumen-stream/metrics/update.prom"; }

# --- The version that is already there
commit "the first version"
docker build -q --target api --build-arg VERSION="$new" -t "$images-backend:ci" backend >/dev/null
publish
ci success
k set image deployment/api "api=$images-backend:$new" >/dev/null
k rollout status deployment/api --timeout=120s >/dev/null
k create namespace monitoring >/dev/null
k -n monitoring create secret generic telegram --from-literal=token=none --from-literal=chat=1 >/dev/null

docker run -d --name "$server" --privileged --cgroupns private --network "k3d-$LUMEN_CLUSTER" --tmpfs /run --tmpfs /tmp \
  -v /var/run/docker.sock:/docker.sock -v "$(realpath .tools/kubectl):/opt/kubectl:ro" lumen-update-test >/dev/null
sed -e "s|server: .*|server: https://$node:6443|" -e 's|certificate-authority-data: .*|insecure-skip-tls-verify: true|' \
  infra/k8s/test/kubeconfig | on 'umask 077; cat >/etc/kubeconfig'
# The same words as on the real server.
on 'cat >/usr/local/bin/k3s; chmod +x /usr/local/bin/k3s; systemctl disable -q --now docker.socket docker || true' <<END
#!/bin/sh
what=\$1 && shift
case \$what in
  kubectl) exec /opt/kubectl --kubeconfig /etc/kubeconfig "\$@" ;;
  crictl) exec docker -H unix:///docker.sock exec -i $node crictl "\$@" ;;
esac
END
docker cp -q "$source" "$server:/src"
settings ROLE=home "SITE=http://$node:30080" VARIANT=ci CHECK_SECONDS=15 READY_TIMEOUT=45s

clock=$(now)
says 'no copies of the databases' on '/src/infra/update/lumen-update install home'
on '/src/infra/k8s/lumen-backup install' >/dev/null
says "Installed: ${new:0:7}" on '/src/infra/update/lumen-update install home'
on 'systemctl is-enabled -q lumen-update.timer && systemctl stop lumen-update.timer
  printf "[Timer]\nOnBootSec=\nOnBootSec=15s\n" | install -D /dev/stdin /etc/systemd/system/lumen-update.timer.d/test.conf'
base=$new good_version=$new
ok "installed with the version that works"

if [[ $part != 2 ]]; then
# --- Nothing to do
before=$(pods)
echo red >"$source/backend/change"
commit "a version with a red CI"
ci failure
ci success pull_request
ci success push other
says 'is the newest version' update now
echo text >"$source/docs/text.md"
mkdir -p "$source/infra/k8s/test" && echo >>"$source/infra/k8s/test/lib.sh"
rm "$source/backend/change"
commit "only documents and tests"
ci success
update now >"$work/output" 2>&1
touch "$data/down"
says 'GitHub does not answer' update now
rm "$data/down"
is_installed "$base"
[[ $(pods) == "$before" ]] || fail "something was started again"
ok "a red CI, a pull request, another branch, documents and a silent GitHub change nothing"

# --- An ordinary update during a conversion, two merges at once
sign_up_author author
make_video 60 1280x720 "$work/file.mp4"
good "a version between"
good "a good version"
video=$(upload author "$work/file.mp4")
busy() { [[ -n $(converting) ]]; }
until_ok 60 busy
watch_site "$work/answers" catalog &
watcher=$!
start=$(now)
update now >"$work/output" 2>&1 || fail "$(tail -n 40 "$work/output")"
took=$(since "$start")
sleep 12
kill $watcher
is_installed "$new"
[[ $(wc -l <"$work/answers") -gt 50 ]] || fail "the site was not watched"
for pair in api:backend worker:worker moderation:moderation web:frontend; do
  runs_image "${pair%:*}" "${pair#*:}" "$new" || fail "${pair%:*} has another image"
done
message 1 "🟢 Дім оновлено до ${new:0:7}: a good version"
says 'hand: complete and readable' on 'lumen-backup check'
until_ok 400 has_status author "$video" published
watch guest "$video" || fail "the video does not play"
echo "an update takes $took s with 15 s of the check, the longest time without an answer is $(longest_break "$work/answers") s"
ok "updated to the last of two, the video is not lost"
good_version=$new

# returns TEXT: $new is installed, does not work, and the good version is back
returns() {
  start=$(now)
  says 'does not work' update now
  is_installed "$good_version"
  runs_image api backend "$good_version" || fail "the old api is not back"
  runs_image web frontend "$good_version" || fail "the old web is not back"
  until_ok 30 catalog
  message 1 "повернуто до ${good_version:0:7}, версія ${new:0:7} не працює"
  took=$(since "$start")
  says 'not installed again' update now
  message 1 "${new:0:7} не працює"
  echo "back after $took s"
  ok "$1"
}

# --- Bad versions
echo 1 >"$source/backend/change" && commit "does not start"
# shellcheck disable=SC2016
strange_api '[ $1 = prepare ] && exec /api prepare; exit 1' | publish backend
ci success
returns "a version that does not start"

echo 2 >"$source/backend/change" && commit "answers with errors"
publish frontend <<END
FROM $images-frontend:ci
USER root
RUN sed -i 's|^    location /api/ {|    location = /api/v1/videos { return 500; }\n&|' /etc/nginx/templates/default.conf.template
USER 101:101
END
ci success
returns "a version that answers with 500"

echo 3 >"$source/backend/change"
sed -i 's/backoffLimit: 5/backoffLimit: 0/' "$source/infra/k8s/base/setup/jobs.yaml" # not five minutes
commit "a migration fails"
# shellcheck disable=SC2016
strange_api '[ $1 = prepare ] && exit 1; exec /api $@' | publish backend
ci success
returns "a migration that fails"

good "after the bad ones"
on 'mv /usr/local/sbin/lumen-backup /root/ && ln -s /bin/false /usr/local/sbin/lumen-backup'
before=$(pods)
says 'databases were not copied' update now
is_installed "$good_version"
[[ $(pods) == "$before" ]] || fail "the update began without a copy"
message 1 "не вдалося зробити копію бази"
on 'rm /usr/local/sbin/lumen-backup && mv /root/lumen-backup /usr/local/sbin/'
ok "no update without a copy"
else
sign_up_author author # a copy of a database without users is refused
good "the next version"
fi

if [[ $part != 1 ]]; then

# --- A pause and a restart of the computer
update pause defense >/dev/null
docker restart "$server" >/dev/null
until_ok 60 on 'systemctl is-system-running --wait | grep -E "running|degraded"'
on 'systemctl stop lumen-update.timer'
says 'paused: defense' update now
says 'paused: defense' on 'systemctl start lumen-update && journalctl -u lumen-update -o cat'
is_installed "$good_version"
[[ $(metric lumen_update_paused) == 1 ]] || fail "the pause is not in the numbers"
update resume >/dev/null
[[ $(metric lumen_update_paused) == 0 ]] || fail "the end of the pause is not in the numbers"
update now >"$work/output" 2>&1
is_installed "$new"
good_version=$new
ok "a pause stays after a restart"

# --- A person is needed
manual 1 vps "not for this server"
manual 2 home "make a new secret"
good "needs a person"
says 'make a new secret' update now
says 'make a new secret' update now
if grep -q 'not for this server' "$work/output"; then fail "the steps of the other server are shown"; fi
message 1 'потребує ручних кроків'
[[ $(metric lumen_update_needs_person) == 1 ]] || fail "the numbers do not say that a person is needed"
is_installed "$good_version"
update continue >"$work/output" 2>&1
is_installed "$new"
good_version=$new
ok "steps by hand"

sed -i 's|image: redis:|image: docker.io/strange/redis:|' "$source/infra/k8s/base/data/redis.yaml"
good "an image from a new place"
says 'strange/redis' update now
is_installed "$good_version"
git -C "$source" checkout -q HEAD~1 -- infra/k8s/base/data/redis.yaml
ok "an image from a new place waits for a person"

# --- A power cut: the computer goes off when the new api starts
good "a power cut"
docker exec "$server" lumen-update now >"$work/output" 2>&1 &
half() { on 'test -s /var/lib/lumen-update/running' && runs_image api backend "$new"; }
until_ok 180 half
docker kill "$server" "$node" >/dev/null
wait || true
docker start "$node" "$server" >/dev/null
start=$(now)
finished() { [[ $(installed) == "$new" ]] && on '! test -e /var/lib/lumen-update/running && test "$(systemctl show -P ActiveState lumen-update)" = inactive'; }
until_ok 600 finished # the timer does it, nobody starts the command
on 'systemctl stop lumen-update.timer'
until_ok 60 catalog
message 1 "оновлено до ${new:0:7}"
echo "after a power cut the update ends by itself in $(since "$start") s"
previous=$good_version good_version=$new
ok "a power cut"

# --- Back by hand
says "повернуто до ${previous:0:7}" update back
is_installed "$previous"
says 'not installed again' update now
good_version=$previous
ok "back to the version before"

# --- The command itself
printf '#!/usr/bin/env bash\nexit 1\n' >"$source/infra/update/lumen-update"
good "a broken lumen-update"
update now >"$work/output" 2>&1
is_installed "$new"
message 1 'нова версія lumen-update'
says "Installed: ${new:0:7}" update status
cp infra/update/lumen-update "$source/infra/update/lumen-update"
echo '# newer' >>"$source/infra/update/lumen-update"
commit "a newer lumen-update"
ci success
says 'lumen-update itself is now from' update now
on 'tail -n 1 /usr/local/sbin/lumen-update | grep -qx "# newer"' || fail "the newer command is not installed"
good_version=$(installed)
ok "the command updates itself and keeps the old one when the new one does not start"

# --- The disk and the history
left=$(docker exec "$node" crictl images -o json | jq '[.images[] | select(any(.repoDigests[]?; startswith("'"$images-backend@"'")))] | length')
[[ $left -le 3 ]] || fail "$left versions of the images are on the disk: $(docker exec "$node" crictl images --digests | grep -- "-backend"; on 'cat /var/lib/lumen-update/history; grep -H backend /var/lib/lumen-update/releases/*/images')"
[[ $(on 'ls /var/lib/lumen-update/releases | wc -l') -le 3 ]] || fail "old versions are on the disk"
git -C "$source" reset -q --hard "$base"
mkdir -p "$source/backend"
echo other >"$source/backend/change"
git -C "$source" add -A && git -C "$source" commit -q -m "another history"
git -C "$source" push -q --force origin main
new=$(git -C "$source" rev-parse HEAD)
publish
ci success
says 'history of main was rewritten' update now
is_installed "$good_version"
message 1 'історію main переписано'
update continue >"$work/output" 2>&1
is_installed "$new"
ok "three versions on the disk, a rewritten history waits for a person"

fi

update uninstall >/dev/null
left=$(on 'ls -d /usr/local/sbin/lumen-update /etc/lumen-update /var/lib/lumen-update /etc/systemd/system/lumen-update.{service,timer} 2>/dev/null || true')
[[ -z $left ]] || fail "left after the removal: $left"
until_ok 10 catalog
ok "removed, the site works"
down
echo "The home server updates itself."
