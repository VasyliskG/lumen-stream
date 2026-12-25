#!/usr/bin/env bash
# Downloads a MovieLens archive into data/ and checks it with the MD5 that
# GroupLens publishes. Argument: ml-32m (default) or ml-latest-small.
set -euo pipefail
cd "$(dirname "$0")/.."

name=${1:-ml-32m}
case $name in
  ml-32m) md5=d472be332d4daa821edc399621853b57 ;;
  # GroupLens replaces this set from time to time; then the sum must be updated.
  ml-latest-small) md5=31a303aabbc519bd33d025e44d6c2570 ;;
  *) echo "unknown dataset: $name" >&2; exit 1 ;;
esac

mkdir -p data
file=data/$name.zip
if [[ ! -f $file ]]; then
  curl -fL --retry 3 -o "$file.part" "https://files.grouplens.org/datasets/movielens/$name.zip"
  echo "$md5  $file.part" | md5sum --check --quiet
  mv "$file.part" "$file"
fi
echo "$md5  $file" | md5sum --check
