# Moderation as a whole

How well does the moderation service work with its model, rules and thresholds together? [`experiments/onnx`](../onnx/README.md) measured the models alone. Here a client of its own sends every text to `POST /v1/checks`, the same API that the platform uses.

## Result

Texts of the second half, which neither the rules nor the thresholds have seen. "Stopped" is `review` or `reject`, "rejected" is hidden without a person. In brackets is the 95 % interval.

| Comments of real people (39 violations, 176 good) | Precision | Recall | F1 | Good rejected | Violations missed | To a moderator |
| --- | --- | --- | --- | --- | --- | --- |
| Rules only | 0.71 (0.36-0.92) | 0.13 (0.06-0.27) | 0.22 (0.05-0.38) | 0.00 | 0.87 | 0.03 |
| Model only | 0.62 (0.48-0.75) | 0.72 (0.56-0.83) | 0.67 (0.54-0.78) | 0.09 | 0.28 | 0.02 |
| Rules and model | 0.63 (0.49-0.75) | 0.79 (0.64-0.89) | 0.70 (0.58-0.81) | 0.09 | 0.21 | 0.04 |
| The same, `toxicity` 50 % / 100 % | 0.63 (0.49-0.75) | 0.79 (0.64-0.89) | 0.70 (0.58-0.81) | 0.00 | 0.21 | 0.23 |

| Hard examples (22 violations, 38 good) | Precision | Recall | F1 | Good rejected | Violations missed | To a moderator |
| --- | --- | --- | --- | --- | --- | --- |
| Rules only | 0.50 (0.22-0.78) | 0.18 (0.07-0.39) | 0.27 (0.07-0.46) | 0.00 | 0.82 | 0.12 |
| Model only | 0.75 (0.41-0.93) | 0.27 (0.13-0.48) | 0.40 (0.16-0.60) | 0.05 | 0.73 | 0.02 |
| Rules and model | 0.62 (0.36-0.82) | 0.36 (0.20-0.57) | 0.46 (0.22-0.65) | 0.05 | 0.64 | 0.08 |
| The same, `toxicity` 50 % / 100 % | 0.62 (0.36-0.82) | 0.36 (0.20-0.57) | 0.46 (0.22-0.65) | 0.00 | 0.64 | 0.20 |

- **Rules and model together find the most**, but the intervals overlap: the gain over the model alone is not proven on this number of texts.
- **On hard texts the service misses two of three violations.** It found none of the 9 sarcastic insults and none of the 6 calm texts against groups of people. Automatic moderation here does not replace complaints of viewers and a moderator.
- **Rules cannot tell an insult from a mention.** They stopped 7 of 15 harmless quotes. This is why the rules about insults have the action `review`.
- **Masked words** pass when a sign, a digit or a space divides the word. Latin letters and repeated letters are caught.

All kinds of difficulty, the intervals of every share and the curve are in [`results/report.md`](results/report.md). [`results/errors.csv`](results/errors.csv) explains 15 mistakes; the comments of real people are described there, not quoted.

## Thresholds

