#!/usr/bin/env bash
# Builds whisper.cpp as static libraries in the given directory. The processor
# features are fixed: "native" would make the numbers depend on the build machine.
set -euo pipefail

prefix=$1
work=$(mktemp -d)
curl -fsSL -o "$work/source.tar.gz" https://github.com/ggml-org/whisper.cpp/archive/refs/tags/v1.9.6.tar.gz
echo "7ab15dc88022d2425ad94dcffd8abbf1b6d7018089b4e48d6b40780738e0b445  $work/source.tar.gz" | sha256sum --check --quiet
tar -xzf "$work/source.tar.gz" -C "$work" --strip-components=1 --no-same-owner
cmake -S "$work" -B "$work/build" -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$prefix" \
  -DCMAKE_INSTALL_LIBDIR=lib -DBUILD_SHARED_LIBS=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=OFF \
  -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON -DGGML_AVX_VNNI=ON
cmake --build "$work/build" --parallel 6
cmake --install "$work/build"
rm -r "$work"
