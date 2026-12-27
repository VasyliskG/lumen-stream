#!/usr/bin/env bash
# Downloads the models, writes the texts of the films and turns them into
# vectors, all in data/. Finished files stay, so after a failure the script goes
# on from there. Argument: ml-32m (default) or ml-latest-small.
set -euo pipefail
cd "$(dirname "$0")/.."

name=${1:-ml-32m}
archive=$PWD/../recommendations/data/$name.zip
mkdir -p "data/$name"
docker build -q -t embeddings . > /dev/null
embeddings() { docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/data:/data" embeddings "$@"; }

for kind in title title-genres title-year-genres title-genres-tags; do
  [[ -f data/$name/$kind.txt ]] ||
    (cd ../../backend && go run ./cmd/receval texts -data "$archive" -kind "$kind" -out "$OLDPWD/data/$name/$kind.txt")
done

# Arguments: model, precision, kind of text.
vectors() {
  local file=$name/$1-$2-$3.vec
  [[ -f data/$file ]] && return
  embeddings fetch -model "$1" -precision "$2"
  echo "== $file"
  embeddings vectors -model "$1" -precision "$2" -in "/data/$name/$3.txt" -out "/data/$file.part"
  mv "data/$file.part" "data/$file"
}
# The models are compared by one kind of text, the better one gets the others too.
for model in e5 minilm; do
  for precision in float32 int8; do
    vectors "$model" "$precision" title-genres
  done
done
for kind in title title-year-genres title-genres-tags; do
  vectors e5 float32 "$kind"
done
