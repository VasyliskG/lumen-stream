# Load and delays

How fast does the platform answer, and what makes people wait? The numbers come from the whole stack in Docker with the data of `make demo`.

## Time to the first frame

From opening the page of a video to the first frame on the screen, milliseconds. The page waits for the button of the player; here it is "pressed" at once, so the time has no human in it. Every visit has an empty cache. Raw data: [`results/start.csv`](results/start.csv).

| Network | Visits | p50 | p95 | Longest |
| --- | --- | --- | --- | --- |
| no limit | 30 | 142 | 178 | 223 |
| slow 4G: 1.44 Mbit/s, delay 562.5 ms | 30 | 14786 | 21057 | 21075 |

The slow network is the profile "Slow 4G" of the developer tools in Chrome. One visit to a drawn 720p video in detail shows where the 15-20 seconds go:

- **JavaScript is not compressed.** nginx sends the main file, 484 KB, and the player, 354 KB, as they are: about 7 seconds together.
- **The player starts with the best quality.** The first segment of 720p was 1.2 MB, almost 8 seconds, although a segment of 240p would be several times smaller.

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
| Version | `51e5c7b` with the scripts of this folder |
| Machine | Intel Core Ultra 7 255H, a KVM virtual machine with 8 virtual cores and 9.7 GiB of memory, no GPU |
| Software | Docker 29.10.2, Chromium of Playwright 1.66.1 |
| Command | `make load` |

- **The browser and the scripts ran on the same machine as the servers.** No other work ran at the same time.
- The catalog of the demo is small, 18 published videos.
- The videos of the moderation test are a drawn picture, simpler for FFmpeg than a real film.

## How to repeat

```bash
make moderation-model   # once
make load
```

The first start downloads the demo videos and may wait ten minutes for Wikimedia.
