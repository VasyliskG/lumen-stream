# The gateway on a VPS: limits and protection

The gateway of [infra/edge](../infra/edge/README.md) stands on Amazon Lightsail: 2 GB of memory, 60 GB of disk, 3 TB of traffic a month. The port is fast enough to spend this in an hour and a half, and every GB above it costs money. So the limit of volume is the main protection, and the rest makes it hard to reach.

One command, `lumen-edge`, installs and runs everything. The domain, HTTPS and the tunnel come with DYP-64.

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
sudo EDGE_HOSTS=video.example.com HOME_UPSTREAM=10.8.0.2:30080 EDGE_KEY=<the key of the API> \
  EDGE_SERVER_SINCE=2027-02-10 infra/edge/lumen-edge install
```

`EDGE_SERVER_SINCE` is the day when the server was created: the traffic of the first month is probably given only for the days that are left. If something was already spent, copy it from the console: `sudo lumen-edge set-usage <GB today> <GB this month>`.

Keep the open SSH session, check that a new one connects, and only then close the old one. The command can be repeated: it updates the programs and keeps the settings and the counter. `sudo lumen-edge uninstall` removes everything except them.

## Every day

```bash
sudo lumen-edge open 2027-06-15 20:00   # everyone may come in until then, the time of Kyiv
sudo lumen-edge close                   # at once
sudo lumen-edge usage                   # the day, the month, a forecast
sudo grep EDGE_ACCESS_CODE /etc/lumen-edge/edge.conf
journalctl -u lumen-edge                # warnings; journalctl CONTAINER_NAME=lumen-edge shows requests
```

For the day of the defense: look at `usage` the day before, `open` until the evening, watch one video from a phone, and after it check `usage` again. The site closes by itself.

All settings are in `/etc/lumen-edge/edge.conf`. Limits of traffic change within ten seconds, the rest after `sudo lumen-edge apply`. With `EDGE_NOTIFY_URL` warnings also come to a phone, for example through a secret topic of ntfy.sh.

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
| TCP connections | | | 500, by the firewall |

- 300 refusals in ten minutes block the address for an hour. An address of a scanner, such as `/wp-login.php`, counts as 30. The gateway keeps the list in its own memory: fail2ban would take tens of megabytes more and does not know that a /64 is one person. `sudo lumen-edge unblock` empties the list.
- A request by the IP address or with a foreign name is closed without an answer.
- An upload needs all parameters of a signature and a time that has not passed. Only the storage can check the signature itself.
- `robots.txt` and `X-Robots-Tag` forbid search engines everything.

## The server

- Firewall (nftables): the same ports as above, for IPv4 and IPv6. The container uses the network of the server and publishes no ports, so the rules of Docker do not go around it.
- SSH only with a key and never as root. The installation stops if no user has a key.
- Security updates install themselves, a restart that they need comes at 03:00 UTC. The image of nginx is updated with `sudo lumen-edge update`.
- Videos take at most 33 GB of the disk. The log takes at most 1 GB, and lines with addresses of viewers are deleted within 7 days.

At 181 Mbit/s from the cache nginx took less than 1 % of a core of a Core Ultra 7 255H and 43 MB of memory, without HTTPS. The processor of the plan is slower and works at full speed only for a short time, so measure again on the server after DYP-64: `docker stats lumen-edge`.

## How it is checked

`make edge-test` runs in CI and needs only Docker:

- `guard.test.ts`: closed mode, limits for an address, 30 viewers next to a program that takes everything;
- `limits.test.ts`: the real counter, firewall and speed limit in a container, a new day and a new month;
- `install.test.ts`: the installation, a second one and the way back in a clean Debian. Docker and systemd are replaced there, so the first start on the server is a check of its own.
