#!/usr/bin/env bash
# Converts the pinned models to ONNX and puts them into moderation/models/text and
# moderation/models/image. The speech model is ready to use, it goes to
# moderation/models/speech. The service accepts only files with the checksums of
# internal/toxicity/model.sha256, internal/nsfw/model.sha256 and
# internal/speech/model.sha256.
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

prepare_speech() {
  local target=models/speech sums=$PWD/internal/speech/model.sha256
  local release=https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models
  local name=sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8
  if (cd "$target" 2>/dev/null && sha256sum --check --quiet --status "$sums"); then
    echo "$target is ready"
    return
  fi

  work=$(mktemp -d models/.prepare-XXXXXX)
  curl -fsSL --retry 4 -o "$work/model.tar.bz2" "$release/$name.tar.bz2"
  echo "45894326b0394a80b928be7f80dad937e94275acd0ebbd8de356c95f4d539f9d  $work/model.tar.bz2" | sha256sum --check
  tar -xf "$work/model.tar.bz2" -C "$work" --no-same-owner
  curl -fsSL --retry 4 -o "$work/$name/silero_vad.onnx" "$release/silero_vad.onnx"
  mkdir "$work/ready"
  while read -r _ file; do mv "$work/$name/$file" "$work/ready/"; done <"$sums"
  mv "$work/$name/test_wavs/en.wav" "$work/ready/sample.wav" # only for the tests
  (cd "$work/ready" && sha256sum --check "$sums")
  chmod 755 "$work/ready"
  chmod 644 "$work/ready"/*
  rm -rf "$target"
  mv "$work/ready" "$target"
  rm -rf "$work"
  echo "$target is ready"
}

prepare text text2 internal/toxicity/model.sha256 tokenizer.json
prepare image image internal/nsfw/model.sha256
prepare_speech
echo "Now set MODERATION_TEXT_MODEL=/models/text, MODERATION_IMAGE_MODEL=/models/image and MODERATION_SPEECH_MODEL=/models/speech in .env"
