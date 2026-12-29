#!/usr/bin/env bash
# Starts the service and repeats the experiment. "run.sh" sends all texts twice,
# compares the answers and counts the metrics, 2 minutes. "run.sh latency" measures
# only the time, 8 minutes: the 99th percentile needs many requests one after another.
# "run.sh audio" sends the recordings of experiments/speech, about 3 minutes.
set -euo pipefail
cd "$(dirname "$0")/.."

[[ ${1:-} == latency || ${1:-} == audio || -f data/labelling.csv ]] || { echo "data/labelling.csv is missing, see README.md" >&2; exit 1; }

trap 'docker compose down -v' EXIT
docker compose up -d --build --wait
MODERATION_API_KEY=$(docker compose exec -T model /moderation create-client experiment \
  --scopes check,configure --requests-per-minute 10000)
export MODERATION_API_KEY

go build -o moderation .
if [[ ${1:-} == audio ]]; then
  ./moderation audio
  exit
fi
if [[ ${1:-} == latency ]]; then
  ./moderation latency
  docker stats --no-stream --format '{{.Name}}: {{.MemUsage}}' moderation-experiment-model-1
  exit
fi

mkdir -p data/again
# One after another: they change the rules of the same client.
for variant in rules model both recommended; do
  port=8098
  [[ $variant == rules ]] && port=8097
  ./moderation check -variant "$variant" -url "http://localhost:$port"
  ./moderation check -variant "$variant" -url "http://localhost:$port" -out "data/again/$variant.csv"
  cmp "results/$variant.csv" "data/again/$variant.csv"
done
echo "both runs gave the same answers"
./moderation report
