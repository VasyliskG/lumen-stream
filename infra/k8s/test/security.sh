#!/usr/bin/env bash
# Checks what the running cluster lets the pods do. The same questions as in
# scripts/check-stack.sh, but for Kubernetes.
set -euo pipefail
source "$(dirname "$0")/lib.sh"
failed=0
bad() {
  echo "FAIL $*" >&2
  failed=1
}

# No process of the platform runs as root. The namespace refuses other pods too.
for pod in $(k get pods --field-selector status.phase=Running -o name); do
  app=${pod#pod/}
  id=$(k get "$pod" -o jsonpath='{.status.containerStatuses[0].containerID}')
  pid=$(docker exec $node crictl inspect --output go-template --template '{{.info.pid}}' "${id#containerd://}")
  state=$(docker exec $node cat "/proc/$pid/status")
  [[ $(awk '/^Uid:/ { print $2 }' <<<"$state") != 0 ]] || bad "$app runs as root"
  grep -q '^CapEff:\s*0*$' <<<"$state" || bad "$app keeps capabilities"
  grep -q '^NoNewPrivs:\s*1$' <<<"$state" || bad "$app can get new rights"
  grep -q '^Seccomp:\s*2$' <<<"$state" || bad "$app may use all system calls"
  docker exec $node cat "/proc/$pid/mounts" | grep -qE '^\S+ / \S+ ro[, ]' || bad "$app can change its files"
done
if k run root --image=alpine --restart=Never >/dev/null 2>&1; then bad "a pod without limits of rights was accepted"; fi

address() { k get service "$1" -o jsonpath='{.spec.clusterIP}'; }
connects() { k exec "deployment/$1" -- nc -z -w 2 "$2" "$3" >/dev/null 2>&1; }
s3_pod=$(k get pod s3-0 -o jsonpath='{.status.podIP}')
connects web "$(address api)" 8080 || bad "web does not reach the api, so the next checks mean nothing"
connects web "$(address postgres)" 5432 && bad "web reaches the database"
connects web "$(address redis)" 6379 && bad "web reaches Redis"
connects web "$(address moderation)" 8090 && bad "web reaches the moderation service"
connects worker "$(address postgres)" 5432 || bad "worker does not reach the database, so the next checks mean nothing"
connects worker "$s3_pod" 8333 || bad "worker does not reach the storage, so the next checks mean nothing"
connects worker "$s3_pod" 9333 && bad "the administration port of the storage is open"
connects worker "$(address api)" 8080 && bad "worker reaches the api"
connects worker 1.1.1.1 443 && bad "worker reaches the internet"
connects api 1.1.1.1 443 && bad "api reaches more of the internet than mail services"
connects web 1.1.1.1 443 && bad "web reaches the internet"
connects worker "$(k get service kubernetes -n default -o jsonpath='{.spec.clusterIP}')" 443 && bad "worker reaches the API of the cluster"

# Only web has a port on the node.
[[ $(k get services -o jsonpath='{range .items[?(@.spec.type!="ClusterIP")]}{.metadata.name}{" "}{end}') == "web " ]] ||
  bad "another service is open to the outside"

# nginx sees the address of the client. The test writes it, as a gateway would: with
# a changed address all viewers would share one limit.
client=$(docker run --rm --network k3d-lumen-k8s alpine:3.23 sh -c \
  "wget -qO /dev/null http://$node:30080/?address-check; hostname -i")
sleep 1
k logs deployment/web --tail=50 | grep -q "^$client .*address-check" || bad "web does not see the address of the client"

[[ $failed == 0 ]] && echo "The cluster is closed: only web can be opened, no root, no capabilities, read-only files."
exit "$failed"
