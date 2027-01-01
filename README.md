# lumen-stream

A video streaming web platform with personalized recommendations and a universal, pluggable subsystem for automatic moderation of user-generated content.

> **Status:** early development. This repository is part of a diploma (graduation) project; the defense is planned for June 2027. Interfaces, structure and instructions will change.

## Features (planned)

- **Video on demand**: upload, transcoding to HLS, adaptive playback in the browser.
- **Personalized recommendations**: item-based collaborative filtering with content features, and popular videos for guests and new users.
- **Universal moderation**: a separate service with its own REST API. It checks text and images, returns a verdict (`allow`, `review` or `reject`) with categories and confidence, and can serve any application through API keys.
- **Human review**: unclear content waits for a moderator; every decision has a reason and goes to the audit log. Viewers can report content, and authors can appeal against a rejection.
- **Roles**: viewer, author, moderator, administrator.

Live streaming with chat may follow after the core is complete.

## Architecture

```mermaid
flowchart LR
    web[Web client<br/>React + hls.js] -->|REST, SSE| api[api<br/>Go]
    web -->|signed URLs| s3[(S3 storage)]
    api --> db[(PostgreSQL<br/>platform)]
    api --> redis[[Redis]]
    worker[worker<br/>Go + FFmpeg] --> db
    worker --> redis
    worker --> s3
    api -->|queue, decisions| mod[Moderation service<br/>Go]
    worker -->|checks| mod
    third[Third-party client] -->|API key| mod
    mod --> mdb[(PostgreSQL<br/>moderation)]
    mod --> redis
    mod --> s3
```

The platform is a modular monolith that runs as two processes, `api` and `worker`. Moderation is a separate service with its own database, because other applications use it too. Background jobs are written to an outbox table in the same transaction as the data and then delivered through Redis Streams.

- API contracts: [platform](api/platform.yaml), [moderation](api/moderation.yaml)
- Diagrams (PlantUML): [components](docs/diagrams/components.puml), [video publication](docs/diagrams/video-publication.puml), [comment check](docs/diagrams/comment-check.puml), [reports and appeals](docs/diagrams/reports-appeals.puml), [feed](docs/diagrams/feed.puml), [platform database](docs/diagrams/er-platform.puml), [moderation database](docs/diagrams/er-moderation.puml)

## Tech stack

| Layer          | Technologies                                                                              |
| -------------- | ----------------------------------------------------------------------------------------- |
| Frontend       | TypeScript, React (Vite), React Router, TanStack Query, openapi-fetch, hls.js, pnpm       |
| Backend        | Go (standard library HTTP router), pgx, sqlc, goose migrations                            |
| Moderation     | Go, ONNX Runtime                                                                          |
| Media          | FFmpeg, HLS                                                                               |
| Data           | PostgreSQL, Redis (streams, rate limits, live signals), SeaweedFS (S3-compatible storage) |
| Infrastructure | Docker Compose, Kubernetes (k3s, Kustomize), GitHub Actions, GitHub Container Registry    |
| Public access  | VPS gateway with Caddy (HTTPS) and a WireGuard tunnel to the host machine                 |

## Repository layout

```text
api/               OpenAPI contracts
backend/           platform: Go API server and database migrations
moderation/        moderation service: Go API server with its own database
frontend/          TypeScript web client
mobile/            Android application of a viewer, React Native with Expo
infra/             Docker Compose, Kubernetes manifests, gateway and deployment configs
docs/              diagrams and technical notes
tests/             end-to-end, load and coverage checks of the whole platform
examples/          applications that use the moderation service from outside
experiments/       measurements that support technical decisions
```

## Getting started

Requirements: Linux, Git, Go 1.27+, Node.js 22+ with pnpm (`corepack enable`), Docker.

```bash
git clone https://github.com/VasyliskG/lumen-stream.git
cd lumen-stream
make install   # frontend dependencies
make hooks     # Git hooks: format, linters, commit message
make services  # PostgreSQL, Redis and S3 in Docker
make api       # API server on http://localhost:8080, applies migrations at start
make moderation  # moderation service on http://localhost:8090
make worker    # background jobs: events and video conversion, needs FFmpeg
make web       # web client on http://localhost:5173, /api is proxied to the API server
```

Run `make help` for all targets, `make test` and `make lint` before pushing.

`make tools` downloads actionlint, hadolint, Gitleaks, sqlc, Squawk and Trivy into `.tools/` (pinned versions, checked by SHA-256). The hooks use them when they are present, and `make audit` looks for secrets and vulnerable dependencies. The same checks and CodeQL run in CI, and once a week without new commits. `scripts/lint-migrations.sh` checks new migrations with Squawk; the rules are in `.squawk.toml`.

Commit subjects follow `DYP-<number>: <summary>`, where the number is the task in the tracker.

The API server reads its settings from environment variables:

| Variable                         | Default                        | Purpose                                                                                                                                                                                                                                                                                                                                                         |
| -------------------------------- | ------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `API_ADDR`                       | `:8080`                        | listen address                                                                                                                                                                                                                                                                                                                                                  |
| `APP_ENV`                        | `development`                  | `development` (text logs) or `production` (JSON logs, no passwords from `.env.example`)                                                                                                                                                                                                                                                                         |
| `METRICS_ADDR`                   |                                | address of the numbers for the [monitoring](docs/monitoring.md), for example `:9091`; empty turns them off. Keep this port closed                                                                                                                                                                                                                               |
| `LOG_FORMAT`                     |                                | `json` writes JSON logs also in development                                                                                                                                                                                                                                                                                                                     |
| `PREPARE_ON_START`               | `true`                         | `false` leaves the migrations to the command `api prepare`, which also creates the bucket and runs once before several copies start                                                                                                                                                                                                                             |
| `API_SHUTDOWN_TIMEOUT_SECONDS`   | `10`                           | graceful shutdown timeout                                                                                                                                                                                                                                                                                                                                       |
| `DATABASE_URL`                   | required                       | PostgreSQL connection string. `pool_max_conns` in it limits the connections of one process; without it the limit is the number of processor cores, at least 4. In Docker it is 24 for `api` and `worker` and 8 for the moderation service. All processes together must leave some of the 100 connections of PostgreSQL for a backup and for a manual connection |
| `REDIS_URL`                      | required                       | Redis connection string                                                                                                                                                                                                                                                                                                                                         |
| `S3_ENDPOINT`                    | required                       | object storage address for the servers                                                                                                                                                                                                                                                                                                                          |
| `S3_PUBLIC_URL`                  | required                       | address of the site in the browser; upload links are signed for it                                                                                                                                                                                                                                                                                              |
| `S3_THUMBNAIL_URL`               | `S3_PUBLIC_URL`                | own address for thumbnails, for example behind a CDN. In Docker `THUMBNAIL_URL` sets it here and in the content security policy of the site                                                                                                                                                                                                                     |
| `EDGE_KEY`                       | not set                        | key of the [gateway with a cache](infra/edge/README.md), at least 32 characters. Without it links have no signature for a gateway                                                                                                                                                                                                                               |
| `S3_ACCESS_KEY`, `S3_SECRET_KEY` | required                       | storage credentials                                                                                                                                                                                                                                                                                                                                             |
| `S3_BUCKET`, `S3_REGION`         | `media`, `us-east-1`           | bucket and region                                                                                                                                                                                                                                                                                                                                               |
| `API_TRUSTED_PROXIES`            | `0`                            | number of reverse proxies in front of the server; tells which `X-Forwarded-For` entry is the client. The limits of sign-in count an IPv4 address or a /64 network of IPv6                                                                                                                                                                                       |
| `SMTP_ADDR`                      | not set                        | mail server for letters, `smtp.example.com:587`. Without it the site sends none: nobody has to confirm an email, and a forgotten password cannot be reset. Port 465 uses TLS from the start, the others STARTTLS; in production a server without encryption is refused                                                                                          |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | not set                        | sign-in to the mail server                                                                                                                                                                                                                                                                                                                                      |
| `MAIL_FROM`                      | required with `SMTP_ADDR`      | sender of the letters, `lumen-stream <no-reply@example.com>`                                                                                                                                                                                                                                                                                                    |
| `MODERATION_URL`                 | not set                        | address of the moderation service for the worker and the API server; without it new videos, comments and names wait and are not published, and in the moderator queue only reports and appeals can be decided                                                                                                                                                   |
| `MODERATION_API_KEY`             | required with `MODERATION_URL` | API key with the scopes `check,review,configure,admin`; the worker alone needs only `check`. Without `configure` everything works except the page of rules, and without `admin` except the page of moderation clients: they answer `502`                                                                                                                        |

