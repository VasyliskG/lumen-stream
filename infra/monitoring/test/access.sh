#!/usr/bin/env bash
# Who reaches what: the panels only from the home network and with a password, the numbers only
# by the monitoring, and the VPS can only add lines to the log. Needs vps.sh up.
set -euo pipefail
source "$(dirname "$0")/lib.sh"
failed=0
bad() {
  echo "FAIL $*" >&2
  failed=1
}
code() { curl -s -o /dev/null -m 5 -w '%{http_code}' "$@" || true; }

# Grafana
[[ $(code "$panels/login") == 200 ]] || bad "the panels do not open from this computer, so the next checks mean nothing"
docker exec "$node" wget -qO /dev/null -T 5 http://127.0.0.1:3300/login || bad "the panels do not open through SSH to the home server"
[[ $(code "$panels/api/search") == 401 ]] || bad "Grafana answers without a password"
[[ $(code "$panels/api/search" -u admin:admin) == 401 ]] || bad "Grafana has the standard password"
[[ $(code "$panels/api/user/signup" -H 'Content-Type: application/json' -d '{"email":"a@example.com"}') == 4* ]] || bad "anybody can sign up in Grafana"

# From the VPS: the site and the door for the log, and nothing else of home.
vps() { docker exec lumen-vps curl -s -o /dev/null -m 3 -w '%{http_code}' "$@" || true; }
door=http://10.8.0.2:30090
[[ $(vps http://10.8.0.2:30080/) == 200 ]] || bad "the VPS does not reach the site, so the next checks mean nothing"
[[ $(vps $door/alive) == 200 ]] || bad "the VPS does not see whether the monitoring is alive"
for port in 3300 3000 8428 9428 9100 9091 6443 10250; do
  [[ $(vps "http://10.8.0.2:$port/") == 000 ]] || bad "the VPS reaches the port $port of home"
  # The answers of node_exporter may come home, but nobody can begin from its port.
  [[ $(vps --local-port 9100 --interface 10.8.0.1 "http://10.8.0.2:$port/") == 000 ]] || bad "the VPS reaches the port $port from its port 9100"
done
for path in /select/logsql/query?query=* /select/vmui/ /insert/jsonline /insert/native/ /metrics /grafana /api/health / /internal/force_flush; do
  [[ $(vps "$door$path") =~ ^40[34]$ ]] || bad "the door opens $path"
done
[[ $(vps "$door/insert/native") =~ ^40[35]$ ]] || bad "the door can be read"
docker exec lumen-vps sh -c 'head -c 3000000 /dev/zero >/tmp/large'
[[ $(vps --data-binary @/tmp/large "$door/insert/native?version=v1") == 413 ]] || bad "the door takes a body of any size"
# The numbers of the VPS: only in the tunnel.
address=$(docker inspect lumen-vps -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}')
[[ $(code "http://$address:9100/metrics") == 000 ]] || bad "the numbers of the VPS are open to the internet"
[[ $(code "http://$address:9429/") == 000 ]] || bad "the program that sends the log is open to the internet"
# A neighbour of the cluster is not the VPS.
[[ $(docker run --rm --network "${node%-server-0}" alpine:3.23 sh -c "wget -T3 -qO- http://$node:30090/alive >/dev/null 2>&1; echo \$?") != 0 ]] ||
  bad "the door is open not only to the VPS"

# Between the pods.
ip() { k get pod -l "app=$1" -o jsonpath='{.items[0].status.podIP}'; }
address() { m get service "$1" -o jsonpath='{.spec.clusterIP}'; }
connects() { k exec "deployment/$1" -- nc -z -w 2 "$2" "$3" >/dev/null 2>&1; }
connects web "$(k get service api -o jsonpath='{.spec.clusterIP}')" 8080 || bad "web does not reach the api, so the next checks mean nothing"
for app in web api worker moderation; do
  connects worker "$(ip $app)" 9091 && [[ $app != worker ]] && bad "a pod of the platform reaches the numbers of $app"
  [[ $(number "count(up{job=\"lumen\", service=\"$app\"} == 1)") -ge 1 ]] || bad "the monitoring does not see $app"
done
[[ $(code http://localhost:30081/metrics) != 200 || $(curl -s http://localhost:30081/metrics) == *'<html'* ]] || bad "the site shows the numbers"
for target in grafana:3000 victoria-metrics:8428 victoria-logs:9428 vlagent:9429 node-exporter:9100 kube-state-metrics:8080 log-door:8080; do
  connects worker "$(address "${target%:*}")" "${target#*:}" && bad "a pod of the platform reaches $target"
done

# The platform keeps its strict rules, and the monitoring leaves nothing there but two rights to look.
[[ $(k get namespace lumen -o jsonpath='{.metadata.labels.pod-security\.kubernetes\.io/enforce}') == restricted ]] || bad "the rules of the namespace lumen are weaker"
[[ -z $(k get resourcequota,limitrange -o name) ]] || bad "the monitoring limits the platform"
reader=system:serviceaccount:monitoring
for right in 'get secrets' 'create pods' 'get pods --subresource=log' 'create pods --subresource=exec' 'delete pods'; do
  for who in victoria-metrics vlagent kube-state-metrics; do
    # shellcheck disable=SC2086
    [[ $(k auth can-i $right --as="$reader:$who" 2>/dev/null) == no ]] || bad "$who may $right"
  done
done

[[ $failed == 0 ]] && echo "The monitoring is closed: the panels need the home network and a password, the VPS only adds to the log."
exit "$failed"
