# What CI checks and when

`.github/workflows/ci.yml` runs the checks, and `scripts/ci/checks.py` is the list of them: what each one runs, which files it depends on, what it needs. `scripts/ci/plan.py` chooses from this list.

| When | What runs |
| --- | --- |
| Pull request | the checks whose files have changed, and always the short one of contracts, migrations and configs |
| Push to `main`, a pull request has passed with exactly the same files | nothing again, only the images are built and pushed |
| Push to `main`, anything else | all checks, then the images |
| 01:23 UTC every day, if `main` has commits that did not pass a full run | all checks |
| By hand | all checks |

`security.yml` looks for secrets, vulnerable dependencies and dangerous code in every pull request and every push, whatever they change. `mobile.yml` checks the application for Android when its files change.

To run everything for a branch: **Actions → CI → Run workflow**, or

```bash
gh workflow run ci.yml --ref <branch>
```

To see what a change starts:

```bash
python3 scripts/ci/checks.py $(git diff --name-only origin/main)
```

When the run at night fails, GitHub sends an email to the person who was the last to change its `schedule` (Settings → Notifications → Actions). It does not stop the servers: they look only at pushes.

## How the checks are chosen

- **Which changes.** The plan compares the pull request with the last commit of `main` that has a green CI, not with its base. While `main` is red or still runs, its changes are checked in the pull request too, so a small change cannot make a broken `main` green.
- **A red `main` means everything.** When the last finished run on `main` has failed, also the one at night, every pull request runs all checks until `main` is green again. If it was only the network, **Re-run failed jobs** of that run is enough.
- **Doubt means everything.** A file that no check names, a change of CI itself, no green commit, no answer from GitHub: all checks run.
- **The platform in a cluster.** The tests of Kubernetes, the monitoring and the updates depend on how the services start, on their settings, migrations, logs and numbers, and not on every file of the code. A change of another rule of the backend goes through its own tests, Docker Compose and the browser, and through the cluster at night. This is the one place where a pull request can be green and the night red.
- **A new check** is one more `check(...)` in the list. A new folder must be named there or in `NOTHING`; `scripts/ci/test_plan.py` fails until it is.

## Why `main` may skip them

The last job of a pull request leaves an artifact `passed-<tree>`. The tree of Git is a hash of all files, and in a pull request it is the one after the merge. After the merge `plan.py` looks for the artifact with the tree of `main`.

The name alone proves nothing, because a pull request of a stranger can upload the same. So the plan asks GitHub about the run that has left it, and all of this must be true: the workflow is `ci.yml`, the event is `pull_request`, the result is `success`, and the branch is in this repository and not in a fork. Who can push a branch here can change `main` anyway.

If `main` has moved on since the last run of the pull request, the tree is another one and everything runs. To avoid this, update the branch before the merge.

`lumen-update` still takes only a successful `ci.yml` after a push to `main` ([docs/update.md](update.md)). A skipped job does not make a run fail, and the images are pushed only after the job **CI result**, so a green run always has its images.

**CI result** is the only job that knows about all others. Require it in the ruleset of `main`, together with the three jobs of `security.yml`: the names of the other jobs depend on the change.

## Rights of the jobs

| Job | Right | Why |
| --- | --- | --- |
| all | `contents: read` | to download the code |
| What to check | `actions: read` | to find the green runs and their artifacts |
| Docker images, only after a push to `main` | `packages: write` | to push into GHCR |
| CodeQL | `security-events: write` | to show its findings in the tab Security |

## Limits and the network

GitHub gives 20 jobs at once to the whole account. `ci.yml` takes at most 8 and `security.yml` 2, so two pull requests do not wait for each other. A change of the mobile application adds up to 3 for its own workflow.

Downloads are repeated, tests are not. `scripts/retry.sh` is for commands that only download, and a build of images has a second attempt. `scripts/ci/install-ffmpeg.sh` also changes the mirror of Ubuntu when it is slow: once it gave FFmpeg in 10 minutes instead of some seconds.

Images for the tests are built in every job that needs them, all four at once, with the layers that the last full run on `main` has left in the cache. Pull requests only read this cache: what they save nobody else can read, and it pushes out the useful part of the 10 GB.

## Where the checks are

Nothing was removed when the checks were divided. A job of the first column is now these jobs:

| Before | Now |
| --- | --- |
| Backend (Go) | Backend, linters and build; Backend, tests 1, 2 and 3 of 3; the common coverage in CI result |
| Moderation (Go) | Moderation |
| (new) | Sources of the demo: `README.md` names the authors of the demo videos, and a test of the backend compares them |
| Example client (Go), Moderation experiment (Go) | Example client, Moderation experiment |
| Frontend (TypeScript) | Frontend |
| API contracts, Workflows and Dockerfiles, Migrations (Squawk) | Contracts, migrations, configs |
| Docker Compose stack | Docker Compose stack, its steps are in `scripts/check-platform.sh` |
| Kubernetes | Kubernetes, access, copies and updates; Kubernetes, failures |
| Monitoring | Monitoring, access and panels; a broken video and tunnel; a stopped worker |
| Updates of the servers (home, vps) | Updates of the home server, 1 and 2 of 2; Updates of the VPS |
| End-to-end tests | End-to-end, the site; the site through the gateway; Gateway |
| Accessibility and speed of the pages | the same |
| Docker images in a pull request | every job that needs the images builds all four from the same Dockerfiles |
| Secrets, Go vulnerabilities, Dependencies and configs | Secrets, vulnerabilities and configs |
| Code (CodeQL) | the same, one language after another |

## Measurements

2 January 2027, from the start of the first workflow to the end of the last one, `ci.yml` and `security.yml` together. "Before" is commit `2d9a395` and its pull request, where every change started everything.

| Change | Before | Now | Goal |
| --- | --- | --- | --- |
| Pull request with code of the backend and the site, 9 checks | 25.7 min | 6.8 min | 10 |
| Pull request with a document, 1 check | 25.7 min | 2.8 min, of them 0.6 `ci.yml` and the rest CodeQL | 3 |
| Pull request with a file of `infra/k8s`, 8 checks | 25.7 min | 11.3 min | 15 |
| Everything: a change of CI, at night, `main` without a proof | 24.2 to 25.7 min | 15.1 min | |
| `main` after the merge of a checked tree | 24.2 min | not measured before the first merge; the images take 2 min | 6 |

Building the four images takes about 110 s without the cache, all at once; one after another they took 160 s. Handing them over from one job would make every test of the platform wait for that job. In a pull request with code these tests are the longest part, so it would not end sooner. That is why the images have a common cache and not a common job.

One thing was broken on purpose in each of four places, and the pull request was red: a cursor of the backend (Backend, tests 1 and 2), the messages of a form (Frontend), the signature of a link on the gateway (Gateway), the name of a number on a panel (Monitoring, access and panels).
