# Latency

Made by `moderation latency`, do not edit. Rules and both models, time in milliseconds from the start of the request to the end of the answer.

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
