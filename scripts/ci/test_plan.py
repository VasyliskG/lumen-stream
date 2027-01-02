"""Tests of plan.py and checks.py: python3 scripts/ci/test_plan.py"""

import subprocess
import unittest

import checks
import plan

ALL = [one["name"] for one in checks.CHECKS]
OWN, STRANGER = {"id": 1}, {"id": 2}


def names(selected):
    return [one["name"] for one in selected]


def run(**changes):
    return {
        "path": plan.WORKFLOW,
        "event": "pull_request",
        "conclusion": "success",
        "repository": OWN,
        "head_repository": OWN,
        "html_url": "the run",
        "head_sha": "green",
        **changes,
    }


class GitHub:
    """The answers of GitHub: one artifact of one run, the last green runs by event, and the
    finished runs on main, the newest first."""

    def __init__(self, found=None, expired=False, green=None, finished=()):
        self.found, self.expired, self.green, self.finished = found, expired, green or {}, finished

    def __call__(self, path, **query):
        if path == "actions/artifacts":
            artifact = {"name": query["name"], "expired": self.expired, "workflow_run": {"id": 7}}
            return {"artifacts": [artifact] if self.found else []}
        if path == "actions/runs/7":
            return self.found
        if query["status"] == "completed":
            return {"workflow_runs": [run(event=event, conclusion=conclusion) for event, conclusion in self.finished]}
        assert query["status"] == "success" and query["branch"] == "main"
        commit = self.green.get(query["event"])
        return {"workflow_runs": [run(head_sha=commit)] if commit else []}


def git(changed=(), ancestor=True):
    def answer(*arguments):
        if arguments[0] == "merge-base" and not ancestor:
            raise subprocess.CalledProcessError(1, "git")
        if arguments[0] == "diff":
            return "".join(f"{name}\0" for name in changed)
        return "head\n"

    return answer


class Select(unittest.TestCase):
    def test_documents_start_only_the_short_check(self):
        for path in ("docs/edge.md", "infra/edge/README.md", "docs/diagrams/feed.puml"):
            self.assertEqual(names(checks.select([path])), ["Contracts, migrations, configs"])

    def test_readme_names_the_sources_of_the_demo(self):
        self.assertEqual(names(checks.select(["README.md"])), ["Sources of the demo", "Contracts, migrations, configs"])

    def test_ci_and_unknown_files_start_everything(self):
        for path in (".github/workflows/security.yml", "scripts/ci/checks.py", "Makefile", "new-folder/file"):
            self.assertEqual(names(checks.select(["README.md", path])), ALL)
        self.assertEqual(names(checks.select(None)), ALL)

    def test_what_a_change_touches(self):
        cases = {
            "backend/internal/httpapi/posts.go": ["Backend, tests 1 of 3", "Docker Compose stack", "End-to-end, the site"],
            "backend/migrations/00099_x.sql": ["Backend, tests 3 of 3", "Kubernetes, access, copies and updates"],
            "backend/internal/monitor/monitor.go": ["Monitoring, access and panels", "Monitoring, a stopped worker"],
            "api/platform.yaml": ["Backend, tests 1 of 3", "Frontend", "Contracts, migrations, configs"],
            "frontend/default.conf.template": ["Gateway", "Kubernetes, failures", "Monitoring, access and panels"],
            "infra/edge/lumen-edge": ["Gateway", "Updates of the VPS", "Monitoring, access and panels"],
            "infra/k8s/base/app/api.yaml": ["Kubernetes, failures", "Updates of the home server, 1 of 2"],
            "tests/stack.ts": ["End-to-end, the site", "Accessibility and speed of the pages"],
        }
        for path, expected in cases.items():
            with self.subTest(path):
                self.assertLessEqual(set(expected), set(names(checks.select([path]))))
        self.assertFalse({"Monitoring, a stopped worker", "Gateway"} & set(names(checks.select(["backend/internal/post/post.go"]))))

    def test_every_file_of_the_repository_is_named(self):
        # Not an error in a pull request, it only starts everything; but the list must not get old.
        files = subprocess.run(["git", "ls-files"], check=True, capture_output=True, text=True).stdout.split("\n")[:-1]
        known = [*checks.EVERYTHING, *checks.NOTHING, *(pattern for one in checks.CHECKS for pattern in one["paths"])]
        self.assertEqual([path for path in files if not checks.matches(path, known)], [])

    def test_names_differ(self):
        self.assertEqual(len(set(ALL)), len(ALL))


class Plan(unittest.TestCase):
    def test_main_repeats_nothing_after_a_green_pull_request(self):
        self.assertEqual(plan.plan("push", GitHub(run()), git())[0], [])

    def test_main_checks_everything_without_a_proof(self):
        doubts = {
            "nothing was found": GitHub(),
            "a fork": GitHub(run(head_repository=STRANGER)),
            "a deleted fork": GitHub(run(head_repository=None)),
            "a red run": GitHub(run(conclusion="failure")),
            "a run that goes on": GitHub(run(conclusion=None)),
            "another workflow": GitHub(run(path=".github/workflows/other.yml")),
            "another event": GitHub(run(event="push")),
            "an old artifact": GitHub(run(), expired=True),
        }
        for name, github in doubts.items():
            with self.subTest(name):
                self.assertEqual(names(plan.plan("push", github, git())[0]), ALL)

    def test_a_pull_request_runs_its_changes_since_the_green_main(self):
        github = GitHub(green={"push": "green"})
        selected, _ = plan.plan("pull_request", github, git(["docs/edge.md"]))
        self.assertEqual(names(selected), ["Contracts, migrations, configs"])

    def test_a_pull_request_without_a_green_main_runs_everything(self):
        self.assertEqual(names(plan.plan("pull_request", GitHub(), git(["README.md"]))[0]), ALL)
        github = GitHub(green={"push": "green"})
        self.assertEqual(names(plan.plan("pull_request", github, git(["README.md"], ancestor=False))[0]), ALL)

    def test_a_red_main_makes_pull_requests_run_everything(self):
        short = ["Contracts, migrations, configs"]
        cases = {
            "the night is red": ([("schedule", "failure"), ("push", "success")], ALL),
            "a red run was repeated": ([("push", "success"), ("schedule", "failure")], short),
            "a cancelled run says nothing": ([("push", "cancelled"), ("schedule", "timed_out")], ALL),
            "a branch main of a fork": ([("pull_request", "failure"), ("push", "success")], short),
        }
        for name, (finished, expected) in cases.items():
            with self.subTest(name):
                github = GitHub(green={"push": "green"}, finished=finished)
                self.assertEqual(names(plan.plan("pull_request", github, git(["docs/edge.md"]))[0]), expected)

    def test_the_night_needs_new_commits(self):
        for event in ("schedule", "workflow_dispatch"):
            self.assertEqual(plan.plan("schedule", GitHub(green={event: "head"}), git())[0], [])
        self.assertEqual(names(plan.plan("schedule", GitHub(green={"schedule": "old", "push": "head"}), git())[0]), ALL)

    def test_by_hand_everything(self):
        self.assertEqual(names(plan.plan("workflow_dispatch", GitHub(), git())[0]), ALL)


if __name__ == "__main__":
    unittest.main()
