# Helpers of the tests of lumen-update: a small GitHub with its registry, and a server with
# systemd in a container, where the command is installed as on a real one.
# shellcheck shell=bash source-path=SCRIPTDIR
source "$(dirname "${BASH_SOURCE[0]}")/../../k8s/test/lib.sh"

side=$(basename "$0" .sh)
server=lumen-update-$side github=lumen-update-$side-github registry=lumen-update-$side-registry
images=ghcr.io/vasyliskg/lumen-stream
data=$work/data source=$work/source

on() { docker exec -i "$server" bash -ec "$1"; }
messages() { cat "$data/messages" 2>/dev/null || true; }
# says WORDS COMMAND...: the command says this, whether it fails or not
says() {
  local words=$1
  shift
  "$@" >"$work/output" 2>&1 || true
  grep -q -- "$words" "$work/output" || fail "no \"$words\" in: $(tail -n 40 "$work/output")"
}
update() { on "lumen-update $*"; }
# message COUNT WORDS: so many messages with these words have come
message() { [[ $(messages | grep -c -- "$2") == "$1" ]] || fail "not $1 messages \"$2\": $(messages)"; }
installed() { on "tail -n 1 /var/lib/lumen-update/history | cut -d ' ' -f 1"; }
is_installed() { [[ $(installed) == "$1" ]] || fail "$(installed) is installed and not $1: $(tail -n 40 "$work/output")"; }
ok() { echo "OK $* ($(since "$clock") s)" && clock=$(now); }

# start_github NETWORK: main has the files of this folder as they are now
# Without power everything stops at once, but Docker kills one process after another. So the
# command goes first: it would see how its own parts die and have time to begin the way back.
cut_power() { # container...
  docker exec "$server" pkill -KILL -f 'lumen-update now' || fail "the update has ended before the power cut"
  docker kill "$@" >/dev/null
}

start_github() {
  mkdir -p "$data" "$source"
  : >"$data/runs"
  git ls-files -z --cached --others --exclude-standard infra | xargs -0 cp --parents -t "$source"
  mkdir "$source"/{backend,docs}
  git init -q --bare -b main "$data/repository.git"
  git --git-dir="$data/repository.git" config uploadpack.allowFilter true
  git -C "$source" init -q -b main
  git -C "$source" config user.name test
  git -C "$source" config user.email test@example.com
  git -C "$source" config commit.gpgsign false
  git -C "$source" remote add origin "$data/repository.git"
  scripts/retry.sh docker pull -q debian:13-slim >/dev/null
  scripts/retry.sh docker pull -q registry:2 >/dev/null
  docker build -q -t lumen-update-test - >/dev/null <<'END'
FROM debian:13-slim
RUN apt-get -o Acquire::Retries=5 update -q && apt-get -o Acquire::Retries=5 install -yq --no-install-recommends systemd systemd-sysv dbus nftables \
  iproute2 curl unattended-upgrades tzdata openssl certbot wireguard-tools openssh-server procps \
  docker.io docker-cli ca-certificates iputils-ping git jq python3-minimal
RUN useradd -m admin && install -d /home/admin/.ssh && echo key >/home/admin/.ssh/authorized_keys
CMD ["/sbin/init"]
END
  docker run -d --name "$registry" --network "$1" -p 127.0.0.1::5000 registry:2 >/dev/null
  docker run -d --name "$github" --network "$1" -e REGISTRY="http://$registry:5000" -v "$data:/data" -v "$PWD/infra/update/test/github.py:/github.py:ro" \
    lumen-update-test sh -c 'git config --system safe.directory "*"
      git daemon --export-all --base-path=/data & exec python3 /github.py' >/dev/null
}

# commit TEXT: what is changed in $source goes to main, $new is its number
commit() {
  git -C "$source" add -A
  git -C "$source" commit -q -m "$1"
  git -C "$source" push -q origin main
  new=$(git -C "$source" rev-parse HEAD)
}
# ci RESULT [EVENT [BRANCH]]: CI has ended for $new
ci() {
  jq -nc --arg sha "$new" --arg result "$1" --arg event "${2:-push}" --arg branch "${3:-main}" \
    '{head_sha: $sha, conclusion: $result, event: $event, head_branch: $branch}' >>"$data/runs"
}
# manual NUMBER SERVERS TEXT: a version that needs a person
manual() {
  sed -i "s/^[0-9]*\$/$1/" "$source/infra/update/manual"
  printf '\n## %s %s\n%s\n' "$1" "$2" "$3" >>"$source/infra/update/manual"
}

# settings NAME=VALUE...: of lumen-update on the server, before its installation
settings() {
  printf '%s\n' "REPOSITORY=git://$github/repository.git" "API=http://$github/api" "REGISTRY=http://$github" \
    "IMAGES=$images" "TELEGRAM_URL=http://$github" "$@" |
    on 'install -d -m 700 /etc/lumen-update && cat >/etc/lumen-update/update.conf'
}

# watch_site FILE COMMAND...: asks five times a second and writes the time of every answer
watch_site() {
  local file=$1
  shift
  while true; do
    if "$@" >/dev/null 2>&1; then now >>"$file"; fi
    sleep 0.2
  done
}
longest_break() { awk 'last && $1 - last > longest { longest = $1 - last } { last = $1 } END { printf "%.1f", longest / 1e9 }' "$1"; }
