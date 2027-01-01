# Formats of video

Which codec should the platform use, and what does it cost? The program encodes five clips with the FFmpeg of the worker and compares size, quality (VMAF), time and memory. It is an experiment: nothing here is a part of the services, and CI does not build it.

**Conclusion: add AV1 to H.264 for videos from 720p, SVT-AV1 preset 8, CRF 38.** The conditions were a saving of 30 % at the same VMAF and at most two minutes of work for a minute of video. AV1 saves 61-67 % on average, and a minute of 1080p takes 60-81 seconds together with H.264. H.264 stays at `veryfast`, CRF 23: `medium` saves 25-33 % but takes twice as long.

AV1 comes in addition to H.264, so traffic falls and **the storage of such videos grows by almost a half**.

## Codecs

Change of the size at the VMAF that H.264 `veryfast` CRF 23 has. A star marks a value outside of the measured range, so it is only an estimate.

| | talk | sport | cartoon | dark | text | average |
| --- | --- | --- | --- | --- | --- | --- |
| **1080p** | | | | | | |
| H.264 medium | - | -31 % | -8 % | -28 %* | -67 %* | -33 % |
| AV1 preset 6 | - | -66 % | -53 %* | -79 % | -98 %* | -74 % |
| **AV1 preset 8** | - | -57 % | -46 %* | -71 % | -92 %* | **-67 %** |
| AV1 preset 10 | - | -51 % | -36 %* | -50 %* | -82 %* | -55 % |
| **720p** | | | | | | |
| H.264 medium | -19 %* | -24 % | -11 % | -24 %* | -48 %* | -25 % |
| AV1 preset 6 | -78 %* | -56 % | -44 %* | -74 % | -97 %* | -70 % |
| **AV1 preset 8** | -72 %* | -43 % | -33 %* | -61 % | -97 %* | **-61 %** |
| AV1 preset 10 | -58 % | -34 % | -21 %* | -43 %* | -79 %* | -47 % |

The averages contain the estimates. Without them AV1 preset 8 still saves 43-71 %. The clip `talk` exists only in 720p.

Seconds of work for a second of video with four threads, one quality at a time, and the peak of memory:

| | 1080p: average / slowest clip | Memory | 720p: average / slowest clip | Memory |
| --- | --- | --- | --- | --- |
| H.264 veryfast | 0.40 / 0.65 | 464 MiB | 0.25 / 0.39 | 275 MiB |
| H.264 medium | 0.81 / 1.30 | 683 MiB | 0.40 / 0.67 | 413 MiB |
| AV1 preset 6 | 0.98 / 1.61 | 1488 MiB | 0.65 / 1.22 | 858 MiB |
| **AV1 preset 8** | 0.55 / 0.82 | 1003 MiB | 0.39 / 0.76 | 805 MiB |
| AV1 preset 10 | 0.34 / 0.46 | 950 MiB | 0.28 / 0.53 | 545 MiB |

Bitrate in kbit/s / VMAF of the candidates:

| | talk | sport | cartoon | dark | text |
| --- | --- | --- | --- | --- | --- |
| 1080p, H.264 veryfast CRF 23 | - | 5238 / 88.5 | 2961 / 97.3 | 1269 / 90.1 | 1290 / 97.3 |
| 1080p, AV1 preset 8 CRF 36 | - | 2920 / 91.3 | 1472 / 96.8 | 605 / 92.3 | 470 / 98.6 |
| 1080p, AV1 preset 8 CRF 44 | - | 1597 / 84.8 | 872 / 93.5 | 383 / 90.3 | 313 / 98.5 |
| 720p, H.264 veryfast CRF 23 | 849 / 90.2 | 2212 / 89.2 | 1572 / 97.1 | 552 / 90.2 | 616 / 96.5 |
| 720p, AV1 preset 8 CRF 36 | 881 / 95.2 | 1663 / 92.4 | 938 / 96.3 | 329 / 92.3 | 330 / 98.6 |
| 720p, AV1 preset 8 CRF 44 | 565 / 93.9 | 941 / 86.0 | 550 / 92.7 | 215 / 90.2 | 245 / 98.5 |

CRF 38 was chosen between the two measured values: at 44 sport and the cartoon look worse than in H.264. CRF 38 itself has no measured VMAF.

## Before and after

The whole work of the worker, with the download and the upload, on four processors. "Before" is one pass with MPEG-TS and three qualities in H.264. "Mix" is the five clips in a circle, scaled to 1080p. "Film" is Elephants Dream in 720x405, one of the sources of the demo data; it is too small for AV1.

| | Before: ready | After: first quality | After: all |
| --- | --- | --- | --- |
| Mix, 1 minute | 18.5 s | 6.7 s | 60.4 s |
| Sport, 1 minute (the hardest clip) | 26.3 s | 12.6 s | 81.1 s |
| Mix, 10 minutes | 194 s | 47 s | 511 s |
| Film, 1 minute | 3.2 s | 1.6 s | 3.9 s |
| Film, 10 minutes | 27.6 s | 9.8 s | 31.2 s |

| Storage | Before | After, H.264 | After, with AV1 |
| --- | --- | --- | --- |
| Mix, 10 minutes | 364.0 MB | 345.9 MB (-5 %) | 535.9 MB (+47 %) |
| Film, 10 minutes | 99.9 MB | 91.2 MB (-9 %) | no AV1 |

| Traffic of one full view, mix of 10 minutes | Before | After, AV1 | After, a device without AV1 |
| --- | --- | --- | --- |
| 1080p | 204.5 MB | 92.5 MB (-55 %) | 196.6 MB (-4 %) |
| 720p | 99.7 MB | 59.1 MB (-41 %) | 93.9 MB (-6 %) |
| 480p | 59.8 MB | 38.3 MB (-36 %) | 55.4 MB (-7 %) |

The saving is smaller than in the first table, because CRF 38 spends a part of it on a better picture.

## Limits

- Five clips of eight seconds, one run each. Another set would give other averages.
- VMAF compares with the source in the same size and says little about text and about banding in dark scenes.
- Each time comes from one run. The machine has ten processors; the programs got four of them, and other work ran on the rest.

## Repeat

Needs Docker, Go, curl, FFmpeg and 2 GB of traffic.

```bash
printf 'FROM alpine:3.23\nRUN apk add --no-cache ffmpeg\n' | docker build -t lumen-video-probe -
mkdir -p /tmp/clips && scripts/fetch.sh /tmp/clips
go run . /tmp/clips
```

The clips `talk`, `sport`, `cartoon` and `dark` are from the collection of [Xiph](https://media.xiph.org/video/derf/); `text` is made by the script.
