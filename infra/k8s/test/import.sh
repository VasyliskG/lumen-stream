#!/usr/bin/env bash
# Copies local images into the test cluster. k3d sometimes loses its archive and still
# reports success, so the images are counted in the cluster.
#
#   infra/k8s/test/import.sh <image>...
set -euo pipefail
cd "$(dirname "$0")/../../.."

cluster=${LUMEN_CLUSTER:-lumen-k8s}
for _ in 1 2 3; do
  .tools/k3d image import -c "$cluster" "$@" >/dev/null || continue
  missing=0
  for image in "$@"; do
    [[ -n $(docker exec "k3d-$cluster-server-0" crictl images -q "$image") ]] || missing=1
  done
  [[ $missing == 1 ]] || exit 0
done
echo "The images are not in the cluster: $*" >&2
exit 1
