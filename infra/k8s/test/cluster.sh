#!/usr/bin/env bash
# A cluster for tests: k3s inside Docker, with its own settings file and the site on
# http://localhost:30081. It does not touch other clusters and stacks. The port is not the
# one of the home server: k3s on the same computer takes 30080 before Docker, and the tests
# would write into the real site.
#
#   infra/k8s/test/cluster.sh up            builds the images and starts the platform
#   infra/k8s/test/cluster.sh kubectl ...   any kubectl command for this cluster
#   infra/k8s/test/cluster.sh down          removes the cluster with its data
#
# LUMEN_CLUSTER, LUMEN_SITE_PORT and LUMEN_PANELS_PORT give a second cluster its own name and
# ports, LUMEN_REGISTRIES is a file with other places to take images from.
set -euo pipefail
cd "$(dirname "$0")/../../.."

name=${LUMEN_CLUSTER:-lumen-k8s}
# The version is the same as in docs/kubernetes.md.
k3s=rancher/k3s:v1.37.4-k3s1@sha256:df13d70f3ae9f8b4fc60516ef6c78d6f7da7367e41016611ed9a7f2e9b804f9a
export KUBECONFIG=$PWD/infra/k8s/test/kubeconfig KUBECTL=$PWD/.tools/kubectl
images=ghcr.io/vasyliskg/lumen-stream

case ${1:-} in
  up)
    # SKIP_BUILD=1 takes the images of the last run.
    if [[ -z ${SKIP_BUILD:-} ]]; then
      docker build -q --target api -t $images-backend:ci backend
      docker build -q --target worker -t $images-worker:ci backend
      docker build -q -t $images-moderation:ci moderation
      docker build -q -t $images-frontend:ci frontend
    fi
    scripts/retry.sh docker pull -q "$k3s"
    .tools/k3d cluster delete "$name"
    .tools/k3d cluster create "$name" --image "$k3s" --no-lb --wait --timeout 180s \
      ${LUMEN_REGISTRIES:+--registry-config "$LUMEN_REGISTRIES"} \
      --kubeconfig-update-default=false --port "127.0.0.1:${LUMEN_SITE_PORT:-30081}:30080@server:0:direct" \
      --port "127.0.0.1:${LUMEN_PANELS_PORT:-30301}:3300@server:0:direct" \
      --k3s-arg '--disable=traefik,servicelb,metrics-server@server:0'
    (umask 077 && .tools/k3d kubeconfig get "$name" >"$KUBECONFIG")
    infra/k8s/test/import.sh $images-{backend,worker,moderation,frontend}:ci
    "$KUBECTL" apply -f infra/k8s/base/data/namespace.yaml
    "$KUBECTL" -n lumen create secret generic lumen --from-env-file=infra/k8s/home/secret.env.example
    infra/k8s/deploy.sh ci
    # The pods are ready some moments before the port of the node leads to them.
    for ((i = 0; ; i++)); do
      ! curl -fsS -m 5 -o /dev/null "http://localhost:${LUMEN_SITE_PORT:-30081}/api/v1/videos" 2>/dev/null || break
      ((i < 60)) || { echo "the site does not answer" >&2; exit 1; }
      sleep 1
    done
    ;;
  kubectl) exec "$KUBECTL" -n lumen "${@:2}" ;;
  down)
    .tools/k3d cluster delete "$name"
    rm -f "$KUBECONFIG"
    ;;
  *)
    grep '^#  ' "$0" >&2
    exit 1
    ;;
esac