`make api` fills in the connection strings for the local Docker services.

### Styles and themes of the interface

`frontend/src/styles` has one file for each part of the site; `base.css` keeps the colours, sizes and spaces as CSS variables, and `parts.css` the parts that all pages share. There is no component library: the browser already has `dialog`, `popover` and `light-dark()`.

A colour is written once with both themes, `--screen: light-dark(#ffffff, #1e2446)`. The user chooses a light theme, a dark one or the one of the system. `frontend/public/theme.js` applies the choice before the first paint: it is a separate file, because the content security policy forbids scripts inside the page.

### Languages of the interface

The web client speaks Ukrainian and English. It takes the language that the user chose in the menu, then the first known language of the browser, otherwise Ukrainian. The texts of a language are a separate file, and only the needed one is downloaded.

The texts are plain TypeScript objects in `frontend/src/i18n/uk` and `frontend/src/i18n/en`, one file for each part of the site. There is no library: a text with values is a function, so TypeScript checks the keys and the values, and `Intl` chooses the forms of words and formats dates and numbers.

```ts
subscribers: (n: number) =>
  count(n, { one: 'підписник', few: 'підписники', many: 'підписників' }),
noAccount: (link: Wrap) => <>Ще немає акаунта? {link('Створіть його')}</>,
```

To add a text, put it into both languages and use it in a component as `t.catalog.subscribers(5)`, where `t` comes from `useMessages()`. An error or a notice that stays on the screen is kept as a function, `(t) => t.common.offline`, so it changes together with the language.

`pnpm messages` fails when a key is missing in one of the languages, is extra or is not used. `pnpm lint` fails when a component has a text outside the dictionaries. Both run in CI.

The server sends data that does not depend on the language, so a change of the language needs no new requests:

- A category has the names `name` and `nameEn`. Without a translation the page shows the Ukrainian one.
- An automatic reason, for example of a rejection, is a code from `ReasonCode` in `api/platform.yaml`, and its text is in `common.reasons` of the dictionaries. The words of a moderator are shown as they are written. To add a code, put it into `backend/internal/moderation/reason.go`, the contract and both languages: a test and the type check find a missing one.

### Accounts

Registration gives the `viewer` role. An administrator changes roles on the page `/admin/users`; the first administrator is appointed from the command line:

```bash
make grant-role EMAIL=me@example.com ROLE=admin                                     # local server
docker compose -f infra/compose.yaml exec api /api grant-role me@example.com admin   # Docker stack
```

