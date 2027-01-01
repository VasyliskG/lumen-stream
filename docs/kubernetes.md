# Kubernetes

The platform on one node of [k3s](https://k3s.io) 1.37.4. The manifests are in `infra/k8s`, Kustomize puts them together: `base` is the platform, `home` the home server, `ci` the tests. There is no Helm: this is one system without other users.

## What runs

| Part | Kind | Copies | Update |
| --- | --- | --- | --- |
| `web` (nginx) | Deployment | 1 | the new copy first, then the old one stops |
| `api` | Deployment | 1 | the same |
| `moderation` | Deployment | 1 | the same |
| `worker` | Deployment | 2 | one by one: a third would need the memory of one more conversion |
| `postgres`, `redis`, `s3` | StatefulSet with a volume | 1 | with a short stop |
| `prepare-platform`, `prepare-moderation` | Job | once for a version | before the new copies start |

`infra/k8s/deploy.sh` applies them in this order: data, jobs, moderation, the rest. It waits for every step, and a failed job leaves the old servers working. The jobs run `api prepare` and `moderation prepare`: migrations and buckets. The servers have `PREPARE_ON_START=false` and change nothing at the start; in Docker Compose they still do it themselves.

## Installation

The server needs Linux with systemd. Memory: about 2 GB for the platform, up to 4 GB more for each of the two conversions and up to 3 GB for the models. The ports 6443, 10250 and 30080 must be free; the stack of Docker Compose uses others and may keep running. Close 6443 and 10250 to other computers with the firewall.

1. Settings and k3s, with a fixed version:

   ```bash
   sudo install -D -m 600 infra/k8s/home/k3s.yaml /etc/rancher/k3s/config.yaml
   curl -fLO https://github.com/k3s-io/k3s/releases/download/v1.37.4%2Bk3s1/k3s
   echo 'ad6b0a993104a25431e33689048daa021c446e0dbe084da22ab3efe4cea65107  k3s' | sha256sum --check
   sudo install -m 755 k3s /usr/local/bin/k3s
   curl -fL https://raw.githubusercontent.com/k3s-io/k3s/v1.37.4%2Bk3s1/install.sh |
     sudo INSTALL_K3S_SKIP_DOWNLOAD=true sh -
   ```

2. The models of moderation, prepared by `make moderation-model`:

   ```bash
   sudo mkdir -p /srv/lumen-stream && sudo cp -r moderation/models /srv/lumen-stream/
   ```

   A new version may need one more model, as the version with speech did. Repeat both commands before you deploy it, or the new copy of the service does not start and the old one goes on working.

3. The secret. PostgreSQL keeps the first password, so do not change it later only here:

   ```bash
   cp infra/k8s/home/secret.env.example infra/k8s/home/secret.env
   openssl rand -hex 24   # one for POSTGRES_PASSWORD, one more for S3_SECRET_KEY
   sudo k3s kubectl apply -f infra/k8s/base/data/namespace.yaml
   sudo k3s kubectl -n lumen create secret generic lumen --from-env-file=infra/k8s/home/secret.env
   rm infra/k8s/home/secret.env
   ```

   With the values from the example `deploy.sh` stops, and so do the servers.

4. The images and the start. The packages in GHCR must be public, otherwise the cluster needs a key for them:

   ```bash
   infra/k8s/pin-images.sh <commit of main>   # writes the hashes into home/kustomization.yaml
   make k8s-deploy
   sudo k3s kubectl -n lumen exec deployment/api -- /api grant-role me@example.com admin
   ```

The site is on `http://localhost:30080`, only on this computer. The address for the browser is `S3_PUBLIC_URL` in `home/kustomization.yaml`; the cookie of production works only with HTTPS and on localhost. With the [gateway](edge.md#connecting-home) the config map `site` replaces `S3_PUBLIC_URL` and `API_TRUSTED_PROXIES`, so the real address is not in the repository. `k3s.yaml` already lets the site answer on the address of the tunnel, `10.8.0.2`.

The first deployment also creates a client in the moderation service and puts its key into the secret `moderation-client`. Nobody sees the key.

### Letters

Without this secret the site sends no letters, nobody has to confirm an email, and a forgotten password cannot be reset. How to get the values: [README.md](../README.md#a-real-mail-service).

```bash
cat >mail.env <<'END'
SMTP_ADDR=smtp.example.com:587
SMTP_USERNAME=
SMTP_PASSWORD=
MAIL_FROM=lumen-stream <no-reply@example.com>
END
sudo k3s kubectl -n lumen create secret generic mail --from-env-file=mail.env
rm mail.env
sudo k3s kubectl -n lumen rollout restart deployment/api
```

`S3_PUBLIC_URL` must be the real address of the site, because the links in the letters lead to it. The network policy lets `api` out only to the ports 465, 587 and 2525.

The key of the [gateway](edge.md), if there is one. The API adds its signature to links:

```bash
openssl rand -hex 32   # the same value goes into EDGE_KEY on the VPS
sudo k3s kubectl -n lumen create secret generic edge --from-literal=EDGE_KEY=<the key>
```

Thumbnails on an own address need `S3_THUMBNAIL_URL` in `home/kustomization.yaml`.

## Update and return

[`lumen-update`](update.md) installs every green version of `main` by itself and returns when it does not work. By hand, for example before it is installed or when it is broken; otherwise run `sudo lumen-update pause` first:

```bash
infra/k8s/pin-images.sh <commit of main>
git commit -am "DYP-<N>: update the home server"
make k8s-deploy
```

The previous version comes back the same way: `git revert` of that commit and `make k8s-deploy`. In a hurry, `kubectl -n lumen rollout undo deployment/api deployment/web` does it in seconds, but the next `make k8s-deploy` installs the version of the file again.

Migrations are not rolled back. Old copies work with the new tables during every update and after a return, so a migration only adds. A column is removed in the version after the one that stops using it. An older version starts with a newer database without errors: its job finds nothing to do.

After a change of a secret restart the servers: `kubectl -n lumen rollout restart deployment`. Changed settings restart them by themselves.

## Copies of the databases

Once, and again after a change of `infra/k8s/lumen-backup`:

```bash
sudo infra/k8s/lumen-backup install     # the command and a timer, every night about 03:30
sudo systemctl start lumen-backup       # the first daily copy now
sudo lumen-backup status
```

A copy is a folder in `/srv/lumen-stream/backups` with a dump of each database and their SHA-256. Only root can open it: there are emails and hashes of passwords inside. It is a timer of the computer and not a CronJob, because the namespace has no pods with root, and a broken pod cannot reach the copies this way.

The newest copies of 7 days stay, and the last one of each of 4 weeks before them. A copy gets its name only after it is read to the end and has users and clients of moderation inside. Only then the old ones are deleted, so failed or empty copies never push out good ones.

| Command | What it does |
| --- | --- |
| `sudo lumen-backup now` | a copy by hand, for example before an update; it stays for a week |
| `sudo lumen-backup status` | shows the copies, an error if the last daily one is older than 26 hours |
| `sudo lumen-backup check [COPY]` | reads a whole copy again, the newest one by default |
| `sudo lumen-backup restore COPY` | returns to a copy |

[`lumen-update`](update.md) makes a copy by hand before every update of the platform.

A failed copy is repeated three times, every 10 minutes. After that `systemctl --failed` shows `lumen-backup`, the reason is in `journalctl -u lumen-backup`, and `make k8s-deploy` prints a warning. No letter is sent.

**Return.** Everything written after the copy disappears from the site, so the command asks for the name of the copy. It fills new databases while the site works, stops the servers, replaces both databases in one transaction, runs the migrations and starts the servers again. If a step before the replacement fails, the site keeps the old data. The replaced databases stay as `lumen_before_<time>` and `moderation_before_<time>`. When nobody needs them:

```bash
sudo k3s kubectl -n lumen exec postgres-0 -- psql -U lumen -d postgres -c 'DROP DATABASE lumen_before_<time>'
```

**The copies are on the same computer.** They help after a mistake or a broken database, not after the loss of the disk. Copy the folder to another disk or computer, encrypted. Keep the secrets apart, in a password manager: without `moderation-client` a new cluster gets another client without your rules, and the restored database does not know its key.

```bash
for name in lumen moderation-client mail edge; do sudo k3s kubectl -n lumen get secret $name -o yaml; done
```

### Videos

Videos and thumbnails are in the volume of `s3`, not in these copies. The databases are small and change all the time; the videos are large and only appear or disappear, so they are copied apart, to another disk:

```bash
k() { sudo k3s kubectl -n lumen "$@"; }
volume=$(k get pvc data-s3-0 -o jsonpath='{.spec.volumeName}')
folder=$(k get pv "$volume" -o jsonpath='{.spec.local.path}{.spec.hostPath.path}')
sudo rsync -a --delete "$folder/" /mnt/other-disk/lumen-s3/   # most of the time, the site works
k scale statefulset/s3 --replicas=0 && k wait pod/s3-0 --for=delete --timeout=60s
sudo rsync -a --delete "$folder/" /mnt/other-disk/lumen-s3/   # the rest, videos do not play
k scale statefulset/s3 --replicas=1
```

To return, copy the folder back in the same way while `s3` is scaled to 0. Make this copy after the one of the databases: a file without a row only takes space, a row without a file is a video that does not play.

Without a copy of the videos the accounts, comments, likes and descriptions come back, but no video plays and the thumbnails are empty. The platform cannot make them again, because the uploaded files are in the same volume: the authors have to upload them once more. The same happens to single videos that were deleted after the copy of the database.

## Demo data

[`make demo`](../README.md#demo-data) refuses to work with `APP_ENV=production`. For the real site there is an own command, and it needs a permission every time. Go and FFmpeg must be on the home server.

```bash
DEMO_ALLOW_PRODUCTION=yes infra/k8s/demo.sh add      # asks for a password, at least 20 characters
DEMO_ALLOW_PRODUCTION=yes infra/k8s/demo.sh remove
```

Here the command adds no moderator, no administrator and no moderation rules: the rules would also judge real users. So the video and the comments for the queue are left out. If the models send a video to the queue, decide about it as the moderator and run `add` again: it adds the likes and comments that are missing. The files go straight to the site on this computer, not through the gateway, and the closed mode does not stop them.

`remove` needs no password. It deletes the accounts `demo-...@example.com` with all they have made; the worker then deletes the files. What real users wrote under the demo videos disappears with the videos. Everything else stays. If a real user has answered a comment of a demo account under a real video, the account stays too, otherwise the answer would be lost; the command names it.

## Measurements

k3s 1.37.4 in k3d on one computer with 8 threads and 10 GB of memory, 27 December 2026. `make k8s-test` repeats all but the marked ones, with its own port 30081, so it can also run on the home server; its second run differed by at most 1 s and also had no errors.

| What | Result |
| --- | --- |
| New version of `api` and `web`, then back, under 50 requests/s for 50 s | 2501 requests, 0 errors, 95 % within 18 ms, the longest 55 ms |
| The new version works | after 1.7 s, back after 2.0 s |
| `api` killed (SIGKILL) | works after 3.1 s |
| `postgres` killed and its pod deleted | the site works after 2.8 s, the data is in place |
| The same during a conversion | the video is published 9.9 s after the failure |
| `worker` killed during a conversion | the worker works after 1.6 s, the video is published after 69.6 s |
| `worker` replaced during a conversion (by hand) | the attempt is given back, the video is published after 71.7 s |
| Two workers, two videos | converted at the same time |
| Open page while `api` is replaced (by hand, Chromium) | live updates are back 3 s after the stream ends |
| Return from a copy of the databases, almost empty (1 January 2027) | 13 s with the start of the servers |

A video waits about a minute after its worker is gone, because Redis gives an event to another worker only after a minute without a confirmation. The video is not lost: the state is in PostgreSQL.

A container that fails again and again waits longer before every start: a second failure of `api` within ten minutes took 14.7 s.

## Decisions

**Connections.** PostgreSQL accepts 200 here, not 100 as by default. The worst moment is an update, when the old copies still stop:

| Process | Copies at once | Pool | Together |
| --- | --- | --- | --- |
| `api` | 2 | 24 | 48 |
| `worker` | 4 | 24 | 96 |
| `moderation` | 2 | 8 | 16 |
| jobs | 2 | 2 | 4 |
| | | | **164** |

The rest is for `psql`, `pg_dump` and the 3 places that PostgreSQL keeps for the administrator.

**Address of the viewer.** `web` is a NodePort with `externalTrafficPolicy: Local`. With the default value the node writes its own address, and all viewers share one limit of requests. `security.sh` checks what nginx sees.

**Names.** nginx asks the DNS server itself and does not add the suffix of the cluster, so `web` gets `api.lumen.svc.cluster.local`.

**A stop without errors.** A pod still gets new requests for a moment after it is told to stop, so `api`, `moderation` and `web` wait 5 seconds first. nginx then has 5 minutes to finish uploads.

**Checks of life do not look at the database.** Without it the `api` answers with clear errors, and a restart would not repair it. The worker has no server, it renews a file, and `worker healthcheck` looks at its age.

**Rights.** The namespace accepts only pods of the level `restricted`: no root, no capabilities, no new rights, the default seccomp profile. The files of all containers are read-only, and no pod has a key for the API of the cluster. Network policies allow only the connections from `base/data/network.yaml`; only `api` gets out to the internet, and only to the ports of mail services. They reach a new pod a moment after its start, so the servers try to connect to the database for 15 seconds.

## What is missing

- One node: when the computer stops, so does the site.
- `postgres`, `redis` and `s3` have one copy each, and their update is a short stop.
- Pods may ask the DNS server of the cluster about names outside it. This is not a connection to the internet, but a broken worker could pass a little data in such names.
- The disk size in a claim is not a limit: the volumes are folders on the disk of the server.
- Copies of the databases stay on the same computer, and only the [monitoring](monitoring.md) notices when they fail.
