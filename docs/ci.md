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

Downloads are repeated, tests are not. `scripts/retry.sh` is for commands that only download, and a build of images has a second attempt.

Images for the tests are built in every job that needs them, all four at once, with the layers that the last full run on `main` has left in the cache. Pull requests only read this cache: what they save nobody else can read, and it pushes out the useful part of the 10 GB.
