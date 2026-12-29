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
| catalog | 1 | 1306 | 0.6 | 1.2 | 0 % | 18 % |
| catalog | 4 | 4158 | 0.8 | 1.4 | 0 % | 54 % |
| catalog | 16 | 7176 | 2.0 | 3.9 | 0 % | 79 % |
| catalog | 64 | 7980 | 6.8 | 17.5 | 0 % | 85 % |
| catalog | 256 | 7904 | 31.3 | 41.8 | 0 % | 86 % |
| search | 1 | 1943 | 0.4 | 0.8 | 0 % | 17 % |
| search | 4 | 7056 | 0.5 | 0.8 | 0 % | 52 % |
| search | 16 | 11957 | 1.2 | 2.3 | 0 % | 81 % |
| search | 64 | 13575 | 4.3 | 7.8 | 0 % | 92 % |
| search | 256 | 13382 | 18.4 | 24.3 | 0 % | 91 % |
| feed of a guest | 1 | 1468 | 0.5 | 1.2 | 0 % | 20 % |
| feed of a guest | 4 | 5460 | 0.6 | 1.1 | 0 % | 52 % |
| feed of a guest | 16 | 8790 | 1.5 | 3.5 | 0 % | 77 % |
| feed of a guest | 64 | 9166 | 5.6 | 16.9 | 0 % | 82 % |
| feed of a guest | 256 | 8937 | 27.3 | 40.0 | 0 % | 84 % |
| feed of a viewer | 1 | 642 | 1.4 | 2.0 | 0 % | 16 % |
| feed of a viewer | 4 | 2179 | 1.7 | 2.5 | 0 % | 50 % |
| feed of a viewer | 16 | 3334 | 4.5 | 7.2 | 0 % | 81 % |
| feed of a viewer | 64 | 3509 | 17.7 | 24.3 | 0 % | 87 % |
| feed of a viewer | 256 | 3517 | 71.8 | 81.5 | 0 % | 87 % |
| page of a video, 4 requests at once | 1 | 1056 | 0.8 | 1.3 | 0 % | 39 % |
| page of a video, 4 requests at once | 4 | 2169 | 1.6 | 2.7 | 0 % | 73 % |
| page of a video, 4 requests at once | 16 | 2573 | 5.7 | 8.8 | 0 % | 83 % |
| page of a video, 4 requests at once | 64 | 2547 | 24.1 | 30.7 | 0 % | 83 % |
| page of a video, 4 requests at once | 256 | 2578 | 94.8 | 120.3 | 0 % | 84 % |
| HLS segment | 1 | 1062 | 0.7 | 1.8 | 0 % | 18 % |
| HLS segment | 4 | 4868 | 0.7 | 1.4 | 0 % | 60 % |
| HLS segment | 16 | 6853 | 1.9 | 4.6 | 0 % | 81 % |
| HLS segment | 64 | 6472 | 9.1 | 17.9 | 0 % | 85 % |
| HLS segment | 256 | 6472 | 37.2 | 72.9 | 0 % | 92 % |
| watch event | 1 | 507 | 1.8 | 2.8 | 0 % | 10 % |
| watch event | 4 | 1828 | 1.9 | 3.3 | 0 % | 40 % |
| watch event | 16 | 4043 | 3.7 | 5.6 | 0 % | 78 % |
| watch event | 64 | 4433 | 13.9 | 18.6 | 0 % | 84 % |
| watch event | 256 | 4396 | 56.4 | 70.8 | 0.01 % | 84 % |

After 16 clients the numbers hardly grow, and more clients mostly wait longer.

- **Everything ends with the processor.** At the limit the machine is 77-92 % busy, k6 included. The API takes the most for the catalog and the feed of a guest, PostgreSQL for search, the feed of a viewer, the page of a video and watch events, SeaweedFS for segments.
- **Watch events used to end with connections to the database,** 2623 per second at 64 clients with a half-free machine. See the next section.
- **The limits of requests were on.** k6 names another address in every request, as a trusted proxy would, and events come from 4000 viewers, because one may send 60 a minute. At 256 clients a few of them got over it by chance, and these are the 0.01 % of errors.

## Connections to the database

Before DYP-104 the API had as many connections as the machine has cores, 8, and all of them waited while PostgreSQL wrote watch events to the disk. The table shows answers per second / p95 in milliseconds for 64 clients, the median of three runs of 10 s with the sizes in a changing order. Raw data: [`results/pool.csv`](results/pool.csv).

