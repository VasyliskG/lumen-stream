# Gateway with a cache

The home server sends at most 100 Mbit/s, which is 34 viewers of 720p. This gateway stands in front of it, on a VPS with a fast connection. A thumbnail or a segment of a video leaves home once, and the next viewers get it from the disk of the gateway. It is the same nginx as the one of the site, with the module njs for the signatures.

```text
viewer -> gateway (VPS) -> WireGuard -> web server at home -> api, storage
```

## Who keeps what

| Level | Keeps | Key | Who checks the access |
| --- | --- | --- | --- |
| Browser, application | thumbnails, segments | the whole address | the API gives links only to those who may watch |
| CDN in front of the address of thumbnails, if there is one | thumbnails | the whole address | the same |
| Gateway | thumbnails, segments | the path | the gateway, by its own signature |
| Storage at home | the original | | the signature of S3 |

Playlists, pages and answers of the API are kept nowhere.

## Links

`backend/internal/storage/link.go` makes them. For a while everybody gets the same link, otherwise no cache would find the file again.

| File | The link changes | It works |
| --- | --- | --- |
| thumbnail | once an hour | 1-2 hours |
| segment | every 30 minutes | 2-2.5 hours |

The moment of the change is different for every file. The headers `Cache-Control` and `Expires` are a part of the signed link, so a browser never keeps a file longer than its link works.

With `EDGE_KEY` a link has two more parameters: `edge-expires`, the end in Unix seconds, and `edge-signature`, HMAC-SHA256 of `<path>\n<edge-expires>` with this key in base64url. The gateway knows only this key and has no keys of the storage: whoever breaks into the gateway can read files whose paths they know, but cannot change or list them.

## Rules

- The signature is checked before the cache. A wrong, old or missing one gives 403, also when the file is in the cache.
- The key of the cache is the path. The platform never writes new content into an old path: every conversion has its own folder.
- A hundred requests for one new file make one request home, the others wait up to 60 seconds for it.
- Only answers with the status 200 are kept.
- `EDGE_CACHE_SIZE` limits the disk. Files that nobody has asked for in 21 hours go away. A link works for at most 2.5 hours, so a deleted video disappears within a day.
- An upload goes home at once and is not kept. The gateway refuses it without the parameters of a signature, the storage checks the signature itself.
- The log has the path without the parameters, because everyone who has a link can open the file. Errors of nginx quote the whole request, so for files they are turned off; the log shows the status from home instead.
- `X-Cache` in the answer says `HIT` or `MISS`.

## Local start

```bash
export EDGE_KEY=$(openssl rand -hex 32) PUBLIC_URL=http://localhost:3080 API_TRUSTED_PROXIES=2
docker compose -f infra/compose.yaml -f infra/edge/compose.yaml up -d --build --wait
```

The site is on `http://localhost:3080`. Another name in `PUBLIC_URL`, for example the address of the computer for a phone, needs the same name in `EDGE_HOSTS`. The closed mode and the limits are off here (`EDGE_GUARD=off`). `make edge-test` checks the rules above without the platform, and `EDGE=1 make e2e` runs the tests in a browser through the gateway.

## On a server

`lumen-edge install` sets it up together with HTTPS, the tunnel to the home server, limits of traffic, a firewall and the closed mode: [docs/edge.md](../../docs/edge.md). `edge.conf.example` describes all settings.

- The API needs `API_TRUSTED_PROXIES=2`, otherwise all viewers share the limits of the gateway.
- A new `EDGE_KEY` must reach the API and the gateway together. Links with the old key stop working: the player loads the playlist again, thumbnails come back after the page is loaded again.
- `EDGE_SCHEME` chooses the folder of `templates`: `https` on a server, with the certificate, HTTP/2 and HTTP/3, `http` for the local stack.
- Thumbnails can have an own domain, so that only they go through a CDN: `THUMBNAIL_URL=https://img.example.com` for the API (as `S3_THUMBNAIL_URL`) and for the web server, which adds it to the content security policy. The domain must lead to the same gateway and keep the `Host` header. Pages show thumbnails as ordinary images, so they need no CORS, and the gateway sends no CORS headers for files.