Passwords are hashed with Argon2id. Sessions are random tokens in an `HttpOnly` cookie, and the database keeps only their hashes. Applications without cookies get the token from `POST /api/v1/auth/token` and send it as `Authorization: Bearer`; browsers cannot use this route, see [`docs/security.md`](docs/security.md#sessions-of-applications). Cross-origin requests that change data are rejected, and sign-in attempts are limited per address.

With a mail server (`SMTP_ADDR`) accounts get more:

- **Confirmation of the email.** A new user gets a link for 24 hours. Until it is opened, the user can watch, like and subscribe, but not comment, write posts or upload videos. Accounts from before this feature count as confirmed.
- **Reset of a password.** The link works for one hour and once, a new one cancels the old one, and the change ends all sessions. The answer is the same for an unknown email.
- **Letters about safety:** the password was changed, somebody signed in from a new device. A browser is known by its cookie `device`, an application by the name of its device.

The page `/settings` changes the password and shows the active sessions; it works without mail too. The most used passwords are refused, the list is in `backend/internal/identity/common_passwords.txt`.

A letter is a row in `letters` and an event in the outbox, so a request does not wait for the mail server, and a failed letter is repeated for up to a day. The API server sends the letters and not the worker, which opens files of users and has no way to the internet.

#### Mail for development

```bash
make mail   # Mailpit: takes every letter, sends nothing further
SMTP_ADDR=localhost:1025 MAIL_FROM='lumen-stream <no-reply@example.com>' make api
```

The letters are on http://localhost:8025. For the stack in Docker put `SMTP_ADDR=mail:1025` and `MAIL_FROM` into `.env`, then run `make mail up`.

#### A real mail service

Any service with SMTP works. Many have a free plan with a limit of letters per day or per month: look for "free tier" and "SMTP relay" on the page with prices, and check that it allows letters to any address and not only to your own.

1. Get a domain. Letters from an address at a public mail provider do not pass the checks below.
2. Add the domain in the service. It shows the DNS records to create:
   - **SPF**, a TXT record of the domain or of its subdomain, says who may send for it: `v=spf1 include:<name from the service> -all`. A domain may have only one such record, so join it with an existing one.
   - **DKIM**, a TXT or CNAME record `<selector>._domainkey`, holds the public key. The service signs every letter with the private one.
   - **DMARC**, a TXT record `_dmarc`, says what to do with letters that fail both: start with `v=DMARC1; p=none; rua=mailto:<your address>` and change `none` to `quarantine` when the reports are clean.
3. Wait until the service shows the domain as verified, and create a separate SMTP user for the site.
4. Set `SMTP_ADDR`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `MAIL_FROM` with an address of this domain, and `PUBLIC_URL`, because the links lead to it. For Kubernetes see [docs/kubernetes.md](docs/kubernetes.md#letters). Turn off tracking of clicks in the service: it replaces the links and sees their keys.
5. Reset the password of your own account and open the source of the letter: `Authentication-Results` must have `spf=pass`, `dkim=pass` and `dmarc=pass`.

### Administration

Administrators have the pages under `/admin`:

- **Users**: search, roles, blocking. Blocking ends all sessions at once. The last active administrator cannot be blocked or lose the role.
- **Categories**: add and rename, with the names in Ukrainian and English. The slug stays as it is because links may contain it, and a category cannot be deleted because videos refer to it.
- **Moderation clients**: applications that use the moderation service, their limits and API keys. A full key is shown once and is not kept in the audit log, the logs or the browser.
- **Audit log**: who changed what and when, with the old and the new values.

The page of moderation clients needs the scope `admin` in `MODERATION_API_KEY`. The platform recognizes its own key by the prefix and does not let anyone revoke it, disable its client or lower its limit under 60 requests per minute, because moderation would stop. If the worker has another key, the platform does not know it, so check the prefix before you revoke a key of the same client.

If the key of the platform has no `admin` scope, create a separate client with it and issue a new key for the client of the platform:

```bash
make moderation-client NAME=admin SCOPES=admin   # prints the admin key
api=http://localhost:8090/v1
curl -H "Authorization: Bearer $ADMIN_KEY" $api/clients   # find the id of the platform
curl -H "Authorization: Bearer $ADMIN_KEY" -H 'Content-Type: application/json' \
  $api/clients/$CLIENT_ID/keys -d '{"scopes":["check","review","configure","admin"]}'
```

Put the new key into `MODERATION_API_KEY` and restart the API server and the worker.

### Moderation service

The service in `moderation/` checks content for any application, not only for this platform. It has its own contract, [`api/moderation.yaml`](api/moderation.yaml), and its own database, which it creates at the first start. A check takes texts, images and short excerpts of sound and gives one verdict: `allow`, `review` or `reject`. Texts are checked by the rules of the client and, if it is turned on, by a [model](#text-model). Images are checked by [another model](#image-model); without it they always wait for a moderator. Sound becomes text with a [speech model](#speech-model), and the text goes through the same rules; sound asks at most for a moderator and never rejects.

Every application is a client with its own thresholds and request limit. The first client is added from the command line, the key is printed once:

```bash
make moderation-client NAME=platform SCOPES=check,review,configure,admin   # local server
docker compose -f infra/compose.yaml exec moderation \
  /moderation create-client platform --scopes check,review,configure,admin # Docker stack
curl -H "Authorization: Bearer $KEY" http://localhost:8090/v1/thresholds
```

| Scope       | Allows                                       |
| ----------- | -------------------------------------------- |
| `check`     | send content for a check and read the result |
| `review`    | read the moderator queue and store decisions |
| `configure` | change the client's own thresholds and rules |
| `admin`     | manage all clients and keys                  |

The database keeps only the hash and the first characters of a key. A revoked key or a disabled client stops working at once. A client that exceeds its requests per minute gets `429` with `Retry-After`; all keys of a client share the limit. If the last `admin` key is lost, add another client with the same command.

To send a text for a check, add a rule first:

```bash
api=http://localhost:8090/v1
call() { curl -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' "$@"; }
call $api/rules -d '{"kind":"stop_word","value":"казино","action":"reject","isEnabled":true}'
call $api/checks -H 'Idempotency-Key: post-1' \
  -d '{"reference":"post:1","items":[{"kind":"text","label":"title","text":"Найкраще КАЗИИНО"}]}'
```

How the verdict is made:

- Rules look at every text: `stop_word`, `max_links` and `max_length`, each with the action `review` or `reject`. Stop words are whole words or phrases. Case, repeated letters and Latin letters that look like Cyrillic ones do not hide them, so such a variant of an existing word is the same rule and answers 409, but other word forms need their own rules.
- Analyzers return categories with a confidence from 0 to 1, and the client's thresholds turn it into a verdict. A category without thresholds goes to `review` from 0.5 and to `reject` from 0.9.
- The strictest result wins. An item that no analyzer understands or can read, for example a broken image, gives at least `review` with the category `unchecked`. If an analyzer fails or is late, the answer is `503`, never `allow`.
- `Idempotency-Key` is required. A repeated key returns the first result, even if the content differs.

A moderator reads the queue with `GET /v1/checks?state=awaiting_decision` and stores a decision, which overrides the verdict. Images are kept in the service's own bucket; the queue gives signed links that work for one hour.

To let the platform use the service in Docker, create a client with `--scopes check,review,configure,admin`, put its key into `.env` as `MODERATION_API_KEY` together with `MODERATION_URL=http://moderation:8090`, and run `make up` again. Every video has frames, so without the [image model](#image-model) all videos wait for a moderator. Sound waits in the same way without the [speech model](#speech-model). `MODERATION_SKIP_IMAGES=true` and `MODERATION_SKIP_AUDIO=true` let the frames and the sound pass during local development without the models; the service writes a warning to the log each time.

A new analyzer implements the `Analyzer` interface in `moderation/internal/analysis` and is added to `loadModels` in `moderation/cmd/moderation/main.go`.

| Variable                                                            | Default                         | Purpose                                                                                                                                                                                   |
| ------------------------------------------------------------------- | ------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `MODERATION_ADDR`                                                   | `:8090`                         | listen address                                                                                                                                                                            |
| `APP_ENV`                                                           | `development`                   | `development` (text logs) or `production` (JSON logs, no passwords from `.env.example`)                                                                                                   |
| `METRICS_ADDR`                                                      |                                 | address of the numbers for the [monitoring](docs/monitoring.md), for example `:9091`; empty turns them off. Keep this port closed                                                         |
| `LOG_FORMAT`                                                        |                                 | `json` writes JSON logs also in development                                                                                                                                               |
| `PREPARE_ON_START`                                                  | `true`                          | `false` leaves the database, the migrations and the bucket to the command `moderation prepare`, which runs once before several copies start                                               |
| `MODERATION_SHUTDOWN_TIMEOUT_SECONDS`                               | `10`                            | graceful shutdown timeout                                                                                                                                                                 |
| `DATABASE_URL`                                                      | required                        | PostgreSQL connection string of its own database; the user must be allowed to create it                                                                                                   |
| `REDIS_URL`                                                         | required                        | Redis connection string                                                                                                                                                                   |
| `S3_ENDPOINT`                                                       | required                        | object storage address for the service                                                                                                                                                    |
| `S3_PUBLIC_URL`                                                     | required                        | address that opens the bucket in the browsers of moderators; links to images are signed for it. In Docker it is the address of the site, `MODERATION_S3_PUBLIC_URL` changes it            |
| `S3_ACCESS_KEY`, `S3_SECRET_KEY`                                    | required                        | storage credentials; the keys must be allowed to create the bucket                                                                                                                        |
| `S3_BUCKET`, `S3_REGION`                                            | `moderation`, `us-east-1`       | bucket and region; a missing bucket is created at the start                                                                                                                               |
| `MODERATION_SKIP_IMAGES`                                            | `false`                         | `true` lets images pass without a check while there is no model for them; not allowed in production, no effect with `MODERATION_IMAGE_MODEL`                                              |
| `MODERATION_SKIP_AUDIO`                                             | `false`                         | the same for sound and `MODERATION_SPEECH_MODEL`                                                                                                                                          |
| `MODERATION_TEXT_MODEL`                                             | not set                         | directory with the text model, `/models/text` in Docker; without it only the rules check texts, and the service writes a warning at the start                                             |
| `MODERATION_TEXT_MODEL_THREADS`                                     | `4`                             | threads for one run of the model                                                                                                                                                          |
| `MODERATION_TEXT_MODEL_PARALLEL`                                    | `1`                             | runs at the same time; the model may take threads × runs processor cores                                                                                                                  |
| `MODERATION_IMAGE_MODEL`                                            | not set                         | directory with the image model, `/models/image` in Docker; without it images wait for a moderator, and the service writes a warning at the start                                          |
| `MODERATION_IMAGE_MODEL_THREADS`, `MODERATION_IMAGE_MODEL_PARALLEL` | `4`, `1`                        | the same as for the text model. The two models do not wait for each other, so together they may take 8 cores; with fewer cores lower the threads, the service warns about it at the start |
| `MODERATION_SPEECH_MODEL`                                           | not set                         | directory with the speech model, `/models/speech` in Docker; without it sound waits for a moderator, and the service writes a warning at the start                                        |
| `MODERATION_SPEECH_MODEL_THREADS`                                   | `4`                             | threads of the speech model. It works on one excerpt at a time                                                                                                                            |
| `MODERATION_ONNX_RUNTIME`                                           | `/lib/libonnxruntime.so.1.31.0` | ONNX Runtime library; the Docker image has it                                                                                                                                             |

#### Text model

The model looks for toxic Ukrainian texts and gives findings with the category `toxicity`. It is not in the repository or in the Docker image. To turn it on in Docker:

```bash
make moderation-model        # downloads and converts all models, needs about 6 GB of disk
echo MODERATION_TEXT_MODEL=/models/text >> .env
make up
make moderation-model-test   # optional: checks the answers and the time with the models
```

The files go to `moderation/models/text`, which Compose mounts read-only. The service compares their SHA-256 with `moderation/internal/toxicity/model.sha256` and does not start with other files. The model needs about 800 MiB of memory. With 4 threads a comment takes about 15 ms and a description of 4600 characters 0.6 s.

- The whole text is checked in windows of 512 tokens that overlap, and every sentence is also checked alone, because the model misses an insult among many neutral words. The highest confidence counts. Findings below 0.1 are not reported, so lower thresholds have no effect.
- The model knows profanity much better than insults without it: "Ти дурень!" passes. Add stop words for such cases. On 400 [independent texts](experiments/onnx/README.md#independent-texts) it found 72 % of the toxic ones, and 68 % of its alarms were right.
- One of three alarms on that set was wrong, and the model is almost always sure, so the default threshold for `reject` hides good texts too. On the page `/moderation/rules` set `toxicity` to 50 % for review and 100 % for reject: then a person decides.
- The [experiment with the whole service](experiments/moderation/README.md) sends labelled texts through the API and compares rules, model and thresholds, with the time of requests: `experiments/moderation/scripts/run.sh`. It supports the thresholds above.
- A request that needs more than 30 seconds, for example 20 texts of 20,000 characters, gets `503`, and other checks wait meanwhile. Limit the requests of clients that you do not trust.
- `make moderation` builds the service without native libraries, so it works only with rules. To use the model there, install g++, run `moderation/scripts/fetch-libs.sh moderation/lib`, and build with `-tags onnx` and `CGO_LDFLAGS=-L$PWD/moderation/lib`.

The model is [dardem/xlm-roberta-base-uk-toxicity](https://huggingface.co/dardem/xlm-roberta-base-uk-toxicity), converted to ONNX with int8 weights. Its card declares the license [OpenRAIL++](https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/blob/main/LICENSE.md): free use, also commercial, but not for the purposes that the license forbids, such as breaking the law, harassing or discriminating against people, or fully automated decisions that affect their legal rights. Whoever passes the model on or gives access to it must pass on these limits too.

#### Image model

The model looks for sexually explicit images and gives findings with the category `nsfw`. The same command prepares it, and it is turned on in the same way:

```bash
make moderation-model
echo MODERATION_IMAGE_MODEL=/models/image >> .env
make up
```

- **It sees** only nudity and sex, and only as a whole: one probability for a picture that is squeezed to 224x224 pixels. A small detail in a large picture can be lost.
- **It does not see** violence, blood, weapons, drugs, hate symbols or text inside a picture. It gives no finding for them, so with this model alone such a video is published. Frames are samples: at most 12 for a video and 15 for a [short one](#short-videos), so a short scene between them is not checked.
- **Quality.** The authors publish one number, an accuracy of 98 % on their own closed set. They give no recall and no precision, and we have measured neither: that needs a collection of explicit images, which this project does not download. So nobody knows here how much the model misses. We measured only [false alarms](experiments/onnx/README.md#false-alarms-of-the-image-model): 1 of 217 neutral photos (beach, sport, faces) and 1 of 162 frames of the demo videos got 0.5 or more.
- **Thresholds.** On the page `/moderation/rules` set `nsfw` to 80 % for review and 100 % for reject. With the default 50 % a frozen drop of water in the demo data waits for a moderator (0.72). With the default 90 % for reject a photo of a wounded face would be rejected (0.99), so leave that decision to a person. 80 % was chosen by neutral images only; it can also let more explicit ones through. For a strict site keep 50 %.
- **Broken images** get `review`, not an error: browsers open some files that Go cannot, so a person should look. The same goes for animations, where only the first picture would be checked, and for images with more than 16 megapixels or a side over 16384. The size is read before unpacking, because a file of a few kilobytes can unpack to gigabytes. One image takes at most about 250 MB while it is unpacked.
- The picture is turned as its EXIF data says, and transparent parts become white, as on a page.

With 4 threads for each model a video with 20 frames takes about 1.5 s, and a comment that comes at the same time waits no longer than usual. With 4 cores for both models a video takes about as long. The service with both models needs about 750 MiB of memory; the peak was 1.3 GiB, with 20 images of 16 megapixels in one request.

The model is [Falconsai/nsfw_image_detection](https://huggingface.co/Falconsai/nsfw_image_detection), converted to ONNX with int8 weights, under the license Apache-2.0. The file goes to `moderation/models/image` and is compared with `moderation/internal/nsfw/model.sha256`.

#### Speech model

The model turns speech into text, and the text goes through the stop words and the text model. The same command prepares it, and it is turned on in the same way:

```bash
make moderation-model
echo MODERATION_SPEECH_MODEL=/models/speech >> .env
make up
```

- **Sound never rejects.** The strictest verdict for sound is `review`, whatever a rule or a threshold says: the model hears only about four of five stop words exactly, so a person must listen. One function of the service decides it, `ceiling` in `moderation/internal/check/check.go`.
- **How it works.** The loudness is evened out in parts of five seconds, a detector finds speech, and only speech goes to the model. An excerpt without speech gives an empty text. Of the seven recordings of music, a street, a forest and rain from the [probe](experiments/speech/README.md) none got a word.
- **One wrong letter.** In sound a stop word of six letters or more also matches a word that differs in one letter, if that word has at least five. The moderator sees that the match is not exact. Short words, digits and a few ordinary words that are one letter away from a stop word, such as "курень", match only exactly. Texts and comments are compared exactly, as before.
- **What it misses.** "Мразі" is heard as "разі", and "гнида" and "наволоч" were never recognized. The numbers are in the [experiment](experiments/moderation/README.md#sound).
- **What is kept.** The service does not store the sound. The recognized text is kept like other checked texts. The platform keeps its excerpts, about 2 MB for a minute, next to the frames until the video is deleted, because a new title may need the same check again.
- **Excerpts.** The worker cuts the sound into minutes that overlap by two seconds and sends them one by one after the texts and the frames. They have their own queue, so comments and videos without sound do not wait for them. Every answer is saved, and after a failure the check goes on from the same minute.

A minute of continuous speech takes about 2.5 s with 4 threads. sherpa-onnx, which runs the model, brings its own ONNX Runtime 1.28.2 next to 1.31.0 of the other models; `make moderation-model-test` checks that both give the same answers under load as alone. With all three models the service took up to 2.2 GiB of memory while it listened to videos of 10 minutes; Compose and Kubernetes give it 3 GiB, because large images need more.

The model is [Parakeet TDT 0.6b v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) by NVIDIA under the license [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), converted to ONNX with int8 weights by the authors of [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) (Apache-2.0). The detector is [Silero VAD](https://github.com/snakers4/silero-vad) (MIT). The files go to `moderation/models/speech` and are compared with `moderation/internal/speech/model.sha256`.

### Full stack in Docker

```bash
cp .env.example .env   # optional: change ports or credentials
make up                # builds and starts everything, waits until healthy
make ps                # service status
make down              # stop (data volumes are kept)
```

| Service            | Local address         | Notes                                              |
| ------------------ | --------------------- | -------------------------------------------------- |
| Web client         | http://localhost:3000 | nginx, proxies `/api` to the API server            |
| API server         | http://localhost:8080 | `GET /healthz`, `GET /api/v1/version`              |
| Moderation service | http://localhost:8090 | `GET /healthz`, `/v1` needs an API key             |
| PostgreSQL         | localhost:5432        | user, password and database from `.env`            |
| Redis              | localhost:6379        | append-only persistence                            |
| S3 (SeaweedFS)     | http://localhost:8333 | buckets `media` and `moderation`, keys from `.env` |

Docker from snap stops the containers with `operation not permitted`. Install [Docker from docker.com](https://docs.docker.com/engine/install/) or, only for development, set `NO_NEW_PRIVILEGES=false` in `.env`.

All ports are bound to `127.0.0.1`. The default credentials in `.env.example` are for local development only.

### Kubernetes

The home server runs the same images in k3s: updates without a stop, two workers, recovery after a failure. Docker Compose stays for development and tests.

```bash
make tools        # once: k3d, kubectl, kubeconform, kube-linter
make k8s-lint     # check the manifests
make k8s-test     # an own cluster in Docker: rights, upload, copies, update under load, failures
make k8s-deploy   # install or update the home server
```

Installation, updates, return to the previous version, copies of the database and measurements: [docs/kubernetes.md](docs/kubernetes.md).

### Monitoring

Panels, logs of both servers and messages about failures: `make monitoring`, see [docs/monitoring.md](docs/monitoring.md).

### Security

[docs/security.md](docs/security.md) goes through the OWASP Top 10: what is done, where, how it is checked and what is missing. Before the site is opened to others:

- set `APP_ENV=production`, your own `POSTGRES_PASSWORD` and `S3_SECRET_KEY`, and `PUBLIC_URL` with `https://`. With the passwords from `.env.example` the servers stop with an error. Without `APP_ENV=production` they do not check this, and the session cookie also goes over plain HTTP;
- set `API_TRUSTED_PROXIES=2` if a gateway stands in front of nginx. The gateway must send `X-Forwarded-For` and `X-Forwarded-Proto`; with `https` in the latter nginx turns on HSTS;
- open only the port of `web` to the gateway and run `scripts/check-stack.sh`. It asks the running containers about ports, users, rights and networks;
- install the gateway with its limits of traffic, see [docs/edge.md](docs/edge.md).

A new route of an API needs a row in `access_test.go` of its service, otherwise the tests fail. The same tests compare every answer with the OpenAPI contract, and a field that the contract does not name is an error.

### Tests of the whole platform

```bash
make e2e          # the main scenarios in a browser, about 3 minutes
EDGE=1 make e2e   # the same through the gateway of infra/edge
make edge-test    # only the gateway, without the platform
make e2e-models   # the same for the moderation models, needs make moderation-model
make coverage     # coverage of the core, needs make services
make load         # capacity and delays, needs the models and an idle machine
```

They need only Docker, Go and Node.js with pnpm. The tests start their own stack `lumen-tests` with other ports and volumes, so the data of a developer stays untouched, and the browser comes from the image of Playwright.

- **End-to-end.** An author uploads a video through the page, it is converted, checked and published; a viewer finds it, watches it to the end, likes it and gets a similar one in the feed. A forbidden word in the title rejects a video and the author sees the reason. A doubtful one waits for a moderator and appears after the decision. The tests wait for a state, never for a fixed time, and a failed test is not repeated. CI has no models: there the rules decide, and images and sound pass unchecked.
- **Mail.** `make e2e` starts the stack with a mailbox, so the people of the tests confirm their emails. One of them forgets the password, resets it through the letter and ends a session.
- **Addresses.** Every person of the tests comes from an own address: the stack trusts one more proxy, and the tests write `X-Forwarded-For` in its place. The limits of requests stay on.
- **Pages.** `cd tests && pnpm pages` fills the running stack and opens every page in both themes at 1440 and 360 px: axe must find nothing, nothing may be wider than the window, and the Tab key must go through the page in order with a visible focus. Then `tests/scripts/lighthouse.sh` measures the home page, the catalog and a video three times. It fails when accessibility is below 95 or a page is slower than the limits in `tests/pages/lighthouserc.json`.
- **Coverage.** CI fails below 70 % for `backend/internal` or `moderation/internal` and shows a table in its summary. Not counted: code generated by sqlc, helpers of tests, and the bridge to ONNX Runtime, which `make moderation-model-test` checks with the real models.
- **Load.** The method and the numbers are in [tests/load/README.md](tests/load/README.md).

### Mobile application

`mobile/` is an application for viewers on Android: sign in, recommendations, search, watching with the position shared with the site, the [feed of short videos](#short-videos), likes, subscriptions, comments, history and own playlists. It uses the same API types, TanStack Query and `openapi-fetch` as the site, and takes its texts from `frontend/src/i18n`; the texts of the application only are in `mobile/src/i18n`. The language and the theme follow the phone until the user chooses others in the account tab, and the size of the text always follows it.

The feed of short videos keeps at most three players: the video on the screen and its neighbours, of which only the first seconds are loaded. While the phone saves mobile data (Data Saver of Android), only the list is loaded in advance. A small module in `mobile/modules/data-saver` asks the phone about this mode, because the packages of Expo do not tell it. With a screen reader the feed also has buttons for the next and the previous video.

There are two versions, which can be installed side by side:

| Version      | `APP_VARIANT` | Addresses                                          |
| ------------ | ------------- | -------------------------------------------------- |
| lumen dev    | `development` | also `http://`, for a computer in the home network |
| lumen-stream | not set       | only `https://`, Android itself refuses the others |

The application asks for the address of the site at the first start, and the account tab changes it. `LUMEN_SERVER_URL` during the build sets the first address. The key of the session is encrypted by the phone (`expo-secure-store`), belongs to one address and is not sent to another one.

CI builds both APK files for changes of the application, without the service of Expo, and adds them to the run (workflow **Mobile**, Artifacts). To watch videos of your computer on a phone, take `lumen-development-apk` and start the platform with an address that the phone can open, because the links to media contain it. The stack listens only on `127.0.0.1`, so the simplest way is a cable:

```bash
make up                          # the site on http://localhost:3000
adb reverse tcp:3000 tcp:3000    # localhost of the phone is now the computer
adb install lumen-development.apk   # then enter http://localhost:3000 in the application
```

For the public address set the repository variable `MOBILE_SERVER_URL`, and for an own signature the secrets `ANDROID_KEYSTORE_BASE64` and `ANDROID_KEYSTORE_PASSWORD`. Keep the key: Android installs an update only with the same one. Without the secrets the APK has the public test key.

```bash
keytool -genkeypair -keystore release.keystore -alias lumen -keyalg RSA -keysize 4096 -validity 10000
base64 -w0 release.keystore      # the value of ANDROID_KEYSTORE_BASE64
```

Development needs Node.js with pnpm, and a build on the computer also JDK 17 and the Android SDK:

```bash
cd mobile
pnpm install
pnpm test && pnpm lint && pnpm typecheck
pnpm android       # builds and starts the development version on a phone or an emulator
```

`mobile/e2e/run.sh` goes the way of a viewer with [Maestro](https://maestro.dev) on the stack of the end-to-end tests: signing in, search, watching, a like, history, short videos, then a closed session, a hidden video and a lost network. CI runs it on an emulator and keeps the screenshots.

### Media files

Files live only in the object storage. The browser uploads a video straight to the bucket with a signed URL that fixes the file type and the exact size (up to 500 MB). The web server passes `/media/` on to the storage, so the bucket works on the same address as the site and stays closed without a signature.

After the upload the worker checks the file (up to 15 minutes, MP4, MOV, WebM or MKV), converts it to HLS in up to three qualities without upscaling, and takes a preview and sample frames for moderation. The original file is then deleted. If the file cannot be processed, the author gets the reason. Authors take turns, so many videos of one author do not hold up the others. Several workers can run at the same time, and each author has at most one conversion.

Then the worker sends the title, description, tags and frames to the moderation service. The video becomes public, is rejected with a reason, or waits for a moderator. New texts are checked again, and the frames are sent only until they are approved once. While the service does not answer, the video stays hidden and the check is repeated every minute.

Comments go the same way: a new or edited comment is visible only to its author until the service allows it.

A published comment can be answered. Threads have one level: a reply to a reply goes to the same thread and starts with the name of the answered user. The list of comments has only the first level with the number of published replies, and the replies are a separate list, the oldest first. A comment that is deleted, rejected or checked again after a change looks the same to others: while it has replies, an empty "deleted" comment holds them. The text of a deleted comment is erased, and the empty row goes away with its last reply.

The title and description of a channel and the title of a public playlist are checked too. The owner sees a new name at once with its status, everyone else sees the last approved one. A channel that was never approved is shown as `@handle`, and a public playlist answers 404 until its title is approved. Private playlists are not checked.

A Redis Stream keeps a limited number of events, so a long outage or a restart of Redis without its data can lose some of them. At the start and every five minutes the worker compares the waiting videos, comments and names with the events that are still queued and repeats only the missing ones. While the moderation service is down, the queued events are not repeated, so the queue does not grow.

Moderators and administrators see the waiting content on the page `/moderation`, the oldest first, with the reasons and the frames. A decision goes to the moderation service first and then to the platform; if the second step fails, repeating the decision finishes it. If the service has lost the check, the platform applies the decision alone. The author sees the reason of a rejected video in the studio. The browser of a moderator loads the frames through the web server, which passes `/moderation/<client>/` on to the storage. The pages show images only from the address of the site, so `MODERATION_S3_PUBLIC_URL` must stay equal to `PUBLIC_URL`.

On the page `/moderation/rules` they change the rules and thresholds that the service applies to the platform. New values work from the next check; published content is not checked again. Every change goes to the audit log with the old and the new values. The key of the platform needs the scope `configure` for this. The scopes of a key do not change, so a platform with an older key needs a new one: add a key to the same client on the page `/admin/clients` or, without the scope `admin`, [with curl](#administration). A new client would start without the rules and the checks of the old one.

The player gets its playlists from the API, which checks access every time and signs a link for each segment. The links work for at least two hours; when they expire, the player loads the playlist again and goes on.

Thumbnails and segments are cached. Everybody gets the same link to a file for an hour (thumbnails) or half an hour (segments), so the browser does not load it again. A gateway in front of the server can keep the files too, and then each of them leaves the server once: [infra/edge](infra/edge/README.md).

While a signed-in user watches, the player sends events: the start, the position every ten seconds and on a pause, and the end. The last position is sent even when the tab is closed, so the video continues from there, and the history shows it. A view counts after ten seconds of watching or at the end, at most once in 24 hours for one user and video, so a short video that plays in a circle adds one view. Clearing the history does not change the number of views.

Users put videos into playlists, up to 200 playlists with 500 videos each. A private playlist is visible only to its owner, a public one, after the check of its title, to everyone who has the link. A video that is hidden for a while keeps its place in the playlist, even if the owner changes the order in the meantime.

The catalog uses the full-text search of PostgreSQL. It has no Ukrainian dictionary, so the API cuts common word endings and skips prepositions: "карпати" also finds "у Карпатах". Matches in titles rank higher than matches in descriptions, and videos where the words are only [said](#subtitles) come last.

### Subtitles

The [speech model](#speech-model) of the moderation service hears every video once, and the same text decides about the sound, becomes subtitles and is searched. Without that model there are no subtitles.

- **Lines.** A line has at most two rows of 42 characters and 6 seconds. It ends at a pause or at the end of a sentence. A video with fewer than three words gets no subtitles: in music the model hears a single "Yeah." now and then.
- **Access.** `GET /videos/{videoId}/subtitles.vtt` returns WebVTT to those who can watch the video, and 404 to the others. The player loads it with a `<track>`; the key is `C`, and the browser remembers the choice.
- **Corrections.** On the page `/studio/videos/{videoId}/subtitles` the author corrects the text or turns the subtitles off. The changed lines go through moderation, and until the decision viewers see the previous text. A new recognition never replaces corrected subtitles.
- **Search.** A result has the phrase and its time, and the link opens the video there. The words of a query must stand in one line or in two neighbouring ones.

Videos uploaded before this feature get subtitles from a command. It needs the speech model, reads only videos without subtitles and can be repeated. A text with a doubtful word goes to moderation first:

```bash
cd backend && MODERATION_URL=... MODERATION_API_KEY=... go run ./cmd/worker subtitle-videos   # local server
docker compose -f infra/compose.yaml exec worker /worker subtitle-videos                      # Docker stack
```

Update the moderation service before the worker: the old one refuses a request with the new field `withTranscript`.

**Quality.** Wrong, missed and extra words in recordings of real people, compared with their published texts:

| Recording                                                                                                                                   | Words         | Errors              |
| ------------------------------------------------------------------------------------------------------------------------------------------- | ------------- | ------------------- |
| Ukrainian, read sentences, three recordings of 12 sentences ([FLEURS](https://huggingface.co/datasets/google/fleurs), CC BY 4.0)            | 198, 213, 230 | 5.1 %, 9.9 %, 7.4 % |
| English, a talk ([Wikimedia UK](https://commons.wikimedia.org/wiki/File:An_update_from_Scots_Wikipedia,_from_Wikimedia_UK.webm), CC BY 3.0) | 553           | 3.1 %               |
| English, an information video ([UK Parliament](https://commons.wikimedia.org/wiki/File:Your_voice_in_UK_Parliament.webm), CC BY 3.0)        | 286           | 0.7 %               |
| English, the first four minutes of a film ([Elephants Dream](https://commons.wikimedia.org/wiki/File:Elephants_Dream.ogv), CC BY-SA 2.5)    | 107           | 42.1 %              |

So clear speech is readable, names are often wrong, and the dialogue of a film is not. The Ukrainian recordings are read aloud by men; ordinary Ukrainian talk was not measured and is probably worse. Numbers written in another way ("11" and "eleven") count as errors. Of eleven pieces of music ten got no subtitles; the other one got four invented lines.

### Reports and appeals

A signed-in viewer can report a published video or comment of another user: a reason from the list and an optional explanation, up to 20 reports an hour. The content stays visible until a moderator decides. An author can appeal once against the rejection of a version of a video, a comment, or the name of a channel or a playlist.

Both come to the same page `/moderation`, which shows where each item is from and can be filtered by it. Content is in the queue once, with the number of people who have reported it, their reasons and explanations. Nobody sees who they are, neither the author nor the moderators.

- "No violation" closes the reports, and new ones about the same version do not return it to the queue. "Reject" hides the content, and the author sees the reason.
- If the author changes the content while a report waits, the report stays open for the new version, otherwise a small edit would cancel it. The moderator sees that the content has changed, and a decision about the old version is refused.
- After a rejection because of reports the automatic check cannot publish the next version alone, because it has already missed the violation once. A moderator looks at it first.
- An appeal belongs to one version, so a change of the content closes it. The answer is final for this version, and the author gets a notification either way. An approved video returns with the same link, views and likes.
- Nobody decides on their own content, also after an ordinary check, or on appeals against their own rejections, while there is another active moderator or administrator. If there is nobody else, the audit log shows it.

These decisions live in the table `review_cases` of the platform. The moderation service keeps its first decision for good, so it takes no part, and the decisions work while it is down. A repeated check of the same version does not bring the old verdict back. The statistics count reports and appeals apart from the checks.

### Statistics of an author

The pages `/studio/stats` and `/studio/videos/{id}/stats` show how a channel and one video were watched in the last 7, 28 or 90 days, for all time or between two dates, next to the same number of days before. The numbers come from the events of the player at the moment of the request.

- **View**: the same one that the counter under a video counts (`is_counted`), so both numbers agree. Only signed-in viewers are recorded. Clearing the history deletes the list of the viewer and the positions to continue from, but not the events, so the statistics stay the same. Deleting a video removes its views from the channel.
- **One view** includes everything the viewer did with the video within a day after it was counted: whoever reloads the page or returns in the evening continues the same view.
- **Watch time** is the sum of the steps between neighbouring events of one viewing. A step counts when the position moved forward and not faster than the double speed; the rest is a jump. The average share of a view is at most 100%.
- **Retention** is the share of views whose furthest position is at a moment or after it. A part skipped by a jump forward counts as reached, because the viewer did not leave there; going back and repeating change nothing. An interrupted view ends at its last event. The player sends the position every 10 seconds, so the points of the curve are at least 10 seconds apart (except for the end), and at most 32.
- **The other videos** beside the retention curve are of the same kind, ordinary or short. Their length differs, so a view is compared at the same part of its video.
- **Source** of a view is the link that the viewer clicked. The pages pass it in the state of the router, not in the address, because people share addresses. A new tab loses the state, so the page with the link comes from `document.referrer`. Only the event that added the view keeps the source and the text of the search. Older views and the mobile app have the source `unknown`.
- **Subscribers**: the table `subscription_events` keeps who joined and left. Those who left before this table appeared are unknown, and the page gives the date. A subscription belongs to the last video that the person watched in the 24 hours before it.
- **New viewers** had no view of the channel before the period. A view is from a subscriber when the person was subscribed at that moment.
- **First day and week** of a video are compared with up to 10 previous videos of the same kind at the same age.
- **Day** starts at midnight in the time zone of the browser, which the page sends as `timezone`. Today is not over, so the previous period ends at the same time of the day.
- **Privacy**: nobody but the author gets the statistics; for others, moderators included, the answer is 404. The author never sees who watched. Watch time, the average share and retention need at least 5 different viewers besides the author. The same rule hides small groups: a source, an hour, a day of the week, a video in the table. When the hidden groups together have fewer than 5 people, the next smallest group is hidden too, so nobody finds the number by subtraction. A text of the search is shown when at least 5 different people typed it. Comparing many own periods can still narrow a group down, because the number of views of a day is not hidden.
- **Speed**: one query reads the views of the period, and the rest is counted in memory. With 150 000 events of one channel the answer takes about 0.3 s, so nothing is counted beforehand.

### Community posts

An author writes posts between videos: a text with up to 4 images and a card of an own video, or a poll with 2–5 answers. They are on the tab “Спільнота” of the channel (`/channels/:id/community`) and, for subscribers, on `/community`. Likes and comments with replies are the same ones as under a video: a row of `comments` belongs either to a video or to a post.

- **Check before others see it.** Every saved text is a new version (`post_versions`). Others see the last approved one, the author sees the newest with its state. The worker sends the text, every answer and every image of a version in one check, so a post is approved or hidden as a whole. The moderation service did not change for this: a post is only another set of texts and images. Reasons, appeals, reports and the queue work as for a video.
- **Images.** The browser sends a JPEG, PNG or WebP file up to 10 MiB straight to the storage. FFmpeg in the worker makes a JPEG of at most 1600 px and 1 MiB without metadata, so the place of a photo does not leak, and the original is deleted. The links are signed. A link that somebody has already received works for up to about an hour after a post is hidden; the files of a deleted post are deleted at once. A file that no post uses is deleted after a day.
- **Polls.** One person has one vote, and the primary key of `post_votes` keeps it so for parallel requests. The numbers come after the vote; the API never tells who has voted. The answers cannot change after the first publication.
- **Limits.** 10 posts a day for a channel, deleted ones count too; 30 edits and 60 images an hour.
- **Notifications.** Subscribers get one about the first publication of a post. “Налаштування” has a switch for them, which does not touch the news about videos.

### Notifications and live updates

The worker stores notifications: for an author about a published, rejected or failed video, a rejected comment, the answer to an appeal and a new comment under a video, for a user whose comment is answered, for subscribers about the first publication of a video. An author of a video who is also the answered user gets one notification. They are deleted after 90 days.

Open pages learn about changes from server-sent events. The worker sends a signal through Redis Pub/Sub, every API server passes it to its streams, and the page reads the data again from the ordinary API. A signal has only the kind of the change and the identifier of the video, so a lost one costs nothing but time: after a new connection the page reads everything again, and without a stream it asks the server from time to time.

All tabs of a browser share one stream with the Web Locks API, because a browser opens only about six HTTP/1.1 connections to a site. Browsers have this API only on HTTPS and on localhost; on other addresses the pages work without the stream. A proxy in front of the API server must not buffer the streams or close them before 25 seconds of silence; the nginx settings in `frontend/` need nothing more.

### Demo data

`make demo` fills an empty platform with believable data for development and screenshots: users, channels, videos, comments, likes, subscriptions, playlists and views. The command works through the API like ordinary users, so the videos are really converted and moderated. Fifteen of the videos are upright excerpts of the same films for the feed of short videos. It needs FFmpeg and about 500 MB of downloads. The first run takes 5 to 15 minutes: Wikimedia limits downloads and may ask for a pause of ten minutes, which the command waits out.

The platform must be connected to the moderation service, and here the key also needs the scope `configure`, because the command adds two rules. For the Docker stack:

```bash
make up
docker compose -f infra/compose.yaml exec moderation \
  /moderation create-client platform --scopes check,review,configure
# put MODERATION_URL=http://moderation:8090 and the key as MODERATION_API_KEY into .env
make up
read -rs DEMO_PASSWORD && export DEMO_PASSWORD   # at least 10 characters
make demo
```

If the platform already has a client, add a key with these scopes to it (`POST /v1/clients/{clientId}/keys`): rules belong to a client, not to a key.

All accounts use this password, and it is not stored anywhere else. Authors are `demo-olena`, `demo-taras`, `demo-marko` and `demo-sofiia`, viewers are `demo-ivan`, `demo-nadiia` and `demo-petro`, and there are `demo-moderator` and `demo-admin`; the addresses end with `@example.com`.

One video and one comment stay in the moderator queue on purpose, and one comment is rejected by a rule. A repeated run adds only what is missing, so after a failure just start it again. With `APP_ENV=production` the command refuses to work; for the real site see [docs/kubernetes.md](docs/kubernetes.md#demo-data). `make demo ARGS=remove` deletes the demo accounts and all they have made, but not the two rules. For servers started with `make api`, `make worker`, `make moderation` and `make web`, set `MODERATION_URL=http://localhost:8090`; `make web` is needed because uploads go through the site. `DEMO_API_URL` changes the address of the API.

The files are not in the repository. The command takes them from the addresses in `backend/cmd/demo/catalog.go`, checks their SHA-256 and keeps them in the cache folder of the user (`~/.cache/lumen-stream-demo`). The excerpts are shortened, scaled down to 720p and converted, and the description of every video names the author and the licence:

| Film                                                                                                                                                                                             | Author                                                                                          | License                                                         |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| [Sintel, trailer](https://durian.blender.org/sharing/)                                                                                                                                           | © copyright Blender Foundation, durian.blender.org                                              | [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/)       |
| [Elephants Dream](https://orange.blender.org/blog/creative-commons-license-2/)                                                                                                                   | © copyright 2006, Blender Foundation / Netherlands Media Art Institute / www.elephantsdream.org | [CC BY 2.5](https://creativecommons.org/licenses/by/2.5/)       |
| [Zooming onto the galaxies NGC 1512 and NGC 1510](https://esahubble.org/videos/heic1712a/)                                                                                                       | ESA/Hubble, Digitized Sky Survey, Nick Risinger (skysurvey.org)                                 | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)       |
| [Dancing Raisins](https://commons.wikimedia.org/wiki/File:Dancing_Raisins.webm)                                                                                                                  | Martin.Zapletal                                                                                 | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)       |
| [Frozen drop](https://commons.wikimedia.org/wiki/File:Frozen_drop.webm)                                                                                                                          | Maxim Bilovitskiy                                                                               | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)       |
| [Additive colors](https://commons.wikimedia.org/wiki/File:Additive_colors.ogv)                                                                                                                   | Zátonyi Sándor (Fizped)                                                                         | [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/)       |
| [Tomato Juice Rainbow](https://commons.wikimedia.org/wiki/File:Tomato_Juice_Rainbow.webm)                                                                                                        | Martin.Zapletal                                                                                 | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)       |
| [2015-09-25-Fähre-Bamberg](https://commons.wikimedia.org/wiki/File:2015-09-25-F%C3%A4hre-Bamberg.webm)                                                                                           | Ermell                                                                                          | [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/)       |
| [Great Seto Bridge - Aug 17 2017](https://commons.wikimedia.org/wiki/File:Great_Seto_Bridge_-_Aug_17_2017.webm)                                                                                  | Nesnad                                                                                          | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)       |
| [Sagano Scenic Railway - Aug 2017](https://commons.wikimedia.org/wiki/File:Sagano_Scenic_Railway_-_Aug_2017.webm)                                                                                | Nesnad                                                                                          | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)       |
| [Tour de France 2023 - franchissement de la Garonne à Langon - Peloton](https://commons.wikimedia.org/wiki/File:Tour_de_France_2023_-_franchissement_de_la_Garonne_%C3%A0_Langon_-_Peloton.webm) | Philh-591                                                                                       | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| [How to crochet sl st turning into ch](https://commons.wikimedia.org/wiki/File:How_to_crochet_sl_st_turning_into_ch.webm)                                                                        | Bastique                                                                                        | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)       |
| [Cooking Salmon 20200410 141528](https://commons.wikimedia.org/wiki/File:Cooking_Salmon_20200410_141528.webm)                                                                                    | Edvaldo LL Souza                                                                                | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |
| [Cuisine au wok au Sun Sep (Beynost)](https://commons.wikimedia.org/wiki/File:Cuisine_au_wok_au_Sun_Sep_%28Beynost%29.webm)                                                                      | Benoît Prieur                                                                                   | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/)   |
| [A grazing horse at the Écomusée de la Bintinais](https://commons.wikimedia.org/wiki/File:A_grazing_horse_at_the_%C3%89comus%C3%A9e_de_la_Bintinais.webm)                                        | Seb35                                                                                           | [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/)   |
| [Cat behaviour - self-grooming](https://commons.wikimedia.org/wiki/File:Cat_behaviour_-_self-grooming.webm)                                                                                      | Learnerktm                                                                                      | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)       |
| [German shepherd eating apple (1)](https://commons.wikimedia.org/wiki/File:German_shepherd_eating_apple_%281%29.webm)                                                                            | Shadster                                                                                        | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) |

### Similar videos

The page of a video shows up to 12 similar ones. The worker counts them at start and then every hour, with the same code that the evaluation measures: videos are similar when they have common viewers, common tags or the same category. A like, a place in a playlist or a view of more than half is one vote, and a user has one vote per video. Two common viewers are the least that counts, so a list does not show what one person watches.

The new list replaces the old one in one transaction, and only one worker counts at a time. The API looks at the status of every video at the moment of the request, so a hidden video disappears at once. When there are fewer than 12, for example for a video published a minute ago, it adds videos with the same tags, then of the same category, then the most viewed.

### Personal feed

The home page is a feed of ordinary videos, `GET /feed`; [short ones](#short-videos) have their own. The catalog with categories, search and sorting is at `/videos`, and its old addresses lead there. The feed is made at the moment of the request ([diagram](docs/diagrams/feed.puml)), so a like changes it at the next visit. Only the similarities of videos are counted in advance.

Every ten places are filled in the same way. When a list ends, the next one takes its places:

| Places   | Videos                                                                                                            |
| -------- | ----------------------------------------------------------------------------------------------------------------- |
| 7 of 10  | the largest sum of similarities to everything the user has voted for, the code that the evaluation below measures |
| 2 of 10  | similar to each of the last three votes, so one more like is visible even after a thousand others                 |
| 1 of 10  | new videos, at most 14 days old and with fewer than 3 votes, the topics of the user first                         |
| the rest | popular videos: by votes of the last 30 days, then by all votes, by views and by date; favourite categories first |

- **Guests and new users** have no votes, so they get the popular and the new videos.
- **Seen videos.** A vote is a like, a place in a playlist or a view of more than half. Videos with a vote and own videos are not shown. A video left before the middle stays: this may be chance, and it does not count as interest either.
- **Channels.** At most two videos of one channel go one after another, while there are others.
- **Pages.** The first page saves the order of the feed, at most 500 videos, in Redis for two hours, and the cursor points into it. A like in the meantime cannot repeat or lose a video. A video hidden in the meantime is skipped. Without Redis the feed has only the first page.
- **Freshness.** Votes of the viewer are read every time. The list of videos, their popularity and the factors below stay in the memory of the API for a minute.

**Signals of moderation.** The score of a video is multiplied by a factor of its channel, `1 - (rejected / decided - 0.2)`, but not less than 0.5 and not more than 1. It counts the videos with a decision in the last 90 days, and only the last decision about each. Fewer than two rejected videos change nothing. A video whose current version a moderator has approved always has the factor 1: the decision of a person has priority. The formula is in `backend/internal/recommendation/penalty.go`; search, the catalog, subscriptions and the page of the channel do not use it.

**Control by the viewer.** The menu of a card and of a short video tells why the video is there and lets a signed-in viewer refuse it. The page `/interests` has the chosen topics and everything hidden.

- **Not interested** hides one video, and the scores of similar ones in both feeds are multiplied by `1 / (1 + 2 * similarity)`, but not less than 0.5. One mark leaves five eighths of the score of a video with the same topics: such videos go lower and do not disappear. The last 100 marks lower others. A mark is worth more than a like of the same video.
- **Do not recommend the channel** hides all its videos and lowers nothing else. A subscription stays.
- Both work for the two feeds and for similar videos, also on the next page of an open feed. Search, the catalog, subscriptions and the page of the channel do not change, and a link to a hidden short video opens it.
- **The reason.** The saved order of the feed keeps the video that has given the most similarity. Its title is shown only while the video is in the history of the viewer.
- **A clean slate** saves only the moment. The feeds of this viewer ignore everything before it, so they are the same as for a new user with the same topics. The history, the likes, the playlists, the subscriptions and the hidden videos stay. A video added later to an older playlist gives no vote, because this vote has the time of the playlist.

### Short videos

An upright video of at most a minute is short; the author does not choose it. The rule is only in `Info.IsShort` of `backend/internal/media`: the height is more than the width after the rotation that a phone writes into the file, and one second more is allowed, because files round their length. The worker stores the size and the result with the video. Between 8 and 15 frames of a short video go to moderation, one every 4 seconds or more often.

`GET /shorts` is the feed of short videos. One item has everything to show and play a video. `start` puts a given video first, for links. The feed is made and saved like the personal one, with these differences:

- **Interest** is a view to the end, not to the half. Two or more full views count twice. The clients send every round with a new `viewId`.
- **Skipped** means that the viewer went on in less than 3 seconds; the client sends the event `skip`. The video does not come back, and the scores of similar ones are multiplied by `1 / (1 + sum of similarities to the skipped videos)`, but not less than 0.5. One skip takes away less than a quarter when only the topics are common. The last 100 skips count. Clearing the history forgets them.
- **Both feeds** learn from all votes: a like of an ordinary video about mountains also raises short ones about mountains.

The catalog, the search and the page of a channel have the parameter `format`: `all`, `regular` or `short`.

Videos processed before the platform stored the size do not count as short. Run this once after the update; a repeated run reads only the videos that are still without a size:

```bash
cd backend && go run ./cmd/worker measure-videos                              # local server
docker compose -f infra/compose.yaml exec worker /worker measure-videos       # Docker stack
```

On the site the feed is the page `/shorts`, one video on the screen. A swipe, the wheel, the keys `↑` and `↓` or the buttons go to the next one; the space bar stops the video and `M` turns the sound off. The page has three players, for the video on the screen and its neighbours. The next video loads its playlists and the first segment in advance, but not when the browser asks to save traffic or the network is slow. A browser may refuse to start with sound; then the videos play without it until the viewer turns it on.

### Evaluation of recommendations

`backend/cmd/receval` measures the recommendation methods of the platform on open data, see [the protocol and the results](experiments/recommendations/README.md):

```bash
experiments/recommendations/scripts/fetch.sh   # MovieLens 32M, 239 MB
cd backend && go run ./cmd/receval -data ../experiments/recommendations/data/ml-32m.zip -method popular
```

The most accurate method there is a matrix factorization (ALS): its NDCG@10 is 21 % higher than that of the item-based method, and 19 % higher when all users have one common boundary in time. The platform still uses the item-based one: it can recommend a video without likes by its tags, explains every recommendation, and is counted in seconds instead of half an hour.

The data is [MovieLens 32M](https://grouplens.org/datasets/movielens/32m/) by GroupLens, University of Minnesota, which does not endorse this project. It is free for research; commercial use needs permission. Source: F. Maxwell Harper and Joseph A. Konstan. 2015. The MovieLens Datasets: History and Context. ACM Transactions on Interactive Intelligent Systems 5, 4: 19:1-19:19. <https://doi.org/10.1145/2827872>

### Example client of the moderation service

`examples/reviews` is a small site with reviews of a coffee shop. It shares no code, database or accounts with the platform and knows the moderation service only from its [contract](api/moderation.yaml), like an application of another team. It is one Go program without dependencies; the reviews and the photos are files in `examples/reviews/data`.

A new review is saved first and then checked. It is published, rejected with a reason, or waits for the owner of the coffee shop, who decides on the page `/owner`. If the service does not answer, refuses the key or answers `429`, the review stays hidden and the check is repeated with the same `Idempotency-Key`. The API key stays on the server and needs only the scopes `check` and `review`.

```bash
cd examples/reviews
read -rs REVIEWS_MODERATION_KEY && export REVIEWS_MODERATION_KEY
read -rs REVIEWS_OWNER_PASSWORD && export REVIEWS_OWNER_PASSWORD   # at least 10 characters
go run .   # http://localhost:8070, the page of the owner is /owner with any user name
```

| Variable                 | Default                 | Purpose                                |
| ------------------------ | ----------------------- | -------------------------------------- |
| `REVIEWS_ADDR`           | `127.0.0.1:8070`        | listen address                         |
| `REVIEWS_DATA_DIR`       | `data`                  | directory for the reviews and photos   |
| `REVIEWS_MODERATION_URL` | `http://localhost:8090` | address of the moderation service      |
| `REVIEWS_MODERATION_KEY` | required                | API key with the scopes `check,review` |
| `REVIEWS_OWNER_PASSWORD` | required                | password for the page `/owner`         |

The password goes with every request to `/owner`, so outside of localhost the site needs HTTPS. Photos are published as they are, together with their EXIF data.

#### Demonstration

The steps take about two minutes, and the limit in step 4 up to two more. Before them, start the platform with a `MODERATION_API_KEY` that has the scope `admin`, and sign in as an administrator.

1. On the page `/admin/clients` add the client "Кав'ярня" with 60 requests per minute. Issue it a key with the scopes `check` and `review` and start the site with it. Issue a second key with the scope `configure`: the page `/moderation/rules` changes only the rules of the platform, so the rules of the coffee shop are set with this key.
2. Add a stop word for the coffee shop, then send the review "Просто жах": it is rejected. The same text as a comment in lumen-stream is not touched by this rule.

   ```bash
   read -rs CONFIGURE_KEY
   curl -H "Authorization: Bearer $CONFIGURE_KEY" -H 'Content-Type: application/json' \
     http://localhost:8090/v1/rules \
     -d '{"kind":"stop_word","value":"жах","action":"reject","isEnabled":true}'
   ```

3. For a review that waits, add one more rule in the same way, with the value `холодна` and the action `review`, and send "Кава холодна". It is on the page `/owner` and not on the page `/moderation` of the platform; the waiting content of the platform is not on `/owner`. Approve or reject it: the page of the review shows the result.
4. Lower the limit of the client to 5 requests per minute, wait a minute and send six reviews. The last one waits and is published by itself within a minute. All requests of the client count, also opening `/owner` and the reading of waiting checks every 30 seconds, so decide on all waiting reviews before this step.
5. Set the limit back to 60, revoke the first key and send one more review. The site works and the review waits. After a start with a new key it is published.

## License

lumen-stream is free software, licensed under the [GNU Affero General Public License v3.0](LICENSE).

If you run a modified version of lumen-stream as a network service, the AGPL requires you to offer its users the corresponding source code (section 13). Third-party models and datasets used by the moderation service keep their own licenses.

Copyright © 2026 VasyliskG
