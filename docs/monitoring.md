# Monitoring

One page shows whether everything works at home and on the VPS, what happens now, what broke and why. The manifests are in `infra/monitoring`, the half on the VPS belongs to the command [`lumen-edge`](edge.md).

## What runs

| Part | Where | What it does |
| --- | --- | --- |
| VictoriaMetrics | home | asks all services for their numbers every 15 seconds, keeps them for 30 days |
| VictoriaLogs | home | keeps the logs of both servers for 14 days, at most 5 GB |
| Grafana | home | the panels and the messages |
| vlagent | both | collects the logs, and keeps them on its disk while the connection is broken |
| node_exporter | both | processor, memory, disk, network |
| kube-state-metrics | home | the state of the pods |
| `log-door` (nginx) | home | the only thing that the VPS reaches: it adds lines to the log and cannot read |

Images are fixed by digest. The plugin of Grafana for VictoriaLogs is downloaded once, and its checksum is in the repository.

Everything at home is in the namespace `monitoring`. Its pods have a lower priority than the platform, so when memory ends, they go first. The platform keeps its strict rules: the pod that reads the logs of the node and node_exporter are not in `lumen`.

## Installation

The platform works already ([kubernetes.md](kubernetes.md)). On the home server:

```bash
make monitoring ADDRESS=https://video.example.com
sudo KUBECTL="k3s kubectl" infra/monitoring/lumen-monitor password
```

The address is stored only in the cluster; without the VPS leave it out. The panels are on `http://<home server>:3300`, the user is `admin`. The same command updates everything and keeps the password and the data.

On the VPS, with the new `infra/edge`:

```bash
sudo infra/edge/lumen-edge install
sudo lumen-edge tunnel <public key of home> <static IP>
sudo lumen-edge monitoring on
```

`tunnel` prints the file for home again, because the rules in it are new. Replace `/etc/wireguard/lumen-edge.conf` at home with it and run `sudo systemctl restart wg-quick@lumen-edge`. Until then the VPS cannot send its log, and home cannot take its numbers.

The time of the last copy comes from `lumen-backup`, so repeat its installation too: `sudo infra/k8s/lumen-backup install`.

To remove: `sudo KUBECTL="k3s kubectl" infra/monitoring/lumen-monitor uninstall` at home, with all numbers and logs, and `sudo lumen-edge monitoring off` on the VPS. The site does not notice it.

### Messages in Telegram

Without a bot everything is only on the panels. A bot needs its token and the number of the chat. At home:

```bash
sudo k3s kubectl -n monitoring create secret generic telegram --from-literal=token=<token> --from-literal=chat=<chat>
make monitoring
```

On the VPS write the same into `EDGE_TELEGRAM_TOKEN` and `EDGE_TELEGRAM_CHAT` in `/etc/lumen-edge/edge.conf`. Messages have names of services and numbers, and no data of people.

### From another place

The panels are not open through the VPS, and they should stay so. Use SSH to the home server, from the home network or through a VPN of your own:

```bash
ssh -L 3300:127.0.0.1:3300 <home server>
```

Then open `http://localhost:3300`. The port 3300 must not be forwarded in the router: the page has no HTTPS.

## The panels

- **Огляд** — every service of both servers, the tunnel, the certificate, the last copy, the disks, the traffic of the VPS, the version of each server and whether its [updates](update.md) are paused or need a person.
- **Що відбувається зараз** — videos in conversion with the stage, the queues, repeats and failed tasks with the video and the reason.
- **Помилки** — errors of all services, the same texts together. A click opens the full log and the lines around it.
- **Сайт** — requests, times (p50, p95), slow addresses, the cache and the blocked bots.
- **Сервери** — processor, memory, disk, network, the heaviest pods, the models of moderation.
- **Журнал** — all lines; the search takes the number of a request or of a video, or the text of an error, and shows the lines around it.

They are files in `infra/monitoring/base/grafana/dashboards`, and changes in the browser are not saved.

**The number of a request.** The gateway gives one to every request (32 characters). nginx, the API, the events for the worker and the moderation service pass it on and write it into every line, so one search shows the whole way. Viewers cannot choose it. In answers it is the header `X-Request-Id`.

**What is not in the logs.** Passwords, tokens, emails, texts of comments, searches and signed links. Addresses of viewers lose their last part: `203.0.113.0`. So a blocked bot is a network on the panel, not one computer.

