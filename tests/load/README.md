# Load and delays

How fast does the platform answer, and what makes people wait? The numbers come from the whole stack in Docker with the data of `make demo`.

## Capacity

**nginx passes about 6600 API requests per second, then the processor of the machine ends.** Before DYP-102 it gave up at about 470: it opened a new connection to the API for every request, a closed one keeps its port for a minute, and there are 28 232 ports. Viewers got 502 while the API had almost nothing to do. Now nginx keeps connections open and uses them again. The catalog through nginx at a steady rate, 90 s for the first two rates and 30-57 s for the others, long enough to use up all ports twice in the old way. [`results/proxy.csv`](results/proxy.csv) has the numbers after the change:

| Asked per second | Before: p50 / p95, ms | Before: errors | After: served | After: p50 / p95, ms | After: errors |
| --- | --- | --- | --- | --- | --- |
| 400 | 1.1 / 2.0 | 0 % | 400 | 0.8 / 1.5 | 0 % |
| 550 | 1.2 / 2.0 | 12 % | 550 | 0.8 / 1.6 | 0 % |
| 1000 | | | 1000 | 0.9 / 1.9 | 0 % |
| 2000 | | | 2000 | 0.9 / 1.7 | 0 % |
| 4000 | | | 3996 | 0.9 / 1.6 | 0 % |
| 6000 | | | 5995 | 1.6 / 6.0 | 0 % |
| 8000 | | | 6612 | 28.8 / 34.5 | 0 % |

To see what the servers behind nginx can do, k6 sends requests to the API and the storage directly. Every client repeats one action without pauses for 10 s, so the number of clients is not the number of viewers: a viewer reads and watches between requests. [`results/capacity.csv`](results/capacity.csv) also has the processor use of every container.

| Action | Clients | Per second | p50, ms | p95, ms | Errors | Machine busy |
| --- | --- | --- | --- | --- | --- | --- |
| catalog | 1 | 1340 | 0.6 | 1.2 | 0 % | 17 % |
| catalog | 4 | 4713 | 0.7 | 1.2 | 0 % | 53 % |
| catalog | 16 | 7313 | 1.9 | 3.8 | 0 % | 81 % |
| catalog | 64 | 7694 | 8.1 | 10.7 | 0 % | 82 % |
| catalog | 256 | 7633 | 32.6 | 38.6 | 0 % | 82 % |
| search | 1 | 2041 | 0.4 | 0.7 | 0 % | 18 % |
| search | 4 | 7056 | 0.5 | 0.8 | 0 % | 52 % |
| search | 16 | 11685 | 1.2 | 2.2 | 0 % | 77 % |
| search | 64 | 11347 | 5.4 | 7.2 | 0 % | 78 % |
| search | 256 | 11060 | 22.5 | 26.9 | 0 % | 78 % |
| feed of a guest | 1 | 1460 | 0.5 | 1.1 | 0 % | 20 % |
| feed of a guest | 4 | 5340 | 0.6 | 1.2 | 0 % | 51 % |
| feed of a guest | 16 | 8514 | 1.6 | 3.6 | 0 % | 77 % |
| feed of a guest | 64 | 8844 | 6.9 | 10.6 | 0 % | 78 % |
| feed of a guest | 256 | 8973 | 27.5 | 36.1 | 0 % | 82 % |
| feed of a viewer | 1 | 650 | 1.3 | 2.2 | 0 % | 15 % |
| feed of a viewer | 4 | 2282 | 1.6 | 2.4 | 0 % | 50 % |
| feed of a viewer | 16 | 3331 | 4.6 | 6.6 | 0 % | 76 % |
| feed of a viewer | 64 | 3347 | 18.6 | 23.1 | 0 % | 75 % |
| feed of a viewer | 256 | 3430 | 73.4 | 82.3 | 0 % | 77 % |
| page of a video, 4 requests at once | 1 | 916 | 0.9 | 1.4 | 0 % | 36 % |
| page of a video, 4 requests at once | 4 | 2038 | 1.7 | 2.6 | 0 % | 73 % |
| page of a video, 4 requests at once | 16 | 2140 | 7.1 | 9.0 | 0 % | 76 % |
| page of a video, 4 requests at once | 64 | 2125 | 29.5 | 34.8 | 0 % | 76 % |
| page of a video, 4 requests at once | 256 | 2107 | 119.7 | 135.1 | 0 % | 75 % |
| HLS segment | 1 | 1101 | 0.7 | 1.6 | 0 % | 18 % |
| HLS segment | 4 | 4053 | 0.8 | 1.7 | 0 % | 60 % |
| HLS segment | 16 | 6864 | 2.0 | 4.4 | 0 % | 82 % |
| HLS segment | 64 | 6352 | 9.3 | 18.0 | 0 % | 85 % |
| HLS segment | 256 | 6244 | 38.8 | 72.4 | 0 % | 91 % |
| watch event | 1 | 450 | 1.8 | 4.0 | 0 % | 10 % |
| watch event | 4 | 1829 | 1.9 | 3.4 | 0 % | 38 % |
| watch event | 16 | 2961 | 4.9 | 8.1 | 0 % | 59 % |
| watch event | 64 | 2623 | 22.0 | 38.0 | 0 % | 54 % |
| watch event | 256 | 2429 | 99.8 | 158.9 | 0 % | 56 % |

