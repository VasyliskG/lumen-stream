# lumen-stream

A video streaming web platform with personalized recommendations and a universal, pluggable subsystem for automatic moderation of user-generated content.

> **Status:** early development. This repository is part of a diploma (graduation) project; the defense is planned for June 2027. Interfaces, structure and instructions will change.

## Features (planned)

- **Video on demand** — upload, transcoding to HLS, adaptive playback in the browser.
- **Live streaming** — RTMP ingest (e.g. from OBS), HLS delivery, live chat.
- **Personalized recommendations** — popularity baseline, collaborative filtering (ALS), content-based model and a hybrid that also takes moderation signals into account.
- **Universal moderation** — one pipeline for every content type: pluggable analyzers (text, images, video frames, later audio) return a common result, a policy engine decides allow / hold for review / block, and unclear cases go to a human review queue.
- **Roles** — viewer, creator, moderator, administrator.

## Architecture

```mermaid
flowchart LR
    client[Web client<br/>React + hls.js] --> api[API server<br/>Go]
    streamer[Streamer<br/>OBS] -->|RTMP| media[Media server<br/>mediamtx + FFmpeg]
    api --> db[(PostgreSQL)]
    media --> storage[(MinIO / S3)]
    api --> queue[[Event queue<br/>Redis Streams]]
    media --> queue
    queue --> rec[Recommendation service<br/>Python]
    queue --> mod[Moderation service<br/>Python, plugins + policy engine]
    client -->|HLS| storage
```

Services exchange events through a shared queue, so the recommendation and moderation services stay independent of the API. Everything runs with Docker Compose.

## Tech stack

| Layer | Technologies |
| --- | --- |
| Frontend | TypeScript, React (Vite), hls.js, pnpm |
| Backend | Go, chi or Echo, pgx + sqlc, goose migrations |
| Media | mediamtx (RTMP → HLS), FFmpeg |
| Data | PostgreSQL, Redis (cache and streams), MinIO (S3-compatible storage) |
| ML services | Python, FastAPI, PyTorch / Transformers, implicit or LightFM |
| Infrastructure | Docker Compose, GitHub Actions, GitHub Container Registry |
| Public access | VPS gateway with Caddy (HTTPS) and a WireGuard tunnel to the host machine |

## Repository layout

```text
backend/           Go API server
frontend/          TypeScript web client
ml/recommender/    recommendation service
ml/moderation/     moderation service and analyzer plugins
infra/             Docker Compose, gateway and deployment configs
docs/              diagrams and technical notes
```

## Getting started

Requirements: Linux, Docker with the Compose plugin, Git.

```bash
git clone <repository-url> lumen-stream
cd lumen-stream
# docker compose up -d   (available once infra/ is in place)
```

Detailed setup, configuration and administration instructions will be added as the services are implemented.

## License

lumen-stream is free software, licensed under the [GNU Affero General Public License v3.0](LICENSE).

If you run a modified version of lumen-stream as a network service, the AGPL requires you to offer its users the corresponding source code (section 13). Third-party models and datasets used by the ML services keep their own licenses.

Copyright © 2026 &lt;author name&gt;
