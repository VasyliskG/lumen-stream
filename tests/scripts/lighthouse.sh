#!/usr/bin/env bash
# Lighthouse for the home page, the catalog and a video of the running test stack. The
# limits are in tests/pages/lighthouserc.json, the reports in tests/test-results/lighthouse.
set -euo pipefail
cd "$(dirname "$0")/.."

version=0.18.0
# The same browser as in playwright.config.ts.
image=mcr.microsoft.com/playwright:v1.66.1-noble
site=http://localhost:3100

video=$(curl -fsS "$site/api/v1/videos?limit=1" | node -p 'JSON.parse(fs.readFileSync(0)).items[0]?.id ?? ""')
[[ -n $video ]] || { echo "the site has no videos, run the tests of the pages first" >&2; exit 1; }

results=$PWD/test-results/lighthouse
mkdir -p "$results"
docker run --rm --init --name lumen-tests-lighthouse --network host --ipc host --user "$(id -u)" \
  -e HOME=/tmp -e npm_config_update_notifier=false \
  -v "$PWD/pages/lighthouserc.json:/lighthouserc.json:ro" -v "$results:/results" -w /tmp "$image" \
  bash -c 'export CHROME_PATH=$(ls -d /ms-playwright/chromium-*/chrome-linux*/chrome) && exec npx --yes "$@"' - \
  "@lhci/cli@$version" autorun --config=/lighthouserc.json \
  --collect.url="$site/" --collect.url="$site/videos" --collect.url="$site/videos/$video"
