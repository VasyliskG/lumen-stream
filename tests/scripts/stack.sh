#!/usr/bin/env bash
# The whole platform for tests: its own containers, volumes and ports, so the data
# of a developer stays untouched.
#
#   tests/scripts/stack.sh up            rules only, images pass without a check
#   tests/scripts/stack.sh up models     with all moderation models
#   tests/scripts/stack.sh up mail       with a mailbox, so an email must be confirmed
#   tests/scripts/stack.sh demo          fills the running stack with the demo data
#   tests/scripts/stack.sh compose ...   any docker compose command for this stack
#   tests/scripts/stack.sh down          removes the stack with its data
#
# SKIP_BUILD=1 takes the images that are already there.
# With EDGE=1 before any of them the site is behind the gateway of infra/edge.
set -euo pipefail
cd "$(dirname "$0")/../.."

export WEB_PORT=3100 API_PORT=8180 MODERATION_PORT=8190 POSTGRES_PORT=5532 REDIS_PORT=6479 S3_PORT=8433 MAIL_PORT=8125 SMTP_PORT=1125
# The tests stand in place of a gateway in front of nginx: they name the address of
# every person, and the limits of requests work as for different people.
export API_TRUSTED_PROXIES=2 PUBLIC_URL=http://localhost:3100
export EDGE_KEY='only for the test stack, not a secret'
files=(-f infra/compose.yaml)
if [[ -n ${EDGE:-} ]]; then
  files+=(-f infra/edge/compose.yaml)
  # The gateway takes the address of the site and is one more proxy.
  export EDGE_PORT=3100 WEB_PORT=3101 API_TRUSTED_PROXIES=3
fi
build=--build
[[ -z ${SKIP_BUILD:-} ]] || build=--no-build
compose() { docker compose -p lumen-tests "${files[@]}" "$@"; }

case ${1:-} in
  up)
    export MODERATION_SKIP_IMAGES=true MODERATION_SKIP_AUDIO=true
    if [[ ${2:-} == models ]]; then
      for model in text image speech; do
        [[ -d moderation/models/$model ]] || { echo "no moderation/models/$model, run make moderation-model" >&2; exit 1; }
      done
      export MODERATION_SKIP_IMAGES=false MODERATION_TEXT_MODEL=/models/text MODERATION_IMAGE_MODEL=/models/image
      export MODERATION_SKIP_AUDIO=false MODERATION_SPEECH_MODEL=/models/speech
    fi
    if [[ ${2:-} == mail ]]; then
      export COMPOSE_PROFILES=mail SMTP_ADDR=mail:1025 MAIL_FROM='lumen-stream <no-reply@example.com>'
    fi
    # A key is shown only once, so every start is from the beginning.
    compose --profile mail down -v --remove-orphans
    scripts/retry.sh docker compose -p lumen-tests "${files[@]}" pull -q --ignore-buildable
    compose up -d "$build" --wait --wait-timeout 300 moderation
    MODERATION_API_KEY=$(compose exec -T moderation /moderation create-client platform \
      --scopes check,review,configure,admin --requests-per-minute 10000)
    [[ -z ${GITHUB_ACTIONS:-} ]] || echo "::add-mask::$MODERATION_API_KEY"
    export MODERATION_API_KEY MODERATION_URL=http://moderation:8090
    compose up -d "$build" --wait --wait-timeout 300
    ;;
  demo)
    # The rules of the demo belong to the client whose key the worker has.
    MODERATION_API_KEY=$(docker inspect "$(compose ps -q worker)" --format '{{range .Config.Env}}{{println .}}{{end}}' |
      sed -n 's/^MODERATION_API_KEY=//p')
    export MODERATION_API_KEY MODERATION_URL=http://localhost:$MODERATION_PORT DEMO_API_URL=http://localhost:$API_PORT
    export DATABASE_URL="postgres://lumen:lumen-dev-password@localhost:$POSTGRES_PORT/lumen?sslmode=disable"
    export REDIS_URL=redis://localhost:$REDIS_PORT/0
    export S3_ENDPOINT=http://localhost:$S3_PORT S3_PUBLIC_URL=$PUBLIC_URL
    export S3_ACCESS_KEY=lumen S3_SECRET_KEY=lumen-dev-secret
    export DEMO_PASSWORD='only for the test stack'
    cd backend && go run ./cmd/demo
    ;;
  compose) compose "${@:2}" ;;
  down)
    files=(-f infra/compose.yaml -f infra/edge/compose.yaml) # whichever way it was started
    compose --profile mail down -v --remove-orphans
    ;;
  *)
    grep '^#  ' "$0" >&2
    exit 1
    ;;
esac
