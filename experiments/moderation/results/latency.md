# Latency

Made by `moderation latency`, do not edit. Rules and both models, time in milliseconds from the start of the request to the end of the answer.

| Request | At the same time | Requests | p50 | p95 | p99 | Longest | Requests per second |
| --- | --- | --- | --- | --- | --- | --- | --- |
| comment | 1 | 400 | 12 | 26 | 37 | 41 | 67.3 |
| comment | 4 | 400 | 30 | 88 | 115 | 134 | 94.2 |
| comment | 8 | 400 | 58 | 171 | 177 | 180 | 97.4 |
| description, 4600 characters | 1 | 100 | 727 | 761 | 781 | 791 | 1.4 |
| description, 4600 characters | 4 | 100 | 2882 | 3029 | 3128 | 3132 | 1.4 |
| video, 20 frames | 1 | 100 | 987 | 1046 | 1070 | 1094 | 1.0 |
| video, 20 frames | 4 | 100 | 3779 | 3928 | 3942 | 3965 | 1.1 |
| video of the platform, 12 frames and 3 texts | 1 | 100 | 626 | 657 | 665 | 672 | 1.6 |