| Action | 8 connections | 16 | 24 | 32 |
| --- | --- | --- | --- | --- |
| watch event | 2227 / 42.9 | 3510 / 25.6 | 4109 / 21.1 | 4408 / 19.7 |
| catalog | 7400 / 11.5 | 7782 / 14.3 | 7980 / 17.9 | 7901 / 18.6 |
| search | 11483 / 7.4 | 13132 / 7.4 | 13805 / 7.9 | 13934 / 8.8 |
| feed of a viewer | 3232 / 23.1 | 3347 / 23.4 | 3542 / 24.1 | 3641 / 25.7 |
| page of a video | 2191 / 33.7 | 2220 / 33.1 | 2319 / 32.3 | 2415 / 32.0 |

**The choice is 24.** Watch events are 84 % faster than with 8, and no reading serves less. The price is the p95 of the catalog when the machine is full: 11.5 ms became 17.9 ms. 32 connections add only 7 % to watch events, and with a second worker they would take 104 of the 100 connections of PostgreSQL. `synchronous_commit` stays on: without it a crash loses events.

## Time to the first frame

From opening the page of a video to the first frame on the screen, milliseconds. The page waits for the button of the player; here it is "pressed" at once, so the time has no human in it. Every visit has an empty cache. Raw data: [`results/start.csv`](results/start.csv).

This table is about a player that always starts with the lowest quality. The final one measures the speed first, see below.

| Network | Version | Visits | p50 | p95 | Longest |
| --- | --- | --- | --- | --- | --- |
| no limit | before DYP-103 | 30 | 137 | 217 | 270 |
| no limit | after | 30 | 122 | 165 | 216 |
| slow 4G: 1.44 Mbit/s, delay 562.5 ms | before DYP-103 | 30 | 14723 | 21084 | 21121 |
| slow 4G: 1.44 Mbit/s, delay 562.5 ms | after | 30 | 8715 | 10257 | 10285 |

The slow network is the profile "Slow 4G" of the developer tools in Chrome. What changed:

- **JavaScript, styles and pages are compressed** when the image is built. A viewer of a video downloads 267 KB of scripts instead of 906 KB.
- **The player does not start with the best quality on a slow network.** Before, the first segment always had it: 1.2 MB for 720p, almost 8 seconds.
- **The studio and the panels of moderators and administrators are separate files.** This gives little, 9 KB of 147 compressed: most of the main file is React, the router and the pages that viewers need.

### The first quality

The lowest quality at the start has a price: also on a fast network the best one came only with the second segment, 4.1 s after the first frame (10 visits, 4067-4117 ms). So the player now loads the smallest segment to measure the speed and then starts with the quality that fits. The three ways on one heavy 720p video, the median of 5-6 visits, first frame in milliseconds and its quality:

| Network | Best first, before DYP-103 | Lowest first | Speed first, now |
| --- | --- | --- | --- |
| no limit | 342, 720p | 266, 360p | 450, 720p |
| 20 Mbit/s, delay 40 ms | 1344, 720p | 856, 360p | 1783, 720p |
| slow 4G | 16255, 720p | 9405, 360p | 9549, 360p |

A viewer with a fast network waits a little longer but never sees 4 seconds of a poor picture, and the gain on the slow network stays. All three ways had compressed scripts. These numbers are from another, slower machine: Intel Xeon with 2 virtual cores, Chromium 158. Compare them only with each other.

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

### With sound

Since DYP-99 the service also listens to a video. In the videos with speech somebody talks all the time, which is the worst case, and the picture is 360p. Milliseconds, [`results/moderation.csv`](results/moderation.csv) after and [`results/sound-before.csv`](results/sound-before.csv) before.

| Content | Times | Before: p50 | After: p50 | Before: longest | After: longest |
| --- | --- | --- | --- | --- | --- |
| video of 1 min without sound: conversion and check | 20 | 6471 | 6377 | 10692 | 7511 |
| only the check | 20 | 619 | 624 | 911 | 843 |
| video of 1 min with speech: conversion and check | 10 | 3805 | 6482 | 4615 | 6995 |
| only the check | 10 | 598 | 3004 | 773 | 3117 |
| video of 10 min with speech: conversion and check | 3 | 24325 | 44832 | 24539 | 45199 |
| only the check | 3 | 616 | 20207 | 655 | 20343 |
| comment during the check of the 10 minutes | 30 | 509 | 624 | 1003 | 1020 |

