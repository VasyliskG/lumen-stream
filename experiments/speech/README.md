# Probe: Ukrainian speech recognition on a processor

Can the moderation service hear stop words in the sound of a video, without a graphics card and without Python? This folder answers with numbers. It is an experiment: nothing here is a part of the services, and CI does not build it.

**Conclusion: the gate is not passed.** Time and memory are fine, and Go is suitable, but the best model gives the exact stop word in only 72-77 % of clean phrases, and the limit is 80 %. The rules of the service compare whole words exactly, so a word with one wrong letter is lost.

| Condition to continue | Limit | Best model: Parakeet TDT 0.6b v3, int8 | |
| --- | --- | --- | --- |
| A minute of sound, 4 threads | 20 s | 2.0 s (slowest 2.4 s) | passed |
| Memory | 1.5 GB | 1312 MiB | passed |
| Stop words in phrases without noise | 80 % | 77 % and 72 % in two sets of recordings | **not passed** |

If the rules allowed one wrong letter in words of five letters or more, the same recordings would give 89 % and 87 %. That is another rule than the gate describes, and it was tried after the misses were seen, so it is an idea to check and not a pass. See [What could change the answer](#what-could-change-the-answer).

## Models and licenses

| Name here | Model | Runs in | Size, MB | License |
| --- | --- | --- | --- | --- |
| `parakeet` | [NVIDIA Parakeet TDT 0.6b v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3), int8 | ONNX Runtime | 672 | CC-BY-4.0 |
| `whisper-tiny`, `-base`, `-small` | [OpenAI Whisper](https://huggingface.co/openai/whisper-small), int8 | ONNX Runtime | 103, 160, 375 | Apache-2.0 |
| `cpp-tiny`, `-base`, `-small` | the same Whisper, [q8_0](https://huggingface.co/ggerganov/whisper.cpp) | whisper.cpp | 44, 82, 264 | MIT |
| detector | [Silero VAD](https://github.com/snakers4/silero-vad) | ONNX Runtime | 0.6 | MIT |

- The licenses are those that the model cards declare. CC-BY-4.0 allows commercial use, but NVIDIA must be named. The page of the same model on build.nvidia.com names another license of NVIDIA, so read both before a release.
- ONNX Runtime is called through [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) 1.13.8 (Apache-2.0), which has a Go library and brings ONNX Runtime 1.28.2. whisper.cpp is 1.9.6 (MIT), through a small cgo wrapper in `whispercpp.go`.
- `scripts/prepare.sh` and `scripts/build-whisper.sh` keep the exact versions and SHA-256 of every file.
- Python was not needed: both libraries work from Go.
- Not tried: Whisper models tuned for Ukrainian by their users, and the small multilingual FastConformer of NVIDIA, because its license is not clear.

## Stop words in phrases

30 short phrases with stop words from `experiments/moderation/rules.json` (`phrases.tsv`), each in 4 synthetic voices, 120 recordings in total. "Exact" is what the rules of the service would find. "Near" allows one wrong letter in words of five letters or more.

| Model | Clean: exact / near | Street, 10 dB | Street, 0 dB | Music, 5 dB |
| --- | --- | --- | --- | --- |
| `parakeet` | **77 %** / 89 % | 77 % / 90 % | 72 % / 87 % | 71 % / 85 % |
| `cpp-small` | 62 % / 81 % | 58 % / 80 % | 52 % / 74 % | 46 % / 72 % |
| `whisper-small` | 52 % / 70 % | 52 % / 73 % | 40 % / 63 % | 41 % / 63 % |
| `cpp-base` | 52 % / 75 % | 48 % / 73 % | 45 % / 68 % | 38 % / 64 % |
| `whisper-base` | 48 % / 68 % | 44 % / 68 % | 39 % / 61 % | 37 % / 57 % |
| `cpp-tiny` | 41 % / 58 % | 36 % / 61 % | 28 % / 52 % | 27 % / 48 % |
| `whisper-tiny` | 27 % / 56 % | 32 % / 58 % | 25 % / 46 % | 21 % / 45 % |

- The synthetic voice sounds a little different every time. A second set of 120 recordings gave `parakeet` 72 % / 87 % in clean phrases and 75 %, 71 % and 69 % exact with noise. The difference between 72 % and 77 % is six recordings, so do not read much into a few percent.
- **The misses depend on the word, not on the voice.** `parakeet` missed "гнида", "мразі", "наволоч" and "нікчема" in all four voices: "підлагнида", "цім разі", "на волоч", "нікчима". More threads or a cleaner recording do not help here.
- Whisper is better in whisper.cpp than in ONNX Runtime, probably because of different decoding and rounding of the weights. This was not studied.
- **Synthetic voices are the main limitation.** No open set has such words, and nobody recorded them for this probe. People may shout, mumble or speak a mixture of Ukrainian and Russian, so the real result can differ in both directions.

## Wrong words in real speech

[FLEURS](https://huggingface.co/datasets/google/fleurs) `uk_ua` (revision `70bb2e8`, CC-BY-4.0): 250 different sentences of the test part, 46 minutes. That part has only male voices, so there are also 100 sentences of women from the training part, which the models may have seen.

| Model | WER | Exact words of 4+ letters | WER, women |
| --- | --- | --- | --- |
| `parakeet` | 13.5 % | 86.9 % | 8.0 % |
| `parakeet`, even loudness | **7.1 %** | **93.8 %** | 4.7 % |
| `cpp-small` | 24.8 % | 74.6 % | 18.6 % |
| `cpp-small`, even loudness | 20.5 % | 79.1 % | 15.6 % |
| `whisper-small` | 29.1 % | 69.6 % | 21.5 % |
| `cpp-base` | 46.2 % | 53.4 % | |
| `whisper-base` | 51.3 % | 47.8 % | |
| `cpp-tiny` | 60.6 % | 39.7 % | |
| `whisper-tiny` | 68.8 % | 32.3 % | |

- WER counts numbers written with digits ("16" instead of "шістнадцятим") as mistakes.
- **Quiet speech is lost before the model.** A quarter of the test recordings are very quiet, and the detector takes them for silence. Without the detector the WER of `parakeet` is 7.8 %, and 20 dB quieter recordings give 32.4 %. "Even loudness" (`-level`) brings the loudest sample of a recording to 0.9 with a gain of at most 40 dB. It makes the WER 7.1 %, or 6.9 % for the recordings made 20 dB quieter. It does not improve the stop words, because the synthetic phrases are loud enough.
- **False alarms.** The sentences have no stop words. No model gave an exact one. With one wrong letter allowed `parakeet` had 1 alarm in 250 sentences: "крайньому разі" is close to "мразі". "У разі" and "разі" are ordinary words, so such stop words must stay exact. These are encyclopedia sentences, and ordinary talk needs its own check.

## Words where nobody speaks

Ten minutes: four pieces of music without words, a street, a forest, rain, digital silence, quiet and loud hiss, a minute each.

| Model | With the detector | Without it |
| --- | --- | --- |
| `parakeet` | 1 | 4 |
| `cpp-small` | 8 | 32 |
| `whisper-small` | 8 | 37 |
| `cpp-base` | 8 | 30 |
| `whisper-base` | 8 | 364 |
| `cpp-tiny` | 8 | 100 |
| `whisper-tiny` | 24 | 162 |

- With the detector only 49 of 600 seconds reach the model, almost all from one piece of music. Whisper mostly answers "[музика]" there, a remark and not a word of speech. `parakeet` answered "Uh".
- Even loudness did not add words: 1 for `parakeet` and 8 for `cpp-small`.

## Time and memory

Intel Core Ultra 7 255H, a KVM virtual machine with 8 virtual cores and 9.7 GiB of memory, Debian 13, CPU only. A new container for every line, files already in the disk cache, five different minutes. "Speech" is read sentences almost without pauses, the worst case; "phrases" has 18 short phrases in a minute. The time includes the detector, which takes 0.1-0.2 s of it (0.4 s in one run). Memory is the whole process at its peak, about 65 MiB of it is the probe itself.

| Model | Speech, 1 thread: s | 4 threads | 8 threads | Phrases, 4 threads | First answer, s | Memory, MiB |
| --- | --- | --- | --- | --- | --- | --- |
| `parakeet` | 2.9 | **2.0** | 5.0 | 1.8 | 1.0 | 1312 |
| `cpp-small` | 39.5 | 12.3 | 11.3 | 29.0 | 1.8 | 631 |
| `whisper-small` | 28.0 | 20.0 | 24.5 | 13.4 | 1.2 | 1171 |
| `cpp-base` | 11.1 | 3.8 | 3.2 | 8.0 | 0.5 | 313 |
| `whisper-base` | 9.1 | 6.0 | 9.3 | 3.9 | 0.5 | 688 |
| `cpp-tiny` | 5.1 | 2.0 | 2.1 | 3.7 | 0.3 | 236 |
| `whisper-tiny` | 4.8 | 3.2 | 5.8 | 2.1 | 0.3 | 469 |

- The first answer is the time from the start of loading to the first text, with 4 threads.
- Eight threads are slower than four in ONNX Runtime. `parakeet` needs only 2.9 s with one.
- whisper.cpp works on 30 seconds even when a phrase has two, so many short phrases cost more than continuous speech: 29.0 s in a minute for `cpp-small`, over the limit.
- The memory of `parakeet` depends on the longest piece of speech (here at most 25 s), not on the length of the video: after 40 different minutes the model had about the same 1.2 GiB.

## Time of a phrase

30 phrases in one recording with street noise, 1.5 s of silence between them. The detector found all 30. A segment begins 0.2 s before the phrase and ends 0.5 s after it (medians; at most 0.24 and 0.65 s). The numbers do not depend on the model, because the detector gives them.

`parakeet` and whisper.cpp also give the time of every word: in all cases when the stop word was recognized, its time was inside the right phrase (24 of 24 and 21 of 21 for `cpp-small`). Whisper in sherpa-onnx gives no times of words, only the segment is known.

## What could change the answer

In the order of cost:

1. **Record the phrases with real people.** Put the files into `data/phrases/<name>/01.wav` ... `30.wav` (16 kHz, mono) and run `probe words`. The verdict now depends on a synthetic voice, and the distance to the limit is small.
2. **Compare speech with stop words less strictly** than text: one wrong letter in words of five letters or more. It gives 87-89 % here, but needs an independent set of phrases and a check of false alarms on ordinary talk. Exclude the stop words that are one letter away from an ordinary word, such as "мразі" and "разі"; a part of the 87-89 % comes from exactly this pair. A match like this should send a video to a moderator, not reject it.
3. **Other models or tuning on own recordings.** This is outside the probe.

If the task continues, `parakeet` is the choice: it finds the most words, invents the fewest and is the fastest of the accurate ones.

## What to remember for the real analyzer

- **Loudness.** Even it out before the detector, or quiet speech disappears without an error. One loud sound limits the gain of a whole video, so do it for parts of it.
- **Detector.** It must stay: it saves time, gives the times and stops invented words. Cut long speech at pauses.
- **Memory.** The int8 text and image models of the service need about 0.9 GiB, and this one 1.3 GiB more. It should have its own limit and may need its own process.
- **Two copies of ONNX Runtime.** sherpa-onnx brings 1.28.2 and the service uses 1.31.0. Both loaded into one process and recognized a phrase in either order of loading. Work at the same time was not tested.
- **Telemetry.** As in the [first probe](../onnx/README.md), `ORT_DISABLE_TELEMETRY=1` must be set before the start.
- **Language.** `parakeet` chooses the language itself and does not report it. In music it answered in English.

## How to repeat

Linux on x86-64 (AVX2 and AVX-VNNI) with Docker and FFmpeg, 4 GB to download, 8 GB of disk and 5 GB of free memory.

```bash
cd experiments/speech
docker build -t speech-probe .          # also runs go vet and the tests
scripts/prepare.sh                      # models, recordings, synthetic phrases
scripts/quality.sh                      # everything except time, more than an hour; data/results
scripts/bench.sh                        # 1, 4 and 8 threads, on an idle machine

probe() { docker run --rm -v "$PWD/data:/data:ro" speech-probe "$@"; }
probe words -model parakeet -v          # -v prints what was heard instead
probe quality -model parakeet -level
probe silence -model parakeet -vad=false
probe times -model parakeet
```

The image has 87 MB unpacked, without the models. The phrases are spoken by [Supertonic 3](https://huggingface.co/Supertone/supertonic-3) (OpenRAIL). The sounds without speech are from Wikimedia Commons: "Ignite To Light" by PC-ONE and "Hold Music Remix" by Steve Combs (CC BY 4.0), "Corazón salvaje" by Sonatema, "Lag" by Loyalty Freak Music and a forest by dbspin (CC0), a street (public domain), birds and rain in Bourne woods (CC BY-SA 4.0). The repository has only the script that downloads them.
