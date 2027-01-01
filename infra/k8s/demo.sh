#!/usr/bin/env bash
# Demo data on the home server, see docs/kubernetes.md. Needs Go and, to add, FFmpeg.
#
#   DEMO_ALLOW_PRODUCTION=yes infra/k8s/demo.sh add      asks for DEMO_PASSWORD
#   DEMO_ALLOW_PRODUCTION=yes infra/k8s/demo.sh remove   deletes only the demo accounts
set -euo pipefail
cd "$(dirname "$0")/../../backend"

read -ra kubectl <<<"${KUBECTL:-sudo k3s kubectl}"
k() { "${kubectl[@]}" -n lumen "$@"; }

case ${1:-} in
  add)
    arguments=()
    if [[ -z ${DEMO_PASSWORD:-} ]]; then
      read -rsp 'Password for the demo accounts, at least 20 characters: ' DEMO_PASSWORD
      echo
    fi
    export DEMO_PASSWORD
    ;;
  remove) arguments=(remove) ;;
  *)
    grep '^#  ' "$0" >&2
    exit 1
    ;;
esac

password=$(k get secret lumen -o go-template='{{.data.POSTGRES_PASSWORD | base64decode}}')
work=$(mktemp -d)
# The database has no port on the computer, so there is a tunnel while the command works.
# It runs without sudo: a process of root could not be stopped at the end.
(umask 077 && k config view --raw --minify >"$work/config")
[[ ${kubectl[0]} != sudo ]] || kubectl=("${kubectl[@]:1}")
"${kubectl[@]}" --kubeconfig "$work/config" -n lumen port-forward pod/postgres-0 :5432 >"$work/tunnel" 2>&1 &
tunnel=$!
trap 'kill "$tunnel" 2>/dev/null || true; rm -rf "$work"' EXIT
for ((i = 0; i < 100; i++)); do
  port=$(sed -n 's/^Forwarding from 127\.0\.0\.1:\([0-9]*\) .*/\1/p' "$work/tunnel")
  [[ -z $port ]] || break
  sleep 0.1
done
[[ -n $port ]] || { cat "$work/tunnel" >&2; exit 1; }

# This cluster is the real site, whatever .env of the developer says. The command does not
# use Redis and the storage, but the common settings ask for them.
export APP_ENV=production DATABASE_URL="postgres://lumen:$password@127.0.0.1:$port/lumen?sslmode=disable"
export DEMO_API_URL=${DEMO_API_URL:-http://localhost:30080}
export REDIS_URL=redis://unused S3_ENDPOINT=http://unused S3_PUBLIC_URL=http://unused S3_ACCESS_KEY=unused S3_SECRET_KEY=unused
unset SMTP_ADDR EDGE_KEY MODERATION_URL
go run ./cmd/demo "${arguments[@]}"
