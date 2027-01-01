#!/usr/bin/env bash
# Kills the servers as a crash would (SIGKILL) and measures how soon everything works.
#
#   failures.sh [api] [database] [worker], all of them by default
set -euo pipefail
source "$(dirname "$0")/lib.sh"
[[ $# -gt 0 ]] || set -- api database worker

catalog() { curl -fsS --max-time 2 -H "X-Forwarded-For: 10.9.$((RANDOM % 256)).$((RANDOM % 256))" $site/api/v1/videos; }
catalog_fails() { ! catalog; }

long_video() {
  sign_up_author author
  make_video 120 1280x720 "$work/file.mp4"
  video=$(upload author "$work/file.mp4")
  busy() { [[ -n $(converting) ]]; }
  until_ok 60 busy
  sleep 3
}

published() {
  until_ok 400 has_status author "$video" published
  watch guest "$video" || fail "the video does not play"
}

# The video is published with its first quality, and AV1 is the last one.
complete() { [[ $(as author GET "$site/api/v1/videos/$video/hls/master.m3u8") == *-av1.m3u8* ]]; }

for what in "$@"; do
  case $what in
    api)
      catalog >/dev/null
      start=$(now)
      docker exec $node sh -c 'kill -9 $(ps -o pid,comm | awk "\$2 == \"api\" { print \$1 }")'
      until_ok 10 catalog_fails
      until_ok 120 catalog
      echo "api: works again after $(since "$start") s"
      ;;
    database)
      long_video
      start=$(now)
      # The pod is deleted too, so the data has to come from the volume.
      k delete pod postgres-0 --force --grace-period=0 >/dev/null 2>&1
      until_ok 10 catalog_fails
      until_ok 300 catalog
      echo "database: works again after $(since "$start") s"
      published
      echo "database: the video is published after $(since "$start") s"
      until_ok 600 complete # the next check needs a worker that has nothing else to do
      ;;
    worker)
      long_video
      pod=$(converting | head -1)
      restarts() { k get "$pod" -o jsonpath='{.status.containerStatuses[0].restartCount}'; }
      before=$(restarts)
      restarted() { [[ $(restarts) -gt $before ]] && k wait "$pod" --for=condition=Ready --timeout=1s; }
      start=$(now)
      docker exec $node sh -c 'kill -9 $(ps -o pid,ppid,comm | awk "\$3 == \"ffmpeg\" { print \$2; exit }")'
      until_ok 60 restarted
      echo "worker: works again after $(since "$start") s"
      published
      echo "worker: the video is published after $(since "$start") s"
      until_ok 600 complete
      echo "worker: all qualities are ready after $(since "$start") s"
      ;;
    *) fail "unknown server: $what" ;;
  esac
done
