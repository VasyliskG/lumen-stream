#!/usr/bin/env bash
# The gateway on a VPS updates itself from a small GitHub: in a container with systemd and its
# own Docker, with the real firewall and counter. The site at home is one answer here.
#
#   infra/update/test/vps.sh         about 8 minutes
#   infra/update/test/vps.sh down    after a failure everything stays for a look
set -euo pipefail
source "$(dirname "$0")/lib.sh"
network=lumen-update-vps

down() {
  docker rm -fv "$server" "$github" "$registry" >/dev/null 2>&1 || true
  docker network rm "$network" >/dev/null 2>&1 || true
}
down
[[ ${1:-} != down ]] || exit 0
docker network create "$network" >/dev/null
start_github "$network"

address_of() { docker inspect "$1" -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}'; }
ready() { until_ok 90 docker exec "$server" docker info && on 'mount --make-rshared /'; } # systemd does this on a real server
home_has() { echo "$1" >"$data/version"; }
# From the internet, as a viewer: the page that asks for the code is an answer too.
visit() { curl -sk -m 2 --resolve "edge.test:443:$address" -o /dev/null -w '%{http_code}' "https://edge.test$1" || true; }
gateway_answers() { [[ $(visit /edge-alive) == 200 ]]; }
# a change of the gateway that nobody notices
good() {
  echo "# $1" >>"$source/infra/edge/nginx.conf"
  commit "$1"
  ci success
}
container_id() { on 'docker inspect -f "{{.Id}}" lumen-edge'; }
# What an update must never change. The counter only grows.
kept() {
  on 'sha256sum /etc/lumen-edge/edge.conf /etc/lumen-edge/tls/site.pem /etc/lumen-edge/wireguard.key /etc/wireguard/lumen-home.conf \
    /etc/ssh/sshd_config.d/* /var/lib/lumen-edge/gate/open-until
    wg show lumen-home public-key; wg show lumen-home peers'
}
month() { on 'cut -d " " -f 8 /var/lib/lumen-edge/usage'; }
limits_are_on() {
  on 'nft list chain inet lumen_edge input | grep -q "policy drop"
    nft list set inet lumen_edge web | grep -q "timeout 1h"
    tc class show dev eth0 | grep -q "rate 200Mbit"
    grep -q "^open " /var/lib/lumen-edge/gate/video' || fail "the limits of traffic are off"
  (($(month) >= counted)) || fail "the counter went back"
  counted=$(month)
}

# --- The gateway that is already there
commit "the first version"
ci success
home_has "$new"
docker run -d --name "$server" --privileged --cgroupns private --network "$network" --tmpfs /run --tmpfs /tmp \
  -v /var/lib/docker lumen-update-test >/dev/null
ready
address=$(address_of "$server")
docker cp -q "$source" "$server:/src"
on "install -d -m 700 /etc/lumen-edge
  sed -e 's|^EDGE_HOSTS=.*|EDGE_HOSTS=edge.test|' -e 's|^HOME_UPSTREAM=.*|HOME_UPSTREAM=10.8.0.2:30080|' \
    -e 's|^EDGE_KEY=.*|EDGE_KEY=only for the tests of the updates 123|' -e 's|^EDGE_ACCESS_CODE=.*|EDGE_ACCESS_CODE=only-for-tests|' \
    -e 's|^EDGE_ACME_URL=.*|EDGE_ACME_URL=https://127.0.0.1:1/|' -e 's|^EDGE_CACHE_SIZE=.*|EDGE_CACHE_SIZE=100m|' \
    -e 's|^EDGE_TELEGRAM_TOKEN=.*|EDGE_TELEGRAM_TOKEN=none|' -e 's|^EDGE_TELEGRAM_CHAT=.*|EDGE_TELEGRAM_CHAT=1|' \
    /src/infra/edge/edge.conf.example >/etc/lumen-edge/edge.conf
  echo 'EDGE_TELEGRAM_URL=http://$github' >>/etc/lumen-edge/edge.conf
  /src/infra/edge/lumen-edge install" >"$work/install" 2>&1 || fail "$(tail -n 30 "$work/install")"
# The tunnel is there, and the answer of home comes around it.
on "lumen-edge tunnel \$(wg genkey | wg pubkey) $address >/dev/null
  sed -i 's|^HOME_UPSTREAM=.*|HOME_UPSTREAM=$(address_of "$github"):80|' /etc/lumen-edge/edge.conf
  lumen-edge apply && lumen-edge set-usage 3 30
  lumen-edge open \$(date -d '+5 hours' '+%F %H:%M')" >"$work/install" 2>&1 || fail "$(tail -n 30 "$work/install")"
until_ok 30 on 'lumen-edge check'
counted=$(month) settings=$(kept)

