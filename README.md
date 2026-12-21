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
    media --> storage[(SeaweedFS / S3)]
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
| Backend | Go (standard library HTTP router), pgx + sqlc and goose migrations (planned) |
| Media | mediamtx (RTMP → HLS), FFmpeg |
| Data | PostgreSQL, Redis (cache and streams), SeaweedFS (S3-compatible storage) |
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

Requirements: Linux, Git, Go 1.27+, Node.js 22+ with pnpm (`corepack enable`), Docker.

```bash
git clone https://github.com/VasyliskG/lumen-stream.git
cd lumen-stream
make install   # frontend dependencies
make api       # API server on http://localhost:8080
make web       # web client on http://localhost:5173, /api is proxied to the API server
```

Run `make help` for all targets, `make test` and `make lint` before pushing.

The API server reads its settings from environment variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `API_ADDR` | `:8080` | listen address |
| `APP_ENV` | `development` | `development` (text logs) or `production` (JSON logs) |
| `API_SHUTDOWN_TIMEOUT_SECONDS` | `10` | graceful shutdown timeout |

### Full stack in Docker

```bash
cp .env.example .env   # optional: change ports or credentials
make up                # builds and starts everything, waits until healthy
make ps                # service status
make down              # stop (data volumes are kept)
```

| Service | Local address | Notes |
| --- | --- | --- |
| Web client | http://localhost:3000 | nginx, proxies `/api` to the API server |
| API server | http://localhost:8080 | `GET /healthz`, `GET /api/v1/version` |
| PostgreSQL | localhost:5432 | user, password and database from `.env` |
| Redis | localhost:6379 | append-only persistence |
| S3 (SeaweedFS) | http://localhost:8333 | bucket `media`, keys from `.env` |

All ports are bound to `127.0.0.1`. The default credentials in `.env.example` are for local development only. The media server will be added to the stack later.

## License

lumen-stream is free software, licensed under the [GNU Affero General Public License v3.0](LICENSE).

If you run a modified version of lumen-stream as a network service, the AGPL requires you to offer its users the corresponding source code (section 13). Third-party models and datasets used by the ML services keep their own licenses.

Copyright © 2026 &lt;author name&gt;
