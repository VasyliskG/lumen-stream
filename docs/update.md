# Updates of both servers

A pull request is merged into `main`, CI is green, and some minutes later the new version works at home and on the VPS. If it does not work, the server returns to the version before. One command does it on both servers, `lumen-update` from `infra/update`, with a timer of systemd every five minutes.

**The server takes the version itself, GitHub does not connect to it.** So there are no keys of the servers in GitHub and no runner of GitHub at home: the repository is public, and a pull request of a stranger could run its code there. Argo CD and Flux would do the same work, but they need more memory.

## Installation

At home, when the platform and [`lumen-backup`](kubernetes.md#copies-of-the-databases) already work with a version from `main`:

```bash
git pull
sudo infra/k8s/lumen-backup install
sudo infra/update/lumen-update install home
```

On the VPS, after home and with the same version of this repository:

```bash
git clone https://github.com/VasyliskG/lumen-stream.git && cd lumen-stream
sudo infra/edge/lumen-edge install
sudo infra/update/lumen-update install vps
```

The command finds out which version works now: the site at home names it, and the gateway is compared with the history of `main`. Then it has its own copy of the repository in `/var/lib/lumen-update`, which only root can change. Your working folder is not used any more. The installation can be repeated.

Messages come from the bot of the [monitoring](monitoring.md#messages-in-telegram), if there is one. The versions, the time and a pause are on the panel "Огляд" after `make monitoring`; the numbers of the VPS need `lumen-edge monitoring on`.

Before you leave it alone, read [Who can change the servers](#who-can-change-the-servers).

## Commands

| Command | What it does |
| --- | --- |
| `sudo lumen-update status` | what is installed, what waits and why, which versions were bad |
| `sudo lumen-update now` | looks at once, and installs also when the site is down already |
| `sudo lumen-update pause [REASON]` | installs nothing until `resume`, also after a restart; for measurements and the defense |
| `sudo lumen-update resume` | |
| `sudo lumen-update back` | returns to the version before; the one that was left is not installed again |
| `sudo lumen-update continue` | the steps that it waits for are done |
| `sudo lumen-update uninstall` | removes the command, the site stays as it is |

The journal: `journalctl -u lumen-update`.

## When

- The last commit of `main` for which the workflow `ci.yml` has ended well after a push. Other workflows, branches and pull requests do not count. After several merges only the last green one is installed.
- GitHub and GHCR are asked without a key, 12 times an hour of the 60 that are allowed. Without an answer the command waits quietly.
- Only what has changed is installed. Documents, tests and `experiments/` start nothing again.
- While the site is down, the timer installs nothing, otherwise a good version would be called bad. `now` does.
- If the history of `main` was rewritten and the installed commit is not in it, everything stops until `continue`.

## At home

1. The manifests of the version are saved, the hashes of its images are written next to them, and the images are downloaded. The site does not notice it.
2. `lumen-backup now`. Without a good copy of the databases there is no update. A copy stays for a week.
3. `infra/k8s/deploy.sh`, then the monitoring and `lumen-backup`, if they have changed.
4. The check: all services are ready, and for three minutes the page and the list of videos open, a test account signs in, nothing restarts, and not more than 5 % of the answers are errors of the server.
5. This version and two before it stay on the disk, older images are deleted.

If step 3 or 4 fails, the manifests and the images of the version before are installed the same way. Migrations are not rolled back: they only add, so the old version works with the new database, see [kubernetes.md](kubernetes.md#update-and-return). A bad version is never installed again, the next commit is.

The test account is `lumen-update-...@example.com`, an ordinary one without rights. Its password is in `/var/lib/lumen-update/account`. If the site sends letters, one or two go to this address and come back.

**Do not mix it with updates by hand.** `make k8s-deploy` installs the hashes from `home/kustomization.yaml`, which nobody changes any more. Before it run `lumen-update pause` and `pin-images.sh`.

## On the VPS

- Only a change of `infra/edge/` starts an update, and **home is first**. The new gateway may need something from the new site. The old gateway works with the new site anyway, because it does so during every update. The VPS asks the site for its version and waits while anything of the platform is missing there. So it also waits when home is paused or has returned.
- `lumen-edge upgrade` replaces the programs, the rules for traffic and the gateway. nginx checks the new settings before the old gateway stops.
- The settings, the counter, the certificate, the keys and the closed or open mode stay. Packages, SSH, the journal and the tunnel are not touched: a mistake there would lock you out. A version that changes them needs `lumen-edge install` and a step by hand.
- The check: the firewall, the counter of the last 45 seconds, open ports, the gateway and the site behind it, for three minutes. If home goes away in this time, the gateway is not blamed.
- If the way back fails too, the ports 80 and 443 are closed and a message comes. SSH and the tunnel stay.

An open video stops for a moment when the gateway is replaced, and the player asks again.

## Steps by hand

A version that needs a new secret, a new model or a new file of the tunnel says so itself. Its author increases the number in `infra/update/manual` and writes the steps with the servers that need them: `## 3 home`. CI checks that the steps are there. The server stops before this version, sends a message, shows the steps in `status` and waits for `continue`. If a newer version has one more step, it stops again.

Images from a place that the installed version does not use need `continue` too.

## Interruptions

After a power cut the update goes on by itself with the next look. If it is interrupted for the second time, the server returns to the version before: the version itself may be the reason.

The command also updates itself, as the last step and only from a version that works. A new one that does not start is not installed, and a message comes.

Removed objects are not deleted from the cluster: `kubectl apply` only adds and changes. A version that removes a service needs a step by hand.

## Who can change the servers

The servers run the code of `main` as root. So **whoever can write into `main` owns both servers**, with the databases, the keys and the home network behind them. The command accepts only green commits, but the same person can change the checks. Images from a new place and the address of the repository in `/etc/lumen-update/update.conf` protect from mistakes, not from such a person.

In GitHub, before the installation:

1. **Settings → Password and authentication:** two-factor authentication, best with a key or an application and not with SMS. Keep the recovery codes outside this computer.
2. **Repository → Settings → Rules → Rulesets**, a rule for `main` without exceptions:
   - Restrict deletions, Block force pushes;
   - Require a pull request before merging;
   - Require status checks to pass: **CI result** and the jobs of Security ([why only these](ci.md#why-main-may-skip-them)), and the branch must be up to date.
3. **Settings → Actions → General:** approval for all outside contributors, and "Read repository contents" for the token of workflows.
4. **Settings → Applications and Developer settings:** delete keys and applications that nobody uses. A token with the right to write is the same as a key of the servers.

When the account may be stolen: `sudo lumen-update pause` on both servers first, then the password and the keys.

## Measurements

In containers on one computer with 10 threads, 1 January 2027. The databases were almost empty and the images came from the same computer, so the real servers need longer for the copy and the download. The tests check for 15 seconds, here the three minutes of a real update are added.

| From the merge to the new version | Time |
| --- | --- |
| CI of `main` | about 24 minutes, two last runs |
| until the timer looks | at most 5.5 minutes |
| home: the copy, the new version and its check | 12 s and 3 minutes |
| VPS, after home and its next look: the gateway and its check | 2 s and 3 minutes |
| **Home, together** | **27 to 33 minutes, 24 of them are CI** |

| What | Result |
| --- | --- |
| The site at home during an update, asked 5 times a second | no break: at most 0.2 s between two answers |
| The gateway during its update | at most 1.2 s without an answer |
| A version that does not start | the old one works all the time; the return ends after 97 s, 45 of them are the time to wait, 300 s on a real server |
| A version that answers with 500 | the old one is back and checked after 63 s, 30 of them are the check; until it is back, viewers see the errors |
| A failed migration | the old one works all the time, the return ends after 41 s |
| A video in conversion | is converted again and published |

## How it is checked

`make update-test`, and CI repeats it when the files of the updates, the cluster or the start of the services change, and every night ([docs/ci.md](ci.md)). Nothing in it touches the real servers:

- `infra/update/test/home.sh`: a cluster of its own, a small GitHub with a registry, and the command in a container with systemd. An ordinary update during a conversion, a version that does not start, one that answers with 500, a failed migration, a failed copy, a power cut of the server and the cluster, a red CI, a pause, steps by hand, a rewritten history, a broken `lumen-update`;
- `infra/update/test/vps.sh`: the same for the gateway, with the real firewall, counter and tunnel settings, and a way back that fails.
