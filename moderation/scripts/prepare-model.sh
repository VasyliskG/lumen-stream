#!/usr/bin/env bash
# Converts the pinned text model to ONNX and puts it into moderation/models/text.
# The service accepts only files with the checksums of internal/toxicity/model.sha256.
set -euo pipefail
cd "$(dirname "$0")/.."

sums=$PWD/internal/toxicity/model.sha256
target=models/text
if (cd "$target" 2>/dev/null && sha256sum --check --quiet --status "$sums"); then
  echo "$target is ready"
  exit
fi

work=$(mktemp -d models/.prepare-XXXXXX)
trap 'rm -rf "$work"' EXIT
docker build -t onnx-probe-python ../experiments/onnx/python
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/$work:/data" onnx-probe-python convert.py text2

mkdir "$work/ready"
mv "$work/text2/int8.onnx" "$work/ready/model.onnx"
mv "$work/text2/tokenizer.json" "$work/ready/"
(cd "$work/ready" && sha256sum --check "$sums")
# The container reads the files as another user.
chmod 755 "$work/ready"
chmod 644 "$work/ready"/*
rm -rf "$target"
mv "$work/ready" "$target"
echo "$target is ready, now set MODERATION_TEXT_MODEL=/models/text in .env"
