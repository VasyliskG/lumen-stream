#!/usr/bin/env bash
# Downloads the native libraries for linux/amd64 into the given directory.
# The versions must match go.mod: onnxruntime_go is built for one C API version.
set -euo pipefail

dir=${1:-lib}
mkdir -p "$dir"

fetch() { # url sha256 member-to-extract
  local archive
  archive=$(mktemp)
  curl -fsSL -o "$archive" "$1"
  echo "$2  $archive" | sha256sum --check --quiet
  tar -xzf "$archive" -C "$dir" --no-same-owner --transform='s|.*/||' "$3"
  rm "$archive"
}

fetch https://github.com/daulet/tokenizers/releases/download/v1.27.0/libtokenizers.linux-amd64.tar.gz \
  72556cdca798dd4ea7cdaba308e5f0d68a8cb93b67c96edf485b7a0edd7b07f4 libtokenizers.a
fetch https://github.com/microsoft/onnxruntime/releases/download/v1.31.0/onnxruntime-linux-x64-1.31.0.tgz \
  cc5c72baf5ae5c8238a6841f0897227be2d02826b9cf98eaf02fdefaeeb03a57 \
  onnxruntime-linux-x64-1.31.0/lib/libonnxruntime.so.1.31.0
