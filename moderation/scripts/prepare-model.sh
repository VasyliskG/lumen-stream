#!/usr/bin/env bash
# Converts the pinned models to ONNX and puts them into moderation/models/text and
# moderation/models/image. The service accepts only files with the checksums of
# internal/toxicity/model.sha256 and internal/nsfw/model.sha256.
set -euo pipefail
cd "$(dirname "$0")/.."

work=
trap 'rm -rf "$work"' EXIT

prepare() { # target name-in-convert.py list-of-checksums extra-files
  local target=models/$1 name=$2 sums=$PWD/$3
  shift 3
  if (cd "$target" 2>/dev/null && sha256sum --check --quiet --status "$sums"); then
    echo "$target is ready"
    return
  fi

  work=$(mktemp -d models/.prepare-XXXXXX)
  docker build -t onnx-probe-python ../experiments/onnx/python
  docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/$work:/data" onnx-probe-python convert.py "$name"

  mkdir "$work/ready"
  mv "$work/$name/int8.onnx" "$work/ready/model.onnx"
  for file in "$@"; do mv "$work/$name/$file" "$work/ready/"; done
  (cd "$work/ready" && sha256sum --check "$sums")
  # The container reads the files as another user.
  chmod 755 "$work/ready"
  chmod 644 "$work/ready"/*
  rm -rf "$target"
  mv "$work/ready" "$target"
  rm -rf "$work" # the next model needs the space
  echo "$target is ready"
}

prepare text text2 internal/toxicity/model.sha256 tokenizer.json
prepare image image internal/nsfw/model.sha256
echo "Now set MODERATION_TEXT_MODEL=/models/text and MODERATION_IMAGE_MODEL=/models/image in .env"