All actions stop growing at 16 clients. After that more clients only wait longer.

- **Reading ends with the processor.** At the limit the machine is 75-91 % busy, k6 included. The API takes the most for the catalog and the feed of a guest, PostgreSQL for search, the feed of a viewer and the page of a video, SeaweedFS for segments. With 24 connections to the database instead of 8, reading became only 1-8 % faster.
- **Watch events end with connections to the database.** The machine is half free, but all 8 connections of the API wait until PostgreSQL has written to the disk. With 24 connections the same step gave 3827 events per second instead of 2623.
- **The limits of requests were on.** k6 names another address in every request, as a trusted proxy would, and events come from 4000 viewers, because one may send 60 a minute.

## Time to the first frame

From opening the page of a video to the first frame on the screen, milliseconds. The page waits for the button of the player; here it is "pressed" at once, so the time has no human in it. Every visit has an empty cache. Raw data: [`results/start.csv`](results/start.csv).

| Network | Version | Visits | p50 | p95 | Longest |
| --- | --- | --- | --- | --- | --- |
| no limit | before DYP-103 | 30 | 137 | 217 | 270 |
| no limit | after | 30 | 122 | 165 | 216 |
| slow 4G: 1.44 Mbit/s, delay 562.5 ms | before DYP-103 | 30 | 14723 | 21084 | 21121 |
| slow 4G: 1.44 Mbit/s, delay 562.5 ms | after | 30 | 8715 | 10257 | 10285 |

The slow network is the profile "Slow 4G" of the developer tools in Chrome. What changed:

- **JavaScript, styles and pages are compressed** when the image is built. A viewer of a video downloads 267 KB of scripts instead of 906 KB.
- **The player starts with the lowest quality** and measures the speed with it. Before, the first segment had the best quality: 1.2 MB for 720p, almost 8 seconds.
- **The studio and the panels of moderators and administrators are separate files.** This gives little, 9 KB of 147 compressed: most of the main file is React, the router and the pages that viewers need.

The price is a short time in low quality. Without a limit of the network the best quality comes 4.1 s after the first frame (10 visits, 4067-4117 ms), with the second segment. Before it was there at once.

## Delay of moderation

From sending to the automatic decision with both models, one at a time, milliseconds. Raw data: [`results/moderation.csv`](results/moderation.csv).

| Content | Times | p50 | p95 | Longest |
| --- | --- | --- | --- | --- |
| comment | 100 | 421 | 960 | 1020 |
| video of 60 s, 720p: conversion and check | 20 | 5968 | 6581 | 6587 |
| the same video, only the check | 20 | 551 | 581 | 599 |

- **A comment mostly waits for its turn, not for the model.** The relay of events looks into the outbox once a second, so the delay is spread between almost zero and one second. Comments are sent at random moments of that second: sent right after the previous decision, every one would wait the longest.
- **A video waits for FFmpeg.** The check takes a tenth of the time.
- The time of a comment comes from the database. The time of a whole video is measured by a client that asks every 100 ms.

## Conditions

| | |
| --- | --- |
| Date | 2026-12-26 |
| Version | `7cef6de`, the servers without changes |
| Machine | Intel Core Ultra 7 255H, a KVM virtual machine with 8 virtual cores and 9.7 GiB of memory, no GPU |
| Software | Docker 29.10.2, Chromium of Playwright 1.66.1, k6 2.4.0 |
| Command | `make load` |

- **The browser, k6 and the scripts ran on the same machine as the servers** and took a part of its processor, k6 up to 1.7 cores. With another computer for them the numbers would be higher. No other work ran at the same time.
- **The catalog of the demo is small**, 18 published videos. Search and feeds of a large catalog are slower.
- The videos of the moderation test are a drawn picture, simpler for FFmpeg than a real film.

## How to repeat

```bash
make moderation-model   # once
make load               # about 30 minutes
cd tests && node load/capacity.ts search   # one action, on a running stack
cd tests && node load/capacity.ts proxy    # only nginx, about 6 minutes
```

The first start downloads the demo videos and may wait ten minutes for Wikimedia.
