#!/usr/bin/env bash
# Downloads the models and the recordings into data/, checks their hashes, brings
# all sounds to 16 kHz and lets a synthetic voice say the phrases. Needs FFmpeg,
# the image speech-probe, 4 GB to download and 8 GB of disk.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p data/downloads data/test data/women data/nospeech
cd data

fetch() { # sha256 name url
  local file=downloads/$2
  [[ -f $file ]] || { curl -fsSL -A speech-probe/1.0 --retry 4 --retry-delay 15 -o "$file.part" "$3" && mv "$file.part" "$file"; }
  echo "$1  $file" | sha256sum --check --quiet
}
unpack() { tar -xf "downloads/$1" --no-same-owner; }
convert() { ffmpeg -nostdin -loglevel error -y "${@:3}" -i "$1" -ac 1 -ar 16000 -c:a pcm_s16le "$2"; }

release=https://github.com/k2-fsa/sherpa-onnx/releases/download
while read -r hash group name; do
  fetch "$hash" "$name.tar.bz2" "$release/$group/$name.tar.bz2"
  unpack "$name.tar.bz2"
done <<'LIST'
c46116994e539aa165266d96b325252728429c12535eb9d8b6a2b10f129e66b1 asr-models sherpa-onnx-whisper-tiny
911b2083efd7c0dca2ac3b358b75222660dc09fb716d64fbfc417ba6c99ff3de asr-models sherpa-onnx-whisper-base
486a46afbb7ba798507190ffe02fea2dd726049af212e774537efac6afb210a6 asr-models sherpa-onnx-whisper-small
45894326b0394a80b928be7f80dad937e94275acd0ebbd8de356c95f4d539f9d asr-models sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8
82fa96f91c4ef8abaae3a14a3f4153facf88bed821d1f7331cec2700f432c427 tts-models sherpa-onnx-supertonic-3-tts-int8-2026-05-11
LIST
# One file of an archive is closed for others, and the container has another user.
chmod -R a+rX sherpa-onnx-*
fetch 9e2449e1087496d8d4caba907f23e0bd3f78d91fa552479bb9c23ac09cbb1fd6 silero_vad.onnx "$release/asr-models/silero_vad.onnx"
cp downloads/silero_vad.onnx .

ggml=https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1
while read -r hash name; do
  fetch "$hash" "$name" "$ggml/$name"
  ln -f "downloads/$name" .
done <<'LIST'
c2085835d3f50733e2ff6e4b41ae8a2b8d8110461e18821b09a15c40c42d1cca ggml-tiny-q8_0.bin
c577b9a86e7e048a0b7eada054f4dd79a56bbfa911fbdacf900ac5b567cbb7d9 ggml-base-q8_0.bin
49c8fb02b65e6049d5fa6c04f81f53b867b5ec9540406812c643f177317f779f ggml-small-q8_0.bin
LIST

fleurs=https://huggingface.co/datasets/google/fleurs/resolve/70bb2e84b976b7e960aa89f1c648e09c59f894dd/data/uk_ua
fetch 1c2a1bc5afafc576a68902f8dcc5f2c2313e454742674cfedc3a053be7418114 test.tar.gz "$fleurs/audio/test.tar.gz"
fetch afabf1e7e138632dd65781a768257b9d86c591175ae08e8ca201d00081815d49 test.tsv "$fleurs/test.tsv"
fetch 06578dd3086a25403a2e50500f735b05b50368870a1f257963a430be0ed16955 train.tar.gz "$fleurs/audio/train.tar.gz"
fetch b461d6153cffe11466983914f24a5cdc5b99498c1997a4c8364386d7750f1a5e train.tsv "$fleurs/train.tsv"
cp downloads/test.tsv test.tsv
# The test part has only male voices, so 100 sentences of women come from the
# training part.
awk -F'\t' '$7 == "FEMALE" && !seen[$1]++ && ++count <= 100' downloads/train.tsv >women.tsv
export -f convert
extract() { # archive part
  cut -f2 "$2.tsv" | sed "s|^|${1%%.*}/|" >wanted
  mkdir -p unpacked && tar -xf "downloads/$1" -C unpacked --no-same-owner -T wanted
  sed 's|.*/||' wanted | xargs -P 6 -I{} bash -c 'convert "unpacked/$1/$3" "$2/$3"' _ "${1%%.*}" "$2" {}
  rm -r wanted unpacked
}
extract test.tar.gz test
extract train.tar.gz women

commons=https://commons.wikimedia.org/wiki/Special:FilePath
while read -r hash name begin file; do
  fetch "$hash" "$name.source" "$commons/$file"
  convert "downloads/$name.source" "nospeech/$name.wav" -ss "$begin" -t 90
done <<'LIST'
258a1f0365d9c575e1126db076d52e75daba687366f028ed6c3bae792cf5de12 music1 60 PC-ONE_-_02_-_Ignite_To_Light_Instrumental_Acoustic.ogg
257c0bbc8e505c478ab671d7884b074736a261d253c48fa71332ee5fb7d785ed music2 60 Sonatema_-_Coraz%C3%B3n_salvaje_(Instrumental).wav
ed3f3f0991cb660ce8ea267314aa9417f8d9c78f9ecaab88b31735cb4909d5c1 music3 10 Steve_Combs_-_15_-_Hold_Music_Remix.ogg
603387bfdbcdbe56185017f960b72b71fd7066ce949aa4a41a3dcba31c7fe842 music4 60 Loyalty_Freak_Music_-_06_-_Lag.ogg
50e5eb59b296580340898f16e737f826a9fd7fef6fc45b07bb3e0318a9e58495 street1 30 Sunday_in_the_city_street_noise1.ogg
fc18e3b7cb137a06edc54403c5761e97d096394d28351c9a80b30395f90daf38 forest 30 245286_dbspin_grunewald.wav
bcff5881a7a2d00bbd084c399e9e18e748ae121924260b08fec10df3bc45e908 rain 0 Bourne_woods_Birdsong_and_rain_2020-06-17_0748.mp3
LIST

docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/data" speech-probe speak
for file in spoken/*/*.wav; do
  mkdir -p "phrases/$(basename "$(dirname "$file")")"
  convert "$file" "phrases/${file#spoken/}"
done
