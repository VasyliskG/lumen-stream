#!/usr/bin/env bash
# Checks what the running stack opens to the outside and which rights its
# containers have. It asks Docker, not the compose file.
#
#   scripts/check-stack.sh [compose project, lumen-stream by default]
set -euo pipefail

project=${1:-lumen-stream}
failed=0
fail() {
  echo "FAIL $*" >&2
  failed=1
}
container() { docker ps -q --filter "label=com.docker.compose.project=$project" --filter "label=com.docker.compose.service=$1"; }

for service in postgres redis s3 api worker moderation web; do
  id=$(container "$service")
  if [[ -z $id ]]; then
    fail "$service is not running"
    continue
  fi

  # Only the web server may be opened to others.
  while read -r address; do
    [[ -z $address || $address == 127.0.0.1 || $service == web ]] || fail "$service listens on $address"
  done < <(docker inspect "$id" --format '{{range .NetworkSettings.Ports}}{{range .}}{{println .HostIp}}{{end}}{{end}}')

  users=$(docker top "$id" -eo pid,uid | awk 'NR > 1 { print $2 }')
  [[ -n $users ]] || fail "$service: the users of the processes are unknown"
  grep -qx 0 <<<"$users" && fail "$service runs as root"
  [[ $(docker inspect "$id" --format '{{.HostConfig.CapDrop}}') == '[ALL]' ]] || fail "$service keeps capabilities"
  [[ $(docker inspect "$id" --format '{{.HostConfig.SecurityOpt}}') == *no-new-privileges:true* ]] || fail "$service can get new rights"
  [[ $(docker inspect "$id" --format '{{.HostConfig.Privileged}}') == false ]] || fail "$service is privileged"
done

# connects tells whether a container can open a connection.
connects() { docker exec "$(container "$1")" nc -z -w 3 "$2" "$3" 2>/dev/null; }
connects web api 8080 || fail "web does not reach the api, so the next checks mean nothing"
connects web postgres 5432 && fail "web reaches the database"
connects web redis 6379 && fail "web reaches Redis"
connects web moderation 8090 && fail "web reaches the moderation service"
connects worker postgres 5432 || fail "worker does not reach the database, so the next check means nothing"
connects worker s3 8333 || fail "worker does not reach the storage, so the next checks mean nothing"
# The master, volume and filer servers, the web interface and WebDAV ask for no password.
for port in 9333 19333 8080 18080 9340 19340 8888 18888 23646 12535 7333; do
  connects worker s3 "$port" && fail "the administration port $port of the storage is open"
done
connects worker 1.1.1.1 443 && fail "worker reaches the internet"

[[ $failed == 0 ]] && echo "The stack is closed: only web can be opened, no root, no capabilities."
exit "$failed"
