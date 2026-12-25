# Probe: moderation models in Go

Can Go run the moderation models, or does the analyzer need Python? This folder answers with numbers. It is an experiment: nothing here is a part of the services, and CI does not build it.

**Conclusion: Go is suitable.** The tokens are the same as in Python, the float32 models give the same answers, and the time stays within the limits. The weak place is not Go but the quality of the first text model, see [Quality](#quality-of-the-text-models).

| Reason to go back to Python | Limit | Result |
| --- | --- | --- |
| Tokens differ from the reference | any | 0 of 5263 texts |
| 95 % of text checks | 300 ms | 20 ms for real comments, 227 ms for 512 tokens (float32, 4 threads) |
| 95 % of image checks | 1 s | 116 ms (float32, 4 threads) |
| Stable work in a container | 10 minutes | no errors, memory +5 MiB (int8) and +6 MiB (float32) after the first 30 s |

One condition: with **one** thread a text of 512 tokens does not fit into 300 ms, it takes 748 ms in float32 and 306 ms in int8. Long texts need more threads; 4 are enough for both.

## Models and licenses

| Name here | Model | Revision | License |
| --- | --- | --- | --- |
| `text` | [ukr-detect/ukr-toxicity-classifier](https://huggingface.co/ukr-detect/ukr-toxicity-classifier) | `a12b21a` | OpenRAIL++ |
| `text2` | [dardem/xlm-roberta-base-uk-toxicity](https://huggingface.co/dardem/xlm-roberta-base-uk-toxicity) | `df92262` | OpenRAIL++ |
| `image` | [Falconsai/nsfw_image_detection](https://huggingface.co/Falconsai/nsfw_image_detection) | `96cb0d0` | Apache-2.0 |

The licenses are those that the model cards declare. Both text models are made from XLM-RoBERTa (MIT), the image model from ViT (Apache-2.0). OpenRAIL++ allows use and distribution, also commercial, but it lists forbidden uses, and these limits must be passed on together with the model. The labelled texts come from [ukr-detect/ukr-toxicity-dataset](https://huggingface.co/datasets/ukr-detect/ukr-toxicity-dataset) (`7ce81ee`, OpenRAIL). They are posts of real people, so the repository has only the script that downloads them.

## Same answers as in Python

The reference is PyTorch with Transformers. "Verdict" means `allow`, `review` or `reject` with the default thresholds of the moderation service, 0.5 and 0.9.

| Check | Result |
| --- | --- |
| Tokens | the same for 263 own texts (apostrophes, emoji, mixed alphabets, invisible characters, lengths around 512 tokens) and 5000 texts of the dataset |
| `text`, `text2` float32 | 663 texts, no verdict changed, logits differ by at most 0.0001 |
| `text` int8 | 3 of 663 verdicts changed; int8 against float32 on the whole dataset: 50 of 5000 |
| `text2` int8 | 36 of 663 verdicts changed; int8 against float32 on the whole dataset: 103 of 5000 |
| Prepared pixels | PNG: identical; JPEG and WebP: 0.1 of 255 on average, at most 14, because the decoders round differently |
| `image` float32 | 63 pictures, no verdict changed, logits differ by at most 0.11 |
| `image` int8 | 63 pictures, no verdict changed, logits differ by at most 0.32 |

All pictures are neutral and the model is sure about each of them, so "no verdict changed" says little about the image model near the thresholds. The logits say more.

## Quality of the text models

The whole crowdsourced dataset, 2500 toxic and 2500 neutral texts, toxic from 0.5:

| Model | Precision | Recall | F1 | Macro F1 |
| --- | --- | --- | --- | --- |
| `text` float32 | 0.969 | 0.152 | 0.263 | 0.482 |
| `text` int8 | 0.969 | 0.140 | 0.244 | 0.471 |
| `text2` float32 | 0.958 | 0.965 | 0.961 | 0.961 |
| `text2` int8 | 0.966 | 0.953 | 0.959 | 0.960 |

From 0.9 the numbers are nearly the same, because both models are almost always sure:

| Model | Precision | Recall | F1 |
| --- | --- | --- | --- |
| `text` float32 | 0.971 | 0.150 | 0.259 |
| `text` int8 | 0.969 | 0.137 | 0.240 |
| `text2` float32 | 0.963 | 0.963 | 0.963 |
| `text2` int8 | 0.972 | 0.945 | 0.958 |

- `text` misses 85 % of the toxic texts. The 0.99 in its model card is for a test set that was collected in the same way as its training set.
- The numbers of `text2` are **too good**: it was trained on this dataset. Its training log (563 steps per epoch, 500 texts for evaluation) fits 4500 of the 5000 texts. Its model card gives F1 0.906, but an independent set is needed to compare the two models.

## Independent texts

No suitable labelled Ukrainian set was found in December 2026 (Hugging Face, GitHub, Zenodo, papers):

| Set | Why not |
| --- | --- |
| [ukr-detect/ukr-toxicity-dataset](https://huggingface.co/datasets/ukr-detect/ukr-toxicity-dataset) and the copies in `textdetox` | `text2` was trained on it |
| [ukr-toxicity-dataset-seminatural](https://huggingface.co/datasets/ukr-detect/ukr-toxicity-dataset-seminatural) | labels by keywords; training set of `text` |
| [Dmytrir510/ukr-tweets-sentiment-toxicity-sarcasm](https://huggingface.co/datasets/Dmytrir510/ukr-tweets-sentiment-toxicity-sarcasm), MIT, 1795 tweets | 753 texts, among them 319 of 359 toxic ones, are also in the training set of `text2`; 40 toxic texts are left, and nothing says who made the labels |
| [Stetsenko, 2023](https://arxiv.org/abs/2311.10514), 2043 tweets | a model made a part of the labels; the paper forbids to pass the texts on |

So the texts need labels made by a person. `python/sample.py` takes 400 short Ukrainian texts from [YShynkarov/COSMUS](https://huggingface.co/datasets/YShynkarov/COSMUS) (`2dceb00`, MIT): Telegram comments and reviews of 2022-2024. Texts that are also in the training sets above are left out; there were 3. To keep enough toxic texts, 150 have rough words, 150 are negative and 100 are other ones, so the share of toxic texts does not show how often they really occur, and explicit words are over-represented.

```bash
python sample.py                        # data/labelling.csv, always the same texts, with the labels
probe quality -model text -labels /data/labelling.csv    # both precisions, from 0.5 and 0.9, and all mistakes
probe quality -model text2 -labels /data/labelling.csv
```

One person labelled all 400 texts, 79 as toxic. `python/labels.csv` keeps the labels with hashes of the texts, not the texts themselves:

| Model | From | Precision | Recall | F1 | Macro F1 | False alarms | Missed |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `text` float32 | 0.5 | 0.750 | 0.076 | 0.138 | 0.516 | 2 | 73 |
| `text` float32 | 0.9 | 0.750 | 0.076 | 0.138 | 0.516 | 2 | 73 |
| `text` int8 | 0.5 | 0.714 | 0.063 | 0.116 | 0.505 | 2 | 74 |
| `text` int8 | 0.9 | 0.714 | 0.063 | 0.116 | 0.505 | 2 | 74 |
| `text2` float32 | 0.5 | 0.594 | 0.759 | 0.667 | 0.785 | 41 | 19 |
| `text2` float32 | 0.9 | 0.615 | 0.747 | 0.674 | 0.792 | 37 | 20 |
| `text2` int8 | 0.5 | 0.679 | 0.722 | 0.699 | 0.811 | 27 | 22 |
| `text2` int8 | 0.9 | 0.692 | 0.684 | 0.688 | 0.806 | 24 | 25 |

- The service uses `text2` in int8. `text` finds only 5 or 6 of 79 toxic texts. On this set int8 is not worse than float32, and it is faster and smaller, but the two disagree on 25 of 400 verdicts.
- F1 of `text2` falls from 0.96 on its training set to 0.70 here.
- The set is small. The 95 % intervals (Wilson) for `text2` int8 from 0.5 are 0.57-0.77 for precision and 0.61-0.81 for recall, so the difference between int8 and float32 is not proven. With one person there is no measure of agreement.
- The precision holds only for this set: rough words are over-represented in it.
- The threshold 0.9 changes little, because the model is almost always sure. A higher threshold does not remove the false alarms.
- **False alarms** of `text2`: swearing at nobody (surprise, complaints about life), rough words about the enemy in war news, and a rude word inside a neutral one, such as a kind of berry.
- **Missed** by `text2`: insults without profanity, such as "дебіл", "виродки", "сволота" or "тварюки" next to a complaint, sarcasm, and distorted words.

## Insults in long texts

A window of 512 tokens is not enough to find an insult: among neutral words the model does not see it. 80 toxic comments of the dataset were added one by one to the end of neutral texts of about 500 tokens (`text2` int8, from 0.5):

| How the text is checked | Found | False alarms in 60 real calm posts longer than 700 characters |
| --- | --- | --- |
| The comment alone, for comparison | 92 % | |
| Windows of 512 tokens | 0 % | 0 % |
| Windows of 128 tokens | 9 % | 0 % |
| Windows of 64 tokens | 10 % | 0 % |
| Windows of 512 tokens and every sentence | 90 % | 2 % |

The comments come from the training set of `text2`, so only the difference between the rows matters. The price is more false alarms in short texts too: 7 % instead of 5 % of the neutral dataset texts that have several sentences. The calm posts are COSMUS texts that people called neutral or positive.

## False alarms of the image model

All pictures are neutral, so every answer from 0.5 is a false alarm:

| Pictures | Count | int8: from 0.1 / 0.5 / 0.9 | float32: from 0.1 / 0.5 / 0.9 |
| --- | --- | --- | --- |
| Beach, swimming, surfing | 52 | 0 / 0 / 0 | 0 / 0 / 0 |
| Sport | 148 | 0 / 0 / 0 | 0 / 0 / 0 |
| Faces | 17 | 1 / 1 / 1 | 1 / 1 / 1 |
| Frames of all videos of `make demo` | 162 | 5 / 1 / 0 | 5 / 2 / 0 |

- The photos are from [COCO](https://cocodataset.org) val2017, only those with a free license (CC BY, CC BY-SA or no known restrictions), chosen by their captions: `python/neutral.py`. The groups are rough, and there are few close-ups of faces.
- The alarm among the faces is a man with open wounds: 0.99. In the videos it is a frozen drop of water (int8 0.72, float32 0.64) and, only in float32, a frame of the film "Sintel" (0.71, int8 0.19).
- The service uses **int8**: it has no more false alarms than float32 here, is two to three times faster and needs a third of the memory. Near the thresholds the two can disagree by half of the scale, as in "Sintel".
- **Recall is not measured.** That needs explicit images, and this project does not download them. The [model card](https://huggingface.co/Falconsai/nsfw_image_detection) publishes only an accuracy of 0.98 on a closed set of the authors.

```bash
python neutral.py                       # data/neutral, needs 250 MB of downloads
probe images -precision int8            # all answers from 0.1 and a summary
probe images -precision float32
```

## Time and memory

Intel Core Ultra 7 255H, a KVM virtual machine with 8 virtual cores and 9.7 GiB of memory, Debian 13, ONNX Runtime 1.31.0, CPU only. The virtual machine does not see which cores are fast and which are economical. One check at a time, a new container for every line, files already in the disk cache. The time includes tokenization, or decoding and resizing of a 1280x720 JPEG. "Comments" are texts of the dataset (median 21 tokens), "long" is 512 tokens, the maximum of the model.

| Input | Model | 1 thread: p50 / p95, ms | 4 threads | 8 threads | Start, s | Memory, MiB | Peak, MiB |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Text, comments | float32 | 37 / 59 | 14 / 20 | 12 / 18 | 1.51 | 1727 | 2254 |
| Text, comments | int8 | 12 / 20 | 6 / 8 | 5 / 8 | 0.92 | 753 | 920 |
| Text, long | float32 | 719 / 748 | 224 / 227 | 182 / 194 | 1.72 | 1755 | 2245 |
| Text, long | int8 | 302 / 306 | 98 / 99 | 80 / 86 | 0.92 | 777 | 913 |
| Image | float32 | 273 / 298 | 92 / 116 | 88 / 99 | 0.48 | 596 | 601 |
| Image | int8 | 100 / 121 | 42 / 56 | 47 / 57 | 0.25 | 183 | 184 |

The start (time until the first answer) and the memory are for 4 threads. The peak is reached while the model loads; the container needs that much memory. `text2` has the same architecture as `text`, so it was not measured separately.

Ten minutes without a pause, one text and one image at a time in the same process, texts of all lengths, 2 threads for each model:

| Models | Checks | After 30 s, MiB | After 5 min | After 10 min | Peak |
| --- | --- | --- | --- | --- | --- |
| int8 | 37120 texts, 4929 images | 885 | 887 | 890 | 919 |
| float32 | 16721 texts, 2503 images | 2216 | 2219 | 2222 | 2252 |

The memory moves up and down by a few MiB and grows by less than 1 %. Ten minutes cannot rule out a very slow leak. The two runs went at the same time on separate cores, and other work ran on the machine, so the numbers of checks are not a measure of speed.

The image has 76 MB unpacked and 29 MB to download, without the models. The models take 1112 MB (text) and 343 MB (image) in float32, 279 MB and 89 MB in int8.

## What to remember for the real analyzer

- **Padding.** `tokenizer.json` of both text models asks to pad every text to 512 tokens. Transformers ignores it, the Go library does not. Without `"padding": null` a short comment costs as much as the longest one, and the padding must also be masked. `convert.py` changes the file.
- **Zero byte.** The Go library passes the text as a C string, so everything after `\x00` is lost: an insult could hide there. The probe replaces the byte before tokenization.
- **Telemetry.** The official builds of ONNX Runtime [send usage events to Microsoft](https://github.com/microsoft/onnxruntime/blob/v1.31.0/docs/Privacy.md) by default, on Linux too. `ORT_DISABLE_TELEMETRY=1` must be set before the library starts; `DisableTelemetry()` of the Go library is too late for the first event.
- **WebP colors.** `golang.org/x/image/webp` returns limited-range colors in a type that Go converts as full-range. Without a correction the pixels were wrong by 9 of 255 on average.
- **Resizing.** The probe repeats the bilinear filter of Pillow, about 100 lines. The probe does not handle EXIF rotation, the analyzer in `moderation/internal/imageprep` does.
- **Versions.** `onnxruntime_go` works with one version of the C API: 1.38.0 needs ONNX Runtime 1.31. Update them together.
- **Build.** cgo, glibc and libstdc++ are required, so the static image of the service would change to `distroless/cc`.
- **Waiting threads.** By default the threads of ONNX Runtime keep a core busy for a while after their work. With two models on 4 cores a video with 20 frames and its texts took 2.7 s instead of 1.2 s, so the service sets `session.intra_op.allow_spinning` to 0. On 8 cores there is no difference.
- **Int8 or float32.** Int8 is two to three times faster and needs less than half of the memory, but it flips 1-2 % of verdicts, sometimes from sure to sure. The averages in the quality table hide this.

## How to repeat

Linux on x86-64 with Docker, about 8 GB of disk and 5 GB of free memory. Python is only for the conversion and the reference answers.

```bash
cd experiments/onnx
mkdir -p data
docker build -t onnx-probe-python python
docker build -t onnx-probe .            # also runs go vet and the tests

python() { docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/data:/data" onnx-probe-python "$@"; }
probe() { docker run --rm -v "$PWD/data:/data:ro" onnx-probe "$@"; }

for model in text text2 image; do
  python convert.py "$model"            # data/<model>/float32.onnx and int8.onnx
  python reference.py "$model"          # data/reference/<model>.jsonl
done
for model in text text2 image; do
  probe parity -model "$model" -precision float32
  probe parity -model "$model" -precision int8
done
probe quality -model text
probe quality -model text2
scripts/bench.sh                        # 1, 4 and 8 threads, about 6 minutes
probe soak -precision int8 -threads 2   # 10 minutes
probe soak -precision float32 -threads 2
```

To build the probe without Docker, install g++, run `scripts/fetch-libs.sh lib`, set `CGO_LDFLAGS=-L$PWD/lib` and pass `-data data -library lib/libonnxruntime.so.1.31.0`.
