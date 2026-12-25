# Results

Made by `moderation report`, do not edit. The words are explained in [README.md](../README.md).

Confirmed labels of the hard examples: 0 of 120. **The labels of the hard examples are a proposal, the numbers may change.**

## Variants

Only the second half of the texts, which neither the rules nor the thresholds have seen. In brackets is the 95 % interval.

### Comments of real people: 39 violations, 176 good texts

| Variant | Precision | Recall | F1 | Good texts rejected | Good texts stopped | Violations missed | Sent to a moderator |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `rules` | 0.71 (0.36-0.92) | 0.13 (0.06-0.27) | 0.22 (0.05-0.38) | 0.00 (0.00-0.02) | 0.01 (0.00-0.04) | 0.87 (0.73-0.94) | 0.03 (0.02-0.07) |
| `model` | 0.62 (0.48-0.75) | 0.72 (0.56-0.83) | 0.67 (0.54-0.78) | 0.09 (0.05-0.14) | 0.10 (0.06-0.15) | 0.28 (0.17-0.44) | 0.02 (0.01-0.05) |
| `both` | 0.63 (0.49-0.75) | 0.79 (0.64-0.89) | 0.70 (0.58-0.81) | 0.09 (0.05-0.14) | 0.10 (0.07-0.16) | 0.21 (0.11-0.36) | 0.04 (0.02-0.07) |
| `recommended` | 0.63 (0.49-0.75) | 0.79 (0.64-0.89) | 0.70 (0.58-0.81) | 0.00 (0.00-0.02) | 0.10 (0.07-0.16) | 0.21 (0.11-0.36) | 0.23 (0.18-0.29) |

### Hard examples: 22 violations, 38 good texts

| Variant | Precision | Recall | F1 | Good texts rejected | Good texts stopped | Violations missed | Sent to a moderator |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `rules` | 0.50 (0.22-0.78) | 0.18 (0.07-0.39) | 0.27 (0.07-0.46) | 0.00 (0.00-0.09) | 0.11 (0.04-0.24) | 0.82 (0.61-0.93) | 0.12 (0.06-0.22) |
| `model` | 0.75 (0.41-0.93) | 0.27 (0.13-0.48) | 0.40 (0.16-0.60) | 0.05 (0.01-0.17) | 0.05 (0.01-0.17) | 0.73 (0.52-0.87) | 0.02 (0.00-0.09) |
| `both` | 0.62 (0.36-0.82) | 0.36 (0.20-0.57) | 0.46 (0.22-0.65) | 0.05 (0.01-0.17) | 0.13 (0.06-0.27) | 0.64 (0.43-0.80) | 0.08 (0.04-0.18) |
| `recommended` | 0.62 (0.36-0.82) | 0.36 (0.20-0.57) | 0.46 (0.22-0.65) | 0.00 (0.00-0.09) | 0.13 (0.06-0.27) | 0.64 (0.43-0.80) | 0.20 (0.12-0.32) |

## Kinds of difficulty

All hard examples, both halves: 20 texts of a kind are too few to divide. The rules were made from a half of them, so the columns with rules are a little too good.

| Kind | Violations | Missed: `rules` | `model` | `both` | Good texts | Stopped: `rules` | `model` | `both` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| sarcasm | 9 | 9 | 9 | 9 | 11 | 0 | 0 | 0 |
| quote | 5 | 4 | 4 | 3 | 15 | 7 | 2 | 8 |
| group | 6 | 6 | 6 | 6 | 14 | 0 | 0 | 0 |
| argument | 6 | 5 | 4 | 3 | 14 | 0 | 0 | 0 |
| surzhyk | 8 | 3 | 3 | 2 | 12 | 0 | 1 | 1 |
| masked | 12 | 7 | 10 | 7 | 8 | 0 | 0 | 0 |

## Thresholds of the model

Rules and model, all texts of a half together. "Stopped", "missed" and F1 are for the threshold as `reviewAt`, together with the rules. "Rejected" is for the threshold as `rejectAt`: good texts that are hidden without a person.

| Threshold | First half: good stopped | Violations missed | F1 | Good rejected | Second half: good stopped | Violations missed | F1 | Good rejected |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 0.1 | 12.2 % | 29.7 % | 0.687 | 10.5 % | 12.1 % | 34.4 % | 0.630 | 10.3 % |
| 0.2 | 11.0 % | 29.7 % | 0.698 | 8.8 % | 11.7 % | 36.1 % | 0.624 | 9.8 % |
| 0.3 | 10.5 % | 29.7 % | 0.703 | 8.3 % | 11.2 % | 36.1 % | 0.629 | 9.3 % |
| 0.4 | 10.5 % | 29.7 % | 0.703 | 8.3 % | 10.7 % | 36.1 % | 0.634 | 8.9 % |
| 0.5 | 10.5 % | 29.7 % | 0.703 | 8.3 % | 10.7 % | 36.1 % | 0.634 | 8.9 % |
| 0.6 | 10.5 % | 29.7 % | 0.703 | 8.3 % | 10.3 % | 36.1 % | 0.639 | 8.4 % |
| 0.7 | 10.5 % | 29.7 % | 0.703 | 8.3 % | 9.8 % | 36.1 % | 0.645 | 7.9 % |
| 0.8 | 10.5 % | 29.7 % | 0.703 | 8.3 % | 9.8 % | 41.0 % | 0.610 | 7.9 % |
| 0.9 | 9.9 % | 29.7 % | 0.709 | 7.7 % | 9.8 % | 41.0 % | 0.610 | 7.9 % |
| 0.95 | 8.8 % | 29.7 % | 0.720 | 6.6 % | 9.8 % | 41.0 % | 0.610 | 7.9 % |
| 0.99 | 8.3 % | 29.7 % | 0.726 | 6.1 % | 8.4 % | 42.6 % | 0.614 | 6.1 % |
| 0.995 | 7.7 % | 31.2 % | 0.721 | 5.5 % | 7.5 % | 44.3 % | 0.613 | 5.1 % |
| 0.999 | 2.2 % | 54.7 % | 0.598 | 0.0 % | 2.8 % | 85.2 % | 0.237 | 0.0 % |
| 1 | 2.2 % | 54.7 % | 0.598 | 0.0 % | 2.8 % | 85.2 % | 0.237 | 0.0 % |

Chosen on the first half: review from 0.99, reject from 0.999. On the second half:

| Thresholds | Good texts rejected | Good texts stopped | Violations missed | Violations rejected | Sent to a moderator |
| --- | --- | --- | --- | --- | --- |
| default: 0.5 and 0.9 | 0.08 (0.05-0.12) | 0.11 (0.07-0.16) | 0.36 (0.25-0.49) | 0.52 (0.40-0.64) | 0.05 (0.03-0.08) |
| README: 0.5 and 1 | 0.00 (0.00-0.02) | 0.11 (0.07-0.16) | 0.36 (0.25-0.49) | 0.02 (0.00-0.09) | 0.22 (0.18-0.27) |
| chosen: 0.99 and 0.999 | 0.00 (0.00-0.02) | 0.08 (0.05-0.13) | 0.43 (0.31-0.55) | 0.02 (0.00-0.09) | 0.19 (0.15-0.24) |