## Messages

| Message | When | Who sends it |
| --- | --- | --- |
| The site does not answer | 1 minute | home |
| A service does not work or restarts | 2 minutes | home |
| The VPS does not answer | 2 minutes | home |
| Home does not answer | 1 minute | VPS |
| A disk is over 85 % | 5 minutes | home |
| A queue grows | 15 minutes | home |
| No copy of the databases | 26 hours | home |
| The certificate ends | less than 10 days | VPS |
| Traffic | 80 % of a limit | VPS |
| Many answers 5xx | 2 minutes | home |

One failure gives one message and one more when it is over. While the site is down, and 6 minutes after it, smaller messages that follow from it wait. What the VPS reports itself is only red on the panels.

If the electricity or the internet at home is off, the VPS reports it. If the VPS is off, home does. When both are off, nobody does.

## Who reaches what

- The panels: the home network, with the password. Not the VPS, not the pods.
- The numbers of a service are on their own port 9091. Only VictoriaMetrics reaches it.
- The numbers of the VPS are on its address in the tunnel, and home begins the connection.
- The VPS reaches the site and the port 30090, where it can add to the log: at most 2 MB in one request and 5 requests a second. A broken VPS can fill the log with lies, which are marked `server=vps`, but reads nothing.

When the disk is full, old logs go first: VictoriaLogs stays below 5 GB. VictoriaMetrics has no such limit. It stops writing when less than 2 GB of the disk are left, and its size follows from the number of series, which is limited.

## Measurements

In the test cluster with a VPS in a container, on one computer with 10 threads, 1 January 2027. The seconds depend on the moment of a failure: the numbers come every 15 seconds and the rules are checked every 30.

| Failure | On the panel | The message | The message about the end, after the repair |
| --- | --- | --- | --- |
| Worker | 18 s, red on "Огляд" | 177 s | 60 s |
| Moderation | 6 s, red on "Огляд" | 165 s | 60 s |
| Database | 16 s, the site is red, 5xx on "Помилки" | 136 s | 60 s |
| One video | 5 s, the video with the reason on "Що відбувається зараз" | none, this is not a failure of the site | |
| Tunnel | 21 s, red on "Огляд" | 76 s, from the VPS | 9 s, from the VPS |

After every failure there was one message and one about the end. The log of the VPS from the time without the tunnel came later by itself.

| Memory | Used, at most | Limit |
| --- | --- | --- |
| Home, all together | 676 MB | 1372 MiB (1.44 GB), and a quota of 1430 MiB for the namespace |
| of it Grafana | 454 MB | 520 MiB |
| VPS: node_exporter, vlagent, the program that sends the journal | 33 MB | 40 + 72 + 30 MiB = 149 MB |

These are the first hours with little data. With a month of numbers VictoriaMetrics and VictoriaLogs will take more, up to the limits: look at "Пам'ять моніторингу" on the panel "Сервери".

The site at 100 requests a second (pages and the API, 40 seconds, two runs), without an error:

| | p50 | p95 | p99 |
| --- | --- | --- | --- |
| Before the monitoring | 0.8 and 1.1 ms | 2.2 and 2.8 ms | 3.2 and 4.2 ms |
| With it | 0.6 and 0.6 ms | 1.7 and 1.6 ms | 2.3 and 2.2 ms |

With the monitoring the site was not slower. The runs were at different times, and the difference between them is ordinary for this computer.

## How it is checked

`make monitoring-test` makes a cluster and a VPS in a container with the real `lumen-edge`, and CI repeats it when something of this changes, and every night ([docs/ci.md](ci.md)):

- `install.sh`: install, update, remove; the platform does not change;
- `access.sh`: everything from "Who reaches what", also from the VPS;
- `request.sh`: one request in the logs of the gateway, the web server, the API, the worker and moderation;
- `private.sh`: an email, a password, a comment, a search, a session and a signed link are not in the logs;
- `panels.sh`: every query of every panel returns data;
- `failures.sh`: failures, the time until they are seen, one message and one about the end.

## What is missing

- The logs of k3s itself and of the service `lumen-backup` stay in the journal of the home server: `journalctl -u k3s`, `journalctl -u lumen-backup`.
- There is no tracing: the number of a request finds the lines, but does not draw a picture of them.
