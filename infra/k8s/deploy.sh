#!/usr/bin/env bash
# Installs or updates the platform. Every step waits for the one before, and a failed
# step leaves the old version working.
#
#   infra/k8s/deploy.sh home|ci
#   KUBECTL="sudo k3s kubectl" infra/k8s/deploy.sh home
set -euo pipefail
cd "$(dirname "$0")"

variant=${1:?"name the variant: home or ci"}
read -ra kubectl <<<"${KUBECTL:-kubectl}"
k() { "${kubectl[@]}" -n lumen "$@"; }
manifests=$(k kustomize "$variant")
apply() { k apply -l "lumen-stream/stage=$1" -f - <<<"$manifests"; }
ready() { for name in "$@"; do k rollout status "$name" --timeout="${READY_TIMEOUT:-600s}"; done; }

if ! k get secret lumen >/dev/null; then
  echo "Create the secret with the passwords first, see docs/kubernetes.md." >&2
  exit 1
fi
# The servers check this too, but PostgreSQL would keep the public password by then.
if grep -q 'APP_ENV: production' <<<"$manifests" &&
  k get secret lumen -o go-template='{{range .data}}{{base64decode .}}{{"\n"}}{{end}}' | grep -q '^lumen-dev-'; then
  echo "The secret has a public password from secret.env.example, set your own." >&2
  exit 1
fi

apply data
ready statefulset/postgres statefulset/redis statefulset/s3

# Migrations and buckets. The old copies still work, so a migration must suit them too.
k delete job prepare-platform prepare-moderation --ignore-not-found
apply setup
for job in prepare-platform prepare-moderation; do
  for ((i = 0; ; i++)); do
    state=$(k get job "$job" -o jsonpath='{.status.conditions[?(@.status=="True")].type}')
    [[ $state != *Complete* ]] || break
    if [[ $state == *Failed* || $i == 300 ]]; then
      echo "$job has failed, the servers are not changed." >&2
      k logs "job/$job" >&2
      exit 1
    fi
    sleep 1
  done
done

apply moderation
ready deployment/moderation
# The key is shown only once, so it goes straight into a secret.
if ! k get secret moderation-client >/dev/null 2>&1; then
  key=$(k exec deployment/moderation -- /moderation create-client platform \
    --scopes check,review,configure,admin --requests-per-minute 10000)
  printf 'MODERATION_URL=http://moderation:8090\nMODERATION_API_KEY=%s\n' "$key" |
    k create secret generic moderation-client --from-env-file=/dev/stdin
fi

apply app
ready deployment/api deployment/worker deployment/web

# A failed copy of the databases must not wait until somebody needs it.
if [[ $variant == home ]]; then
  if ! systemctl is-active -q lumen-backup.timer; then
    echo "WARNING: nothing copies the databases, run: sudo infra/k8s/lumen-backup install" >&2
  elif systemctl is-failed -q lumen-backup.service; then
    echo "WARNING: the last copy of the databases failed, see: journalctl -u lumen-backup" >&2
  fi
fi
