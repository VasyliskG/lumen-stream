# The gateway on a VPS: limits and protection

The gateway of [infra/edge](../infra/edge/README.md) stands on Amazon Lightsail: 2 GB of memory, 60 GB of disk, 3 TB of traffic a month. The port is fast enough to spend this in an hour and a half, and every GB above it costs money. So the limit of volume is the main protection, and the rest makes it hard to reach.

One command, `lumen-edge`, installs and runs everything: the limits, HTTPS and the tunnel to the home server.

## Installation

Before it, in the console of Lightsail:

1. Attach a static IP: without one the address changes after the server is turned off.
2. **Networking → IPv4 firewall** and, separately, **IPv6 firewall**. Delete all rules and add these to both. This firewall stands in front of the server, so nothing on the server can go around it.

   | Application | Protocol | Port |
   | --- | --- | --- |
   | SSH | TCP | 22 |
   | HTTP | TCP | 80 |
   | HTTPS | TCP | 443 |
   | Custom (HTTP/3) | UDP | 443 |
   | Custom (WireGuard) | UDP | 51820 |

Then on the server, with the folder `infra/edge` of this repository:

```bash
sudo EDGE_SERVER_SINCE=2027-02-10 infra/edge/lumen-edge install
```

This already protects the server, a domain is not needed for it. The site starts in [the next part](#connecting-home).

`EDGE_SERVER_SINCE` is the day when the server was created: the traffic of the first month is probably given only for the days that are left. If something was already spent, copy it from the console: `sudo lumen-edge set-usage <GB today> <GB this month>`.

Keep the open SSH session, check that a new one connects, and only then close the old one. The command can be repeated: it updates the programs and keeps the settings and the counter. `sudo lumen-edge uninstall` removes everything except them.

## Connecting home

The home server has no public IPv4 address, so it begins the connection itself, and nothing has to be opened in its router. IPv6 is not used. The names and addresses below are examples: do not write the real ones into the repository.

1. **DNS.** An `A` record of the domain with the static IP of the VPS, no `AAAA` record. Delete the records that the registrar has made. Check: `dig +short video.example.com`.

2. **A key at home.** The private key never leaves the home server:

   ```bash
   sudo apt install wireguard-tools nftables
   sudo sh -c 'umask 077; wg genkey >/etc/wireguard/lumen-edge.key; wg pubkey </etc/wireguard/lumen-edge.key'
   ```

3. **The tunnel.** On the VPS, with the public key from the last step and the static IP:

   ```bash
   sudo lumen-edge tunnel <public key of home> <static IP>
   ```

   It prints a file. Save it at home as `/etc/wireguard/lumen-edge.conf` and start it:

   ```bash
   sudo systemctl enable --now wg-quick@lumen-edge
   ping -c 3 10.8.0.1
   ```

4. **The site at home.** k3s has to answer on the address of the tunnel: copy `infra/k8s/home/k3s.yaml` to `/etc/rancher/k3s/config.yaml` and run `sudo systemctl restart k3s`. Then the address of the site, the number of proxies (nginx and the gateway) and a new key:

   ```bash
   k() { sudo k3s kubectl -n lumen "$@"; }
   k create configmap site --from-literal=S3_PUBLIC_URL=https://video.example.com --from-literal=API_TRUSTED_PROXIES=2
   openssl rand -hex 32   # EDGE_KEY, the same here and on the VPS
   k create secret generic edge --from-literal=EDGE_KEY=<the key>
   make k8s-deploy
   k rollout restart deployment/api deployment/moderation
   ```

   In Docker Compose the same settings are `PUBLIC_URL`, `API_TRUSTED_PROXIES` and `EDGE_KEY` in `.env`.

5. **The gateway.** On the VPS write `EDGE_HOSTS=video.example.com`, `HOME_UPSTREAM=10.8.0.2:30080` and `EDGE_KEY` into `/etc/lumen-edge/edge.conf`, then `sudo lumen-edge apply`. It also asks for the certificate. For a rehearsal set `EDGE_ACME_URL` to the staging address from the comments first: Let's Encrypt gives only five equal certificates a week.

6. **Check.**

   | What | How | Expected |
   | --- | --- | --- |
   | Certificate | `sudo lumen-edge usage` | `Certificate: 89 days` |
   | Closed mode | open the site from a phone without Wi-Fi | HTTPS and a question about the code |
   | Uploads and links | sign in, upload a short video, watch it | it plays, the address of files is `https://` |
   | Viewers do not share a limit | `k logs deployment/web --tail=5` after opening the site | a line begins with the network of the phone, for example `203.0.113.0`, not with `10.8.0.1` |
   | Home is closed | on the VPS: `for p in 22 3300 6443 10250 30080; do timeout 2 bash -c "</dev/tcp/10.8.0.2/$p" 2>/dev/null && echo $p; done` | only `30080` |
   | Recovery | restart both servers, one after another | the site is back within three minutes |

### The way back

- **Only for a while:** `sudo systemctl stop wg-quick@lumen-edge` at home. Viewers see a page that the server is not available.
- **For good:** at home `sudo systemctl disable --now wg-quick@lumen-edge`, `k delete configmap site`, `k delete secret edge` and `k rollout restart deployment/api deployment/moderation`; the site is again on `http://localhost:30080`. On the VPS `sudo lumen-edge uninstall`.
- Browsers remember for a year that the domain has HTTPS. Another server with this domain needs a certificate too.

## HTTPS

- The certificate is from Let's Encrypt. It checks the name through port 80, so the VPS has no key of the DNS. This address works in the closed mode too.
- A timer looks at it every hour, and a new certificate comes when less than 30 days are left. nginx takes it without closing connections. Below 10 days there is one warning, and one more message when a new one has come. After the limit of a month port 80 is closed, so a new certificate waits for the next month.
- Until the first certificate comes, the gateway uses a temporary one, and browsers show a warning.
- HTTP leads to HTTPS. TLS 1.2 and 1.3, HTTP/2 and HTTP/3; the limits below count requests, so they are the same for all of them.
- `sudo lumen-edge certificate` asks at once, `journalctl -u lumen-edge-certificate` shows why it did not work.

## The tunnel

- **What the VPS can reach.** Only `10.8.0.2:<port of the site>`, the port 30090, where it adds its log to the [monitoring](monitoring.md), and ping. In the other direction home takes the numbers of the VPS from `10.8.0.1:9100`. Rules of nftables in the printed file drop everything else before k3s changes addresses of packets: SSH, k3s, other services, the home network. They stand at home, so a broken VPS cannot remove them. They start before the tunnel, and without them it does not start.
- **`nft flush ruleset` at home removes them,** and so does a restart of `nftables.service`. Run `sudo systemctl restart wg-quick@lumen-edge` after it.
- **Recovery.** Home sends a packet every 25 seconds, so a new address of home is known within that time. After a restart of the VPS home begins a new session within two and a half minutes: WireGuard keeps the old one for two.
- **The size of a packet (MTU) is 1420.** WireGuard adds 60 bytes over IPv4, so the way needs 1480. An ordinary connection has 1500, and PPPoE, which many providers use, 1492. It must be written down: Lightsail has 9001 on its own network card, and `wg-quick` would take that. To check the way from home: `ping -M do -s 1452 <static IP>` is a packet of 1480 bytes. If it does not pass, find the largest that does, set `EDGE_TUNNEL_MTU` to that size plus 28 minus 60, repeat `lumen-edge tunnel` and replace the file at home.
- **Home does not answer:** a page about it comes within 5 seconds and tries again every 30, programs get 503 with JSON. Requests of the API that were sent in the first half a minute after a break can wait for a minute. Segments from the cache still work.

## Every day

```bash
sudo lumen-edge open 2027-06-15 20:00   # everyone may come in until then, the time of Kyiv
sudo lumen-edge close                   # at once
sudo lumen-edge usage                   # the day, the month, a forecast
sudo grep EDGE_ACCESS_CODE /etc/lumen-edge/edge.conf
journalctl -u lumen-edge                # warnings; journalctl CONTAINER_NAME=lumen-edge shows requests
```

For the day of the defense: look at `usage` the day before, `open` until the evening, watch one video from a phone, and after it check `usage` again. The site closes by itself.

All settings are in `/etc/lumen-edge/edge.conf`. Limits of traffic change within ten seconds, the rest after `sudo lumen-edge apply`. With `EDGE_NOTIFY_URL` warnings also come to a phone, for example through a secret topic of ntfy.sh, and with `EDGE_TELEGRAM_TOKEN` and `EDGE_TELEGRAM_CHAT` from a bot of Telegram. When home is silent for a minute, there is a warning too.

To see the log and the numbers of this server at home: `sudo lumen-edge monitoring on`, more in [monitoring.md](monitoring.md).

`sudo lumen-edge check` tells whether the firewall, the counter and the gateway work and the site answers. New versions of the gateway install themselves with [`lumen-update`](update.md), and it asks the same.

## Closed mode

The site is closed unless it was opened. Then the gateway asks for a code and answers everything itself: pages, the API, thumbnails, segments, uploads. No request goes home. The right code gives a signed cookie for 30 days; a new code in the settings ends all cookies. Ten wrong codes from one address stop it for ten minutes.

The mobile application does not work in the closed mode: it has no place for the code. Open the site to use it. Thumbnails on an own domain do not work either, because the cookie belongs to the main one.

## Limits of traffic

A service reads the counters of the network card every 10 seconds. It adds both directions, together with the tunnel, and keeps the sum on the disk. The month and the day begin at 00:00 UTC.

| Limit | Default | What happens |
| --- | --- | --- |
| Speed | 200 Mbit/s for everything the server sends | SSH and the tunnel go first |
| Day | 80 GB | segments and uploads get 503 with `Retry-After`, pages show a notice, the speed falls to 10 Mbit/s |
| Month | 2500 GB | the firewall closes 80 and 443, SSH and WireGuard stay |
| Last one | 2800 GB | the server turns itself off; only the console of Lightsail starts it |

- Warnings come at 50, 80 and 100 %.
- After a start by hand above the last limit there are 30 minutes to change it.
- **Without the counter there are no videos.** Every look at it gives the gateway a permission for 45 seconds. If the service stops, the disk is full, or the file or a setting is broken, nobody renews it. The ports of the site also open only for an hour at a time. A lost counter does not become zero: `set-usage` has to be called.

### The most that an attacker can spend in a day

| Part | GB |
| --- | --- |
| Until the limit of the day, both directions | 80 |
| Between two looks at the counter, 200 Mbit/s both ways for 10 seconds | 0.5 |
| Pages and the API for the rest of the day at 10 Mbit/s, from the server | 108 |
| The same answers on their way from home | 108 |
| **Together** | **about 300** |

So a constant attack needs more than 8 days to close the site for the rest of the month, and it costs nothing above the plan: 2500 GB is less than 3000. The number of addresses does not matter. The first limit can be reached within an hour, and then there are no videos until the next day; the closed mode protects from this.

This does not cover a flood of incoming packets: it reaches the network card before any program, and only the provider can stop it. Lightsail counts incoming traffic but takes money only for outgoing.

## Limits for one address

An address is one of IPv4 or a /64 of IPv6. There is room for 30 viewers behind one.

| What | In a second | At once | Open together |
| --- | --- | --- | --- |
| Pages, thumbnails, the API, each | 50 | 1500 | 1500 requests in all |
| Sign-in and sign-up | 2 | 60 | |
| Segments | 10 | 300 | 100, each at most 16 Mbit/s |
| Uploads | 10 in a minute | 10 | 3 |
| Connections, TCP and HTTP/3 | | | 500, by the firewall |

- 300 refusals in ten minutes block the address for an hour. An address of a scanner, such as `/wp-login.php`, counts as 30. The gateway keeps the list in its own memory: fail2ban would take tens of megabytes more and does not know that a /64 is one person. `sudo lumen-edge unblock` empties the list.
- A request by the IP address or with a foreign name is closed without an answer.
- An upload needs all parameters of a signature and a time that has not passed. Only the storage can check the signature itself.
- `robots.txt` and `X-Robots-Tag` forbid search engines everything.

## The server

- Firewall (nftables): the same ports as above, for IPv4 and IPv6. HTTP/3 has the same limit of connections as TCP. The container uses the network of the server and publishes no ports, so the rules of Docker do not go around it.
- SSH only with a key and never as root. The installation stops if no user has a key.
- Security updates install themselves, a restart that they need comes at 03:00 UTC. The image of nginx is updated with `sudo lumen-edge update`.
- Videos take at most 33 GB of the disk. The log takes at most 1 GB, and lines with addresses of viewers are deleted within 7 days.

At 181 Mbit/s from the cache nginx took less than 1 % of a core of a Core Ultra 7 255H and 43 MB of memory, without HTTPS. The processor of the plan is slower and works at full speed only for a short time, so measure again on the server: `docker stats lumen-edge`.

## How it is checked

`make edge-test` runs in CI and needs only Docker:

- `guard.test.ts`: closed mode, limits for an address, 30 viewers next to a program that takes everything;
- `log.test.ts`: what nginx writes about a viewer, one number of a request on both servers;
- `limits.test.ts`: the real counter, firewall and speed limit in a container, a new day and a new month;
- `https.test.ts`: a certificate from Pebble, a small copy of Let's Encrypt, its change during a download, and the same rules for HTTP/1.1, HTTP/2 and HTTP/3;
- `tunnel.test.ts`: the tunnel between two containers with the printed settings, a broken VPS, a new address and restarts. It takes three minutes, because it waits for WireGuard;
- `infra/update/test/vps.sh`, not a part of this command: new versions of the gateway and the way back;
- `install.test.ts`: the installation, a second one and the way back in a clean Debian. Docker and systemd are replaced there, so the first start on the server is a check of its own.

