#!/usr/bin/env bash
# A VPS for the tests: a container with systemd and its own Docker, where "lumen-edge install"
# works as on a real server. Its tunnel leads into the test cluster with exactly the settings
# that lumen-edge prints. It never touches the network of this computer.
#
#   infra/monitoring/test/vps.sh up     needs infra/k8s/test/cluster.sh up and the monitoring
#   infra/monitoring/test/vps.sh down
set -euo pipefail
source "$(dirname "$0")/lib.sh"

vps=lumen-vps home=lumen-vps-home
on() { docker exec -i "$vps" bash -ec "$1"; }

down() {
  docker exec "$home" wg-quick down lumen-edge >/dev/null 2>&1 || true
  docker rm -fv "$vps" "$home" >/dev/null 2>&1 || true
}

up() {
  local address key printed
  down
  scripts/retry.sh docker pull -q debian:13-slim >/dev/null
  docker build -q -t lumen-vps-test - >/dev/null <<'END'
FROM debian:13-slim
RUN apt-get -o Acquire::Retries=5 update -q && apt-get -o Acquire::Retries=5 install -yq --no-install-recommends systemd systemd-sysv dbus nftables \
  iproute2 curl unattended-upgrades tzdata openssl certbot wireguard-tools openssh-server procps \
  docker.io docker-cli ca-certificates iputils-ping
RUN useradd -m admin && install -d /home/admin/.ssh && echo key >/home/admin/.ssh/authorized_keys
CMD ["/sbin/init"]
END
  docker run -d --name "$vps" --privileged --cgroupns private --network "${node%-server-0}" \
    --tmpfs /run --tmpfs /tmp -v /var/lib/docker -v "$PWD/infra/edge:/src:ro" lumen-vps-test >/dev/null
  until_ok 60 docker exec "$vps" docker info
  address=$(docker inspect "$vps" -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}')

  # No authority for certificates: the temporary one stays.
  on 'mount --make-rshared / # systemd does this on a real server
    install -d -m 700 /etc/lumen-edge
    sed -e "s|^EDGE_HOSTS=.*|EDGE_HOSTS=edge.test|" -e "s|^HOME_UPSTREAM=.*|HOME_UPSTREAM=10.8.0.2:30080|" \
      -e "s|^EDGE_KEY=.*|EDGE_KEY=only for the tests of the monitoring|" -e "s|^EDGE_ACCESS_CODE=.*|EDGE_ACCESS_CODE=only-for-tests|" \
      -e "s|^EDGE_ACME_URL=.*|EDGE_ACME_URL=https://127.0.0.1:1/|" -e "s|^EDGE_CACHE_SIZE=.*|EDGE_CACHE_SIZE=100m|" \
      /src/edge.conf.example >/etc/lumen-edge/edge.conf
    /src/lumen-edge install' >"$work/install" 2>&1 || { tail -20 "$work/install" >&2 && fail "lumen-edge install"; }

  docker run -d --name "$home" --network "container:$node" --cap-add NET_ADMIN lumen-vps-test sleep infinity >/dev/null
  key=$(docker exec "$home" sh -c 'umask 077; mkdir -p /etc/wireguard; wg genkey >/etc/wireguard/lumen-edge.key; wg pubkey </etc/wireguard/lumen-edge.key')
  printed=$(on "lumen-edge tunnel $key $address 2>/dev/null")
  docker exec -i "$home" sh -c 'umask 077; cat >/etc/wireguard/lumen-edge.conf' <<<"$printed"
  docker exec "$home" wg-quick up lumen-edge 2>"$work/wg" || fail "$(<"$work/wg")"
  until_ok 30 on 'curl -fs -m 2 -o /dev/null http://10.8.0.2:30080/'
  on 'lumen-edge monitoring on' >"$work/install" 2>&1 || { tail -20 "$work/install" >&2 && fail "lumen-edge monitoring on"; }

  # The name of the site for the pods, as the DNS of the internet would give it.
  k -n kube-system create configmap coredns-custom --dry-run=client -o yaml \
    --from-literal=edge.server="edge.test:53 {
      hosts { $address edge.test }
    }" | k -n kube-system apply -f - >/dev/null
  k -n kube-system rollout restart deployment/coredns >/dev/null
  k -n kube-system rollout status deployment/coredns --timeout=60s >/dev/null
  monitor install https://edge.test >/dev/null
  on 'lumen-edge open "$(TZ=Europe/Kyiv date -d "+5 hours" "+%F %H:%M")"' >/dev/null
  echo "The VPS works at $address."
}

case ${1:-} in
  up | down) "$1" ;;
  *) fail "say up or down" ;;
esac