settings ROLE=vps CHECK_SECONDS=15
clock=$(now)
on 'echo "# by hand" >>/opt/lumen-edge/nginx.conf'
says 'the gateway is not from main' on '/src/infra/update/lumen-update install vps'
on '/src/infra/edge/lumen-edge install' >"$work/install" 2>&1
settings=$(kept)
says "Installed: ${new:0:7}" on '/src/infra/update/lumen-update install vps'
on 'systemctl is-enabled -q lumen-update.timer && systemctl stop lumen-update.timer
  printf "[Timer]\nOnBootSec=\nOnBootSec=15s\n" | install -D /dev/stdin /etc/systemd/system/lumen-update.timer.d/test.conf'
good_version=$new
ok "installed with the gateway that works"

# --- Only its own changes, and only after home
before=$(container_id)
echo 1 >"$source/backend/change"
commit "only for home"
ci success
update now >"$work/output" 2>&1
is_installed "$good_version"
old_home=$good_version
good "a change of the gateway"
says 'home does not have this version' update now
home_has dev
says 'home does not have this version' update now
home_has "$old_home"
[[ $(container_id) == "$before" ]] || fail "the gateway was started again"
home_has "$new"
watch_site "$work/answers" gateway_answers &
watcher=$!
start=$(now)
update now >"$work/output" 2>&1 || fail "$(tail -n 40 "$work/output")"
took=$(since "$start")
sleep 2
kill $watcher
is_installed "$new"
[[ $(kept) == "$settings" ]] || fail "an update has changed the settings: $(diff <(echo "$settings") <(kept))"
limits_are_on
message 1 "🟢 VPS оновлено до ${new:0:7}"
echo "an update takes $took s with 15 s of the check, the longest time without an answer is $(longest_break "$work/answers") s"
good_version=$new
ok "updated after home, the settings, the keys and the limits stay"

# --- Bad versions
returns() {
  commit "$1"
  ci success
  home_has "$new"
  says 'does not work' update now
  is_installed "$good_version"
  until_ok 10 gateway_answers
  on 'lumen-edge check' >/dev/null
  limits_are_on
  [[ $(kept) == "$settings" ]] || fail "the settings are changed"
  message 1 "повернуто до ${good_version:0:7}, версія ${new:0:7} не працює"
  says 'not installed again' update now
  git -C "$source" checkout -q "$good_version" -- infra/edge
  ok "back: $1"
}
echo 'nonsense' >>"$source/infra/edge/nginx.conf"
returns "nginx does not accept the settings"
sed -i 's|^    location ^~ /api/ {|&\n        return 500;|' "$source/infra/edge/templates/default.conf.template"
returns "the gateway answers with errors"
sed -i 's|^count() {|&\n  fail "no counter"|' "$source/infra/edge/lumen-edge"
returns "the counter of traffic does not work"

# --- The way back does not work either: closed, not open without limits
good "a version that cannot go back"
sed -i 's|^count() {|&\n  fail "no counter"|' "$source/infra/edge/lumen-edge"
commit "the last one is bad"
ci success
home_has "$new"
on "mv /var/lib/lumen-update/releases/$good_version/infra/edge/nginx.conf /root/"
says 'the way back .* has failed' update now
[[ $(visit /edge-alive) == 000 ]] || fail "the site is open without its limits"
message 1 'Потрібна людина'
on 'nft list chain inet lumen_edge input | grep -q "tcp dport 22 accept"' || fail "SSH is closed"
on "mv /root/nginx.conf /var/lib/lumen-update/releases/$good_version/infra/edge/"
update now >"$work/output" 2>&1
is_installed "$good_version"
until_ok 20 gateway_answers
limits_are_on
git -C "$source" checkout -q "$good_version" -- infra/edge
ok "the ports are closed when nothing works, and the next look repairs it"

# --- A pause, steps by hand, a power cut
update pause >/dev/null
manual 1 home "not for the gateway"
good "after the pause"
home_has "$new"
says 'paused' update now
is_installed "$good_version"
update resume >/dev/null
docker exec "$server" lumen-update now >"$work/output" 2>&1 &
replaced() { on 'test -s /var/lib/lumen-update/running && grep -q "after the pause" /opt/lumen-edge/nginx.conf'; }
until_ok 60 replaced
# Everything stops at once, as without power. Otherwise systemd dies a moment before the command,
# which sees an error and has time to begin the way back.
docker pause "$server" >/dev/null
docker kill "$server" >/dev/null
wait || true
docker start "$server" >/dev/null
start=$(now)
ready
[[ $(address_of "$server") == "$address" ]] || fail "the test needs the same address"
finished() { [[ $(installed) == "$new" ]] && on '! test -e /var/lib/lumen-update/running && test "$(systemctl show -P ActiveState lumen-update)" = inactive'; }
until_ok 400 finished # the timer does it
on 'systemctl stop lumen-update.timer'
until_ok 20 gateway_answers
limits_are_on
[[ $(kept) == "$settings" ]] || fail "the settings are changed"
echo "after a power cut the update ends by itself in $(since "$start") s"
ok "steps for home do not stop the VPS, a power cut"

says "повернуто до ${good_version:0:7}" update back
is_installed "$good_version"
limits_are_on
update uninstall >/dev/null
on 'lumen-edge check' >/dev/null
ok "back by hand, removed"
down
echo "The VPS updates itself."