- **A minute of speech adds about 2.5 s, ten minutes add about 20 s.** The author sees the usual state "under review" meanwhile.
- **A video without sound waits as before.** It takes longer than the one with speech only because its picture is 720p.
- **Comments do not wait for the recognition.** They share only the processor with it, which adds about 0.1 s.
- Before the change nobody listened to the sound, so its check ended in less than a second and most of the comments came after it.
- The service with three models took up to 2.2 GiB of memory, before it was 0.8 GiB with two.

## Viewers behind the connection of the home server

The home server sends at most 100 Mbit/s. How many people can watch 720p at the same time without stops? The way from the web server is limited to 100 Mbit/s with a delay of 20 ms, first without the [gateway](../../infra/edge/README.md) and then through it with an empty cache. Every viewer watches for 60 s with one segment in reserve, and a stop is a segment that comes later than it has to play. The video is noise that takes all the allowed bitrate, 3.08 Mbit/s with the sound and the container. Raw data: [`results/edge.csv`](results/edge.csv).

| Way | Videos | Viewers | Had stops | Viewers got, MB | Left home, MB |
| --- | --- | --- | --- | --- | --- |
| without the gateway | 20 | 26 | 0 | 597 | 606 |
| without the gateway | 20 | 29 | 0 | 658 | 668 |
| without the gateway | 20 | 32 | 15 | 721 | 736 |
| without the gateway | 20 | 35 | 30 | 752 | 768 |
| through the gateway | 1 | 300 | 0 | 6941 | 15 |
| through the gateway | 1 | 1000 | 0 | 23137 | 15 |
| through the gateway | 20 | 300 | 0 | 6937 | 313 |
| through the gateway | 20 | 1000 | 0 | 23111 | 313 |

- **Without the gateway the connection holds between 29 and 32 viewers**, a little less than the 34 that follow from the limits of the bitrate alone, because of the container and the headers.
- **With the gateway every file leaves home once**, so the number of viewers does not matter to the home server: 313 MB are the twenty videos themselves.
- **1000 is not the limit of the gateway, and a real one will have less.** Its own way to the viewers was not limited here, and 1000 viewers take about 3 Gbit/s. A VPS with 1 Gbit/s holds about 320.
- **New videos still need the connection.** Home can send about 30 different streams of 720p at once, whoever asks for them. Twenty new videos at the same moment fit.
- The viewers began within 4 seconds. If they watch different parts of a new video, each part still leaves home once, only earlier.

## Conditions

| | |
| --- | --- |
| Date | 2026-12-26 |
| Version | the branch of DYP-102, DYP-103 and DYP-104. "Before" is `7cef6de`; the delay of moderation was measured only there |
| Machine | Intel Core Ultra 7 255H, a KVM virtual machine with 8 virtual cores and 9.7 GiB of memory, no GPU |
| Software | Docker 29.10.2, Chromium of Playwright 1.66.1, k6 2.4.0 |
| Command | `make load` |

The table with sound is from 29 December 2026: `907b803` before and the branch of DYP-99 after, one after the other on the same virtual machine, which now has 17 GB of memory. Every kind of video had a new stack. The table with the gateway is from the same day and the branch of DYP-128, on this machine with 10 virtual cores.

- **The browser, k6 and the scripts ran on the same machine as the servers** and took a part of its processor, k6 up to 1.7 cores. With another computer for them the numbers would be higher. No other work ran at the same time.
- **The catalog of the demo is small**, 18 published videos. Search and feeds of a large catalog are slower.
- The videos of the moderation test are a drawn picture, simpler for FFmpeg than a real film.

## How to repeat

```bash
make moderation-model   # once
make load               # about 30 minutes
cd tests && node load/capacity.ts search   # one action, on a running stack
# The viewers behind the gateway, about 11 minutes and 2 GB of disk, without the models:
EDGE=1 tests/scripts/stack.sh up && (cd tests && EDGE=1 node load/edge.ts); tests/scripts/stack.sh down
cd tests && node load/capacity.ts proxy    # only nginx, about 6 minutes
cd tests && node load/moderation.ts "10 min with speech"   # only these videos, on a new stack
```

The first start downloads the demo videos and may wait ten minutes for Wikimedia.
