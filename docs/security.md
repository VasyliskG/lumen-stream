# Security review

The state of the platform before it is opened to the internet, by the [OWASP Top 10 (2025)](https://owasp.org/Top10/2025/). "Checked" names a test that runs in CI, unless it says "by hand".

| Risk | What is done | Where | Checked | What is missing |
| --- | --- | --- | --- | --- |
| A01 Broken access control | Every route names who may use it. The owner is a condition of the SQL query, and foreign content looks like missing content: 404. Requests from other sites are refused. No feature opens an address from a user (SSRF) | `internal/httpapi/router.go`, `queries.sql` of the modules | `access_test.go`: the routes come from the code, a route without a row fails; `TestForeignContent`; `TestCrossOriginRequestIsRejected`, `TestHeaderDoesNotOpenCrossOrigin` | Administrators have no second factor |
| A02 Misconfiguration | Production refuses the passwords from the repository. Containers: no root, no capabilities, no new rights; `api` and `moderation` cannot change their files. The web server does not reach the database, and the worker does not reach the internet. The storage opens only S3, its administration servers listen inside the container | `internal/config`, `infra/compose.yaml`, `infra/k8s` | `scripts/check-stack.sh`, `infra/k8s/test/security.sh`, step "Production does not start…" | Without `APP_ENV=production` nothing is refused. Redis has no password, the network protects it. The storage also opens the port 18333 (gRPC of S3) to containers of its networks; by its source code, it obeys only callers inside the container |
| A03 Software supply chain failures | govulncheck and Trivy on every change and once a week. Actions, tools and the storage image are pinned by hash | `.github/workflows/security.yml`, `infra/compose.yaml` | the workflow itself | Other base images are pinned by tag. Trivy reads the files of the repository, not the built images |
| A04 Cryptographic failures | Passwords: Argon2id. Session tokens and API keys: 256 random bits, only SHA-256 is stored. The cookie is `HttpOnly`, `SameSite=Lax`, and `Secure` in production. HSTS behind HTTPS | `internal/identity`, `moderation/internal/client`, `frontend/default.conf.template` | `TestRegisterLoginLogout`, `TestKeys`, step "Security headers" | HTTPS itself comes with the gateway. Files and backups are not encrypted on the disk. PostgreSQL, Redis and the storage talk without TLS inside one computer |
| A05 Injection | SQL only with parameters (sqlc). React escapes texts, there is no raw HTML. CSP allows scripts only from files of the site. FFmpeg starts without a shell | `queries.sql`, `default.conf.template`, `internal/media` | CodeQL, step "Security headers"; by hand: a comment with `<img onerror>` stays text, an inline script does not run | |
| A06 Insecure design | Limits for sign-in, sign-up, letters, links from them, change of a password, search, the catalog, likes, comments, reports, new videos. Content is hidden until it is checked. Nobody decides on their own content | `internal/ratelimit`, `internal/moderation` | `TestLoginFailures`, `TestAccountLimits`, `TestListLimits`, `TestLikeLimit`, `TestModeratorDoesNotDecideOwnContent` | Sign-up tells that an email is taken |
| A07 Authentication failures | The same answer and time for a wrong password and an unknown email. A block ends all sessions, also open streams. The address for the limits comes from the trusted proxy. Applications get [the key of the session](#sessions-of-applications). [Links from letters](#letters-and-links) confirm an email and reset a password, the user sees and ends sessions, the most used passwords are refused | `internal/identity`, `internal/httpapi/auth.go` | `TestLoginFailures`, `account_test.go`, `TestLoginDuringPasswordChange`, `TestTokenEnds`, `TestBrowserGetsNoToken`, `TestClientIP`, `TestStreamEndsWithSession`, step "A forged address…" | Without a mail server there is no confirmation of email and no reset of a password. Passwords are compared with about 3000 common ones, not with leaked ones. A session lives 30 days |
| A08 Integrity failures | The lock files of dependencies are required in CI, models and tools are compared with SHA-256. The images are built from `main` only after the tests | `go.sum`, `pnpm-lock.yaml`, `scripts/install-tools.sh` | CI | Images are not signed |
| A09 Logging and monitoring | Actions of moderators and administrators go to the audit log. Errors go to the log without details for the client. Logs of both servers have no emails, tokens, comments or full addresses; [monitoring](monitoring.md) sends messages about failures | `internal/audit`, `internal/logs`, `httpapi/json.go`, `infra/monitoring` | `TestAuditLog`, `TestModerationSettingsWithoutAuditLog`, `infra/monitoring/test/private.sh`, `tests/edge/log.test.ts` | Failed sign-ins are only ordinary lines of the request log, without the address, and give no message |
| A10 Mishandling of exceptional conditions | A panic gives a plain 500, an unknown error hides its text. While the moderation service is down, content stays hidden. A stream closes when it cannot prove the access. Without Redis every process counts sign-in and sign-up itself | `httpapi/json.go`, `internal/moderation`, `internal/ratelimit` | `TestRecovererReturns500`, `TestModerationServiceFailure`, `TestStreamEndsWithSession`, `TestSignInIsLimitedWithoutRedis` | Without Redis the other limits let everyone through, so that the site works |

## Sessions of applications

A mobile application keeps the key of its session itself, so `POST /api/v1/auth/token` returns the key in the body, and the application sends it as `Authorization: Bearer`. It is the same row in `sessions` as for a browser, not a JWT: after a sign-out or a block the next request gets 401.

- A browser never gets a key in the body. This route answers 403 to a request with `Origin` or `Sec-Fetch-Site`: browsers add them themselves, and a script cannot remove them. So a foreign script on a page cannot read a key. The check protects browsers only: any other program can leave these headers out, but it needs the password anyway.
- If a request has `Authorization`, only this header counts, even when it is wrong or has another scheme. The cookie is then neither used nor changed.
- The check of requests from other sites comes before the session, so the header does not turn it off.
- Both ways to sign in share the limits.
- Sign-out ends only the session of the request. The name of the device is kept with the session.
- Missing: the key lives 30 days and is not replaced earlier. The application must keep it in the secure storage of the phone.

What an application can open:

| Address | Form | Key |
| --- | --- | --- |
| `hls/master.m3u8` and the qualities inside it | the qualities are relative to the playlist | needed while the video is not published, for every playlist |
| Segments, previews | absolute links with a signature | not needed |
| Event streams | relative to the API | needed; the application needs a client of SSE that can send headers |

- The absolute links start with `PUBLIC_URL`, so the phone must be able to open this address; `localhost` does not work there.
- Players can send their headers with segments too, so the key also reaches the storage on the same address. SeaweedFS accepts a signed link with such a header (`TestPhonePlaysVideo`). Amazon S3 refuses a request with both, so with another storage the web server has to remove the header.

## Letters and links

- The key of a link has 256 random bits and is made when the letter is sent. The database keeps only its SHA-256, the queue only the number of the letter, and the log neither the key nor the address (`TestKeyIsNotStored`).
- The key stands after `#`, so browsers send it neither to the server nor in `Referer`. The page removes it from the address and sends it in the body of a request after a button is pressed: programs that check links in letters do not use it up.
- A link works once, also for parallel requests, and only for its purpose; it leads to the address from the settings, never from the request (`TestLinkWorksOnceInParallel`, `TestConfirmEmail`, `TestLinksExpire`).
- A request to reset a password writes the same rows for a known, an unknown and a blocked account, so the answer and its time are the same (`TestResetDoesNotTellAboutAccounts`). The limits are 3 letters an hour for an email and 20 for an address.
- A reset ends all sessions, a change of the password all but the current one. A sign-in with the old password that runs at the same moment does not survive it.
- Letters have no words of users except the name of a device that signed in with the right password.
- Missing: an application is known only by the name of its device, so a thief with the password and the same name causes no letter. If the server stops between the answer of the mail server and the note about it, a letter can come twice.

## Uploads and FFmpeg

- The link to upload fixes the object, the type and the exact size. By hand: another size, another type, another object and reading with the same link give 403.
- A file cannot make FFmpeg open other files or addresses: the list of formats has no playlists. FFmpeg gets no environment variables of the server.
- The length in the header can lie. The conversion used to believe it, so a file of "two seconds" could hold hours of video. Now it stops at the declared length (`TestConvertStopsAtDeclaredLength`).
- By hand: 90 broken copies of an MP4 (cut or with changed bytes) gave an ordinary error or a video, none crashed or hung FFmpeg. The largest accepted picture, 7680x7680, took 2.6 GB, the limit of the container is 4 GB.
- Authors take turns: the next video belongs to the author who waits longest and has no conversion now (`TestAuthorsTakeTurns`, `TestBusyAuthorWaits`). The time for a conversion depends on the length of the video: 10 minutes and 8 times the length, so 18 minutes for a video of one minute. The limit is 20 new videos a day.
- Missing: one worker converts one video at a time, so a heavy video of 15 minutes can still hold up the others for two hours. A second worker solves this. An author who deletes a video after its conversion gets the next turn earlier.

## Links to the storage

- The buckets are closed without a signature. Links to upload and to frames for moderators work for one hour, to thumbnails for one to two hours, to segments for two to two and a half.
- For half an hour (thumbnails: an hour) all who may watch get the same link, so that caches work. A link works for everyone who has it until it expires, also after the video is hidden. The API checks the access to every new playlist.
- The [gateway](../infra/edge/README.md) keeps files on its disk and checks its own signature before it looks there (`tests/edge/edge.test.ts`). It has only the key for these signatures and no keys of the storage. Its log has no links.
- On the VPS it also closes the site with a code and limits traffic and requests: [edge.md](edge.md).
- A hidden or deleted video stays on the disk of the gateway for up to a day, but nobody gets a new link to it. The browser of a viewer keeps what it has loaded until the link expires.
- Until its link expires, an author can upload the source again after the conversion. Nobody sees that file, but it stays in the storage until the video is deleted.
- Files open with `Content-Security-Policy: sandbox` and `nosniff`, so an uploaded file does not run as a page of the site.

## Compression

Only the files of the build are compressed, ahead of time; answers of the API, playlists with signed links and event streams are not, because the size of a compressed answer with a secret next to a text of a user can give the secret away (BREACH).

## Keys of the moderation service

- A key has only the scopes it needs, is shown once and stops working at once after it is revoked. Every client has its own limit and sees only its own checks.
- Missing: keys do not expire. Requests with a wrong key are not limited, but a key cannot be guessed. The platform has one key with all scopes, and both `api` and `worker` hold it.

## Texts of users

Lengths are checked on the server, and one-line fields may not have control characters (`internal/validation`), unknown JSON fields are refused, a request body is at most 1 MB. Links in texts are not made clickable.