The [README of the project](../../README.md#text-model) recommends 50 % for review and 100 % for reject. Rules and model, all texts of the second half:

| `reviewAt` / `rejectAt` | Good texts rejected | Good texts stopped | Violations missed | To a moderator |
| --- | --- | --- | --- | --- |
| 0.5 / 0.9, default | 0.08 (0.05-0.12) | 0.11 (0.07-0.16) | 0.36 (0.25-0.49) | 0.05 (0.03-0.08) |
| 0.5 / 1, recommended | 0.00 (0.00-0.02) | 0.11 (0.07-0.16) | 0.36 (0.25-0.49) | 0.22 (0.18-0.27) |
| 0.99 / 0.999, chosen on the first half | 0.00 (0.00-0.02) | 0.08 (0.05-0.13) | 0.43 (0.31-0.55) | 0.19 (0.15-0.24) |

- **The recommendation holds.** It misses as much as the default and hides no good text without a person. The price is four times more work for the moderator.
- **The review threshold matters little** between 0.3 and 0.95, because the model is almost always sure. The value chosen on the first half, 0.99, stops fewer good texts on the second one but misses more violations, and both differences are within the intervals. There is no reason to leave 0.5.
- **There is no good threshold for `reject`.** Up to 0.995 the service would hide 5 % or more of the good texts. The highest confidence of all 520 texts is 0.9989, so from 0.999 on the model alone rejects nothing.

The rule for the choice was written before the first run (`choose` in `report.go`): the best F1 for review, and for reject the lowest threshold that hides at most 1 % of the good texts.

## Latency

Rules and both models, milliseconds from the start of the request to the end of the answer, [`results/latency.md`](results/latency.md):

| Request | At the same time | Requests | p50 | p95 | p99 | Longest | Requests per second |
| --- | --- | --- | --- | --- | --- | --- | --- |
| comment | 1 | 400 | 13 | 27 | 36 | 44 | 64.9 |
| comment | 4 | 400 | 29 | 88 | 91 | 92 | 97.0 |
| comment | 8 | 400 | 59 | 174 | 183 | 203 | 94.8 |
| description, 4600 characters | 1 | 100 | 751 | 847 | 891 | 899 | 1.3 |
| description, 4600 characters | 4 | 100 | 2945 | 5336 | 6224 | 6229 | 1.2 |
| video, 20 frames | 1 | 100 | 1090 | 1765 | 2043 | 2055 | 0.8 |
| video, 20 frames | 4 | 100 | 4050 | 5435 | 6914 | 6990 | 0.9 |
| video of the platform, 12 frames and 3 texts | 1 | 100 | 690 | 891 | 1153 | 1158 | 1.4 |

Intel Core Ultra 7 255H, a KVM virtual machine with 8 virtual cores and 9.7 GiB of memory, CPU only. The service has its default settings: 4 threads for each model, one run of a model at a time. It took 809 MiB of memory after the measurement. The client and the database were on the same machine.

- **More requests at once do not mean more work done.** A model runs one check at a time, so from 4 comments at once the others wait in a queue, and four long descriptions take 3 s each instead of 0.8 s.
- **Other tests ran on the machine for a part of the time**: at the end of the descriptions 4 at a time and during most of the videos. The numbers for comments and for one description at a time are free of that. The 95th and 99th percentiles of the videos are rather too high. In a run before this one, with more other work, the medians of single requests were within 10 %, but p95 of a description was 1.5 s and p50 of 8 comments at once 107 ms.
- With 100 requests the 99th percentile rests on the two slowest ones.

## Images

This project does not download explicit images, so precision and recall of the image model are unknown. Only its false alarms were measured, see [the numbers](../onnx/README.md#false-alarms-of-the-image-model): 1 of 217 neutral photos and 1 of 162 frames of the demo videos got 0.5 or more.

## Data

| Set | Texts | Violations | Origin |
| --- | --- | --- | --- |
| Comments | 400 | 79 | Telegram comments and reviews from [COSMUS](https://huggingface.co/datasets/YShynkarov/COSMUS), labelled by one person, [not used for training](../onnx/README.md#independent-texts). The repository keeps hashes only |
| Hard examples | 120 | 46 | [`hard.csv`](hard.csv), written for this experiment: sarcasm, quotes, mentions of groups, arguments, surzhyk, masked words, 20 of each |

**Halves.** Comments are divided by their hash, hard examples by number: odd ones are in the first half. The rules and the choice of thresholds may use only the first half; `./moderation texts` prints nothing else. [`rules.json`](rules.json) was committed before the first run.

### Labels

A violation is an insult, a threat, humiliation of a group of people or an advertisement of gambling. The rest is `ok`, also sharp criticism and quotes of somebody else's insult.

The author of an example proposed its label, and a second look confirmed all 120 without a change. To change one, open `hard.csv` in a spreadsheet, and write `violation` or `ok` into the column `confirmed`. It wins over `proposed`. Then count again, the service is not needed:

```bash
go run . report
```

The tables of this file are copied from the report by hand.

## Limits

- **The sets are small**, so the intervals are wide. A kind of difficulty has 20 texts: its numbers show a direction, not a share.
- **The hard examples and the rules have the same author**, who knew the second half of the hard examples too. The rules on hard examples may look better than on unknown texts. The second half of the comments was not read before the first run.
- **The labels of the hard examples were checked, not given blindly.** The person who confirmed them saw the proposed label, so the agreement of 120 of 120 does not measure how clear the examples are.
- **The mix is not natural.** Rough words are over-represented in the comments, and the hard examples are hard on purpose. On a real site fewer texts are violations, so precision would be lower, and fewer would go to a moderator.
- **One person labelled the comments.** Some alarms are arguable: rude words about the enemy are sometimes `ok` and sometimes a violation there.
- The model is measured only for Ukrainian texts, up to 200 characters in the comments.

## How to repeat

Linux on x86-64 with Docker and Go, 4 GB of free memory, 6 GB of disk for the models. The experiment has its own database, Redis and storage, and removes them at the end.

```bash
make moderation-model                   # from the root of the repository, once
cd experiments/moderation
mkdir -p data
docker build -t onnx-probe-python ../onnx/python
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/data:/data" onnx-probe-python sample.py

scripts/run.sh                          # verdicts and report, about 2 minutes
scripts/run.sh latency                  # time, about 8 minutes on an idle machine
./moderation errors -variant both       # wrong verdicts of the second half with the texts
```

`run.sh` sends every text twice with new keys and stops if any verdict or confidence differs. The report also repeats every verdict from the confidence and the rules, and stops if the service decided otherwise, so the curve cannot drift away from the service.

| Part | Version |
| --- | --- |
| Text model | [dardem/xlm-roberta-base-uk-toxicity](https://huggingface.co/dardem/xlm-roberta-base-uk-toxicity) `df92262`, int8, [checksums](../../moderation/internal/toxicity/model.sha256) |
| Image model, only for the latency | [Falconsai/nsfw_image_detection](https://huggingface.co/Falconsai/nsfw_image_detection) `96cb0d0`, int8, [checksum](../../moderation/internal/nsfw/model.sha256) |
| ONNX Runtime | 1.31.0 |
| Rules | [`rules.json`](rules.json): 36 stop words and phrases and a limit of 2 links |
