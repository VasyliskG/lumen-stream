#!/usr/bin/env bash
# Repeats the whole experiment: starts the service, sends all texts twice, compares
# the verdicts and counts the metrics. "run.sh latency" measures the time too.
set -euo pipefail
cd "$(dirname "$0")/.."

[[ -f data/labelling.csv ]] || { echo "data/labelling.csv is missing, see README.md" >&2; exit 1; }

trap 'docker compose down -v' EXIT
docker compose up -d --build --wait
MODERATION_API_KEY=$(docker compose exec -T model /moderation create-client experiment \
  --scopes check,configure --requests-per-minute 10000)
export MODERATION_API_KEY

go build -o moderation .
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

if [[ ${1:-} == latency ]]; then
  ./moderation latency
  docker stats --no-stream --format '{{.Name}}: {{.MemUsage}}' moderation-experiment-model-1
fi
./moderation report
