#!/usr/bin/env bash
# Installs FFmpeg on a computer of GitHub. Their mirror of Ubuntu does not always break, sometimes
# it is only slow, and then apt would wait for it. So a download has a limit, and after it the
# next mirror goes on from the same place. Only the download is stopped, never the installation.
set -euo pipefail

mirrors=/etc/apt/apt-mirrors.txt
download='apt-get update -q && apt-get install -yqd --no-install-recommends ffmpeg'
for limit in 90 180 600; do
  if sudo timeout -k 10 "$limit" sh -c "$download"; then
    exec sudo apt-get install -yq --no-install-recommends ffmpeg
  fi
  echo "no FFmpeg in $limit s, the next mirror" >&2
  # The first line is the mirror with the highest priority. The last one stays.
  [[ ! -f $mirrors || $(wc -l <"$mirrors") -lt 2 ]] || sudo sed -i 1d "$mirrors"
done
exit 1
