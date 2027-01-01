#!/usr/bin/env bash
# Prepares five clips of 8 seconds without loss of quality: fetch.sh FOLDER
# Needs curl, FFmpeg and 2 GB of traffic. The files of Xiph are large and not compressed, so
# only the bytes of the chosen frames are loaded.
set -euo pipefail
cd "$1"
xiph=https://media.xiph.org/video/derf/y4m

# clip NAME FILE BYTES_IN_PICTURE FIRST_FRAME FRAMES
clip() {
  local name=$1 url="$xiph/$2.y4m" frame=$(($3 + 6)) header # "FRAME\n" stands before each picture
  header=$(curl -fsS -r 0-199 "$url" | head -n 1 | tr -d '\0')
  local start=$((${#header} + 1 + $4 * frame))
  { echo "$header"; curl -fsS -r "$start-$((start + $5 * frame - 1))" "$url"; } |
    ffmpeg -v error -nostdin -y -f yuv4mpegpipe -i pipe:0 \
      -vf setsar=1,format=yuv420p -c:v libx264 -preset ultrafast -qp 0 "$name.mkv"
}

clip talk KristenAndSara_1280x720_60 $((1280 * 720 * 3 / 2)) 0 480 &
clip sport touchdown_pass_1080p $((1920 * 1080 * 2)) 60 240 &
clip cartoon sintel_trailer_2k_1080p24 $((1920 * 1080 * 3 / 2)) 600 192 &
clip dark elephants_dream_1080p24 $((1920 * 1080 * 3 / 2)) 3696 192 &
# A page of text that scrolls, stands still and scrolls again, as in a lesson on programming.
ffmpeg -v error -nostdin -y -f lavfi -i color=0x1e1e1e:size=1920x1080:rate=30:duration=8 \
  -vf "drawtext=font=monospace:textfile=$(realpath "$OLDPWD/$(dirname "$0")")/../main.go:expansion=none:fontsize=26:fontcolor=0xd4d4d4:x=60:y='40-400*floor(t/2)-400*max(0,mod(t,2)-1)',format=yuv420p" \
  -c:v libx264 -preset ultrafast -qp 0 text.mkv &
failed=0
for job in $(jobs -p); do wait "$job" || failed=1; done
exit $failed
