#!/usr/bin/env bash
# Writes the hashes of the images that CI built from a commit of main into the home
# variant. Commit the change: the history of the file is the history of versions.
#
#   infra/k8s/pin-images.sh <commit>
set -euo pipefail

file="$(dirname "$0")/home/kustomization.yaml"
commit=$(git rev-parse --verify "${1:?"name the commit"}^{commit}")
updated=$(<"$file")
for service in backend worker moderation frontend; do
  image=ghcr.io/vasyliskg/lumen-stream-$service
  digest=$(docker buildx imagetools inspect "$image:$commit" --format '{{.Manifest.Digest}}')
  [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "no hash for $image:$commit" >&2; exit 1; }
  updated=$(sed "\\|name: $image\$|{n;s|digest: .*|digest: $digest|}" <<<"$updated")
done
printf '%s\n' "$updated" >"$file"
