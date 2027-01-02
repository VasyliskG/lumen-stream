"""Decides which checks this run of CI needs and writes them for the jobs of ci.yml.

A pull request runs what its changes touch. They are counted from the last commit of main whose
CI is green and not from the base of the pull request: while main is red or still runs, its
changes are checked here too, and after a red run of main everything is. main repeats nothing when a pull request has already passed with
the same files. Everything else, also every doubt and every error, means all checks.
"""

import json
import os
import subprocess
import sys
import urllib.parse
import urllib.request

import checks

WORKFLOW = ".github/workflows/ci.yml"


def git(*arguments):
    return subprocess.run(["git", *arguments], check=True, capture_output=True, text=True).stdout


def github(path, **query):
    request = urllib.request.Request(
        f"{os.environ['GITHUB_API_URL']}/repos/{os.environ['GITHUB_REPOSITORY']}/{path}?{urllib.parse.urlencode(query)}",
        headers={"Authorization": f"Bearer {os.environ['GITHUB_TOKEN']}", "Accept": "application/vnd.github+json"},
    )
    with urllib.request.urlopen(request, timeout=20) as response:
        return json.load(response)


def passed_in_pull_request(tree, github=github):
    """Whether CI of a pull request from a branch of this repository has passed with this tree.

    Every pull request can upload an artifact with any name, so the name proves nothing. GitHub
    itself says which run it is from, and only people who can write here have branches here.
    """
    for artifact in github("actions/artifacts", name=f"passed-{tree}", per_page=20)["artifacts"]:
        if artifact["name"] != f"passed-{tree}" or artifact["expired"]:
            continue
        run = github(f"actions/runs/{artifact['workflow_run']['id']}")
        if (
            run["path"] == WORKFLOW
            and run["event"] == "pull_request"
            and run["conclusion"] == "success"
            and (run["head_repository"] or {}).get("id") == run["repository"]["id"]
        ):
            return run["html_url"]
    return None


def runs(github=github, **query):
    return github("actions/workflows/ci.yml/runs", status="success", per_page=1, **query)["workflow_runs"]


def last_run_is_red(github=github):
    """Whether the last finished run on main, also the one at night, has found something.

    It may be a check that the next pull request does not need, and then nobody would see it.
    """
    query = {"branch": "main", "status": "completed", "per_page": 50}
    for run in github("actions/workflows/ci.yml/runs", **query)["workflow_runs"]:
        # A branch of a fork can have the name "main" too.
        if run["event"] != "pull_request" and run["conclusion"] not in ("cancelled", "skipped"):
            return run["conclusion"] != "success"
    return False


def changed_since_green(github=github, git=git):
    """The files that differ from the last green commit of main, None when it is not known."""
    green = runs(github, branch="main", event="push")
    if not green:
        return None, "main has no green run"
    commit = green[0]["head_sha"]
    try:
        git("merge-base", "--is-ancestor", commit, "HEAD")
    except subprocess.CalledProcessError:
        return None, f"the green {commit[:7]} is not in the history"
    names = git("diff", "--no-renames", "--name-only", "-z", commit, "HEAD").split("\0")
    return [name for name in names if name], f"the changes since the green {commit[:7]}"


def plan(event, github=github, git=git):
    """The checks and the reason for them."""
    if event == "push":
        run = passed_in_pull_request(git("rev-parse", "HEAD^{tree}").strip(), github)
        return ([], f"the same files have passed in {run}") if run else (checks.select(None), "no pull request has passed with these files")
    if event == "pull_request":
        if last_run_is_red(github):
            return checks.select(None), "the last run on main is red"
        changed, reason = changed_since_green(github, git)
        return checks.select(changed), reason
    if event == "schedule":
        commit = git("rev-parse", "HEAD").strip()
        for full in ("schedule", "workflow_dispatch"):
            if any(run["head_sha"] == commit for run in runs(github, branch="main", event=full)):
                return [], f"{commit[:7]} has passed everything already"
        return checks.select(None), "new commits since the last full run"
    return checks.select(None), "started by hand"


def main():
    try:
        selected, reason = plan(os.environ["GITHUB_EVENT_NAME"])
    except Exception as error:  # noqa: BLE001: no doubt may skip a check
        selected, reason = checks.select(None), f"the plan has failed: {error!r}"
        print(f"::warning::{reason}")
    jobs = [{key: value for key, value in one.items() if key not in ("paths", "always")} for one in selected]
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
        print(f"checks={json.dumps(jobs)}", file=output)
        print(f"tree={git('rev-parse', 'HEAD^{tree}').strip()}", file=output)
    names = {one["name"] for one in selected}
    lines = [f"{len(names)} of {len(checks.CHECKS)} checks: {reason}", ""]
    lines += [f"- {'runs' if one['name'] in names else 'not needed'}: {one['name']}" for one in checks.CHECKS]
    text = "\n".join(lines)
    print(text)
    with open(os.environ.get("GITHUB_STEP_SUMMARY", os.devnull), "a", encoding="utf-8") as summary:
        print(text, file=summary)


if __name__ == "__main__":
    sys.exit(main())
