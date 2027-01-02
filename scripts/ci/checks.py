"""All checks of CI: what each one runs and which files it depends on.

The patterns are the ones of fnmatch, so "*" also crosses folders. A file that no check and
no line of NOTHING names starts everything, and so does a change of CI itself.

    python3 scripts/ci/checks.py          lists the checks
    python3 scripts/ci/checks.py FILE...  lists the checks that a change of these files starts
"""

import sys
from fnmatch import fnmatchcase

# A change of CI, or of what many checks use.
EVERYTHING = [".github/*", "scripts/ci/*", "scripts/install-tools.sh", "scripts/retry.sh", "infra/images.hcl", "Makefile"]

# No check of ci.yml reads these. Secrets and vulnerabilities are looked for in every change by
# security.yml, and the mobile application has its own workflow. A check that reads one of them
# names it in full, without "*".
NOTHING = [
    "*.md",
    "docs/*",
    "LICENSE",
    ".editorconfig",
    ".gitattributes",
    ".gitignore",
    "lefthook.yml",
    "scripts/check-commit-message.sh",
    ".trivyignore.yaml",
    "mobile/*",
    "experiments/embeddings/*",
    "experiments/onnx/*",
    "experiments/recommendations/*",
    "experiments/speech/*",
    "experiments/video/*",
    "tests/load/results/*",
]

PLATFORM = ["backend/*", "moderation/*", "frontend/*", "infra/compose.yaml"]
# How the images are built and the services start, without the rules of the platform itself.
# The end-to-end tests check the rest in every change of the code, and the run at night everything.
START = [
    "*/Dockerfile",
    "*/.dockerignore",
    "backend/go.*",
    "moderation/go.*",
    "backend/cmd/api/*",
    "backend/cmd/worker/*",
    "moderation/cmd/*",
    "backend/internal/config/*",
    "backend/internal/database/*",
    "moderation/internal/config/*",
    "moderation/internal/database/*",
    "moderation/scripts/*",
    "frontend/default.conf.template",
]
# What the panels and the alerts read.
SIGNALS = [
    "backend/internal/logs/*",
    "backend/internal/monitor/*",
    "moderation/internal/logs/*",
    "moderation/internal/monitor/*",
    "backend/internal/httpapi/router.go",
    "moderation/internal/httpapi/router.go",
]
GATEWAY = ["infra/edge/*", "frontend/default.conf.template"]
TESTS = ["tests/*.ts", "tests/package.json", "tests/pnpm-lock.yaml", "tests/tsconfig.json", "tests/scripts/stack.sh"]
CLUSTER = ["infra/k8s/*"]

PNPM = "scripts/retry.sh pnpm -C tests install --frozen-lockfile"
TYPES = "pnpm -C tests typecheck"
BROWSER = "scripts/retry.sh docker pull -q \"$(grep -o 'mcr[^'\\''\"]*' tests/playwright.config.ts)\""
STACK_LOGS = "tests/scripts/stack.sh compose logs api worker moderation web"
CLUSTER_UP = "infra/k8s/test/cluster.sh up"
CLUSTER_LOGS = """\
infra/k8s/test/cluster.sh kubectl get pods,events
for app in api worker moderation web prepare; do infra/k8s/test/cluster.sh kubectl logs -l "app=$app" --prefix --tail=100; done"""
MONITORING_LOGS = """\
infra/k8s/test/cluster.sh kubectl get pods,events -A
for app in grafana victoria-metrics victoria-logs vlagent log-door mailbox; do infra/k8s/test/cluster.sh kubectl -n monitoring logs -l "app=$app" --all-containers --prefix --tail=60; done
docker exec lumen-vps journalctl -n 100 --no-pager"""
BACKEND = ["backend/*", "api/platform.yaml", "tests/scripts/check-coverage.sh"]


def check(name, paths, run, **needs):
    """One job. Every line of "run" is a command, "needs" turns on the steps of ci.yml:

    tools      for scripts/install-tools.sh
    go         the module whose dependencies are downloaded, lint: the module for golangci-lint
    node       the folder with pnpm-lock.yaml
    services   PostgreSQL, Redis and S3
    images     the four images of the platform, built with the common cache
    coverage   the name of the profile for the common count
    logs       commands after a failure
    always     also when nothing that it depends on has changed
    """
    return {"name": name, "paths": paths, "run": run.strip(), **needs}


def backend_tests(part):
    return check(
        f"Backend, tests {part} of 3",
        BACKEND,
        f"""
        scripts/ci/install-ffmpeg.sh
        scripts/ci/backend-tests.sh {part} 3
        """,
        go="backend",
        services=True,
        coverage=f"backend-{part}",
    )


def updates_of_home(part):
    return check(
        f"Updates of the home server, {part} of 2",
        ["infra/update/*", "infra/monitoring/*", *CLUSTER, *START],
        f"infra/update/test/home.sh {part}",
        tools="k3d kubectl",
        images=True,
        logs="""
        docker exec lumen-update-home lumen-update status
        docker exec lumen-update-home journalctl -n 200 --no-pager
        """,
    )


def monitoring(name, tests, lint=""):
    return check(
        f"Monitoring, {name}",
        ["infra/monitoring/*", *GATEWAY, *CLUSTER, *START, *SIGNALS],
        f"{lint}\n{CLUSTER_UP}\n{tests}",
        tools="k3d kubectl kubeconform kube-linter",
        images=True,
        logs=MONITORING_LOGS,
    )


# The longest are first: GitHub starts them in this order, and not all at once.
CHECKS = [
    updates_of_home(1),
    monitoring(
        "a stopped worker",
        """
        infra/monitoring/test/install.sh once
        infra/monitoring/test/vps.sh up
        infra/monitoring/test/failures.sh worker
        """,
    ),
    updates_of_home(2),
    monitoring(
        "access and panels",
        """
        infra/monitoring/test/install.sh
        infra/monitoring/test/vps.sh up
        infra/monitoring/test/access.sh
        infra/monitoring/test/request.sh
        infra/monitoring/test/private.sh
        infra/monitoring/test/fill.sh
        infra/monitoring/test/panels.sh
        """,
        lint="make monitoring-lint",
    ),
    monitoring(
        "a broken video and tunnel",
        """
        infra/monitoring/test/install.sh once
        infra/monitoring/test/vps.sh up
        infra/monitoring/test/failures.sh video tunnel
        """,
    ),
    check(
        "Kubernetes, failures",
        [*CLUSTER, *START],
        f"{CLUSTER_UP}\ninfra/k8s/test/failures.sh",
        tools="k3d kubectl",
        images=True,
        logs=CLUSTER_LOGS,
    ),
    check(
        "End-to-end, the site",
        [*PLATFORM, *TESTS, "tests/e2e/*"],
        f"{PNPM}\n{TYPES}\n{BROWSER}\nmake e2e",
        node="tests",
        images=True,
        logs=STACK_LOGS,
    ),
    check(
        "Updates of the VPS",
        ["infra/update/*", "infra/edge/*", "infra/k8s/test/lib.sh"],
        "infra/update/test/vps.sh",
        logs="""
        docker exec lumen-update-vps lumen-update status
        docker exec lumen-update-vps journalctl -n 200 --no-pager
        """,
    ),
    check(
        "Kubernetes, access, copies and updates",
        [*CLUSTER, *START, "backend/migrations/*", "moderation/migrations/*"],
        f"""
        make k8s-lint
        {CLUSTER_UP}
        infra/k8s/test/security.sh
        infra/k8s/test/smoke.sh
        infra/k8s/test/backup.sh
        infra/k8s/test/update.sh
        """,
        tools="k3d kubectl kubeconform kube-linter",
        images=True,
        logs=CLUSTER_LOGS,
    ),
    check(
        "Accessibility and speed of the pages",
        [*PLATFORM, *TESTS, "tests/pages/*", "tests/scripts/lighthouse.sh"],
        # The tests of the pages leave a video for Lighthouse.
        f"""
        {PNPM}
        {TYPES}
        {BROWSER}
        tests/scripts/stack.sh up
        pnpm -C tests pages
        tests/scripts/lighthouse.sh
        """,
        node="tests",
        images=True,
        logs=STACK_LOGS,
    ),
    check(
        "Gateway",
        [*GATEWAY, *TESTS, "tests/edge/*", "tests/load/*"],
        f"{PNPM}\n{TYPES}\npnpm -C tests edge",
        node="tests",
    ),
    check(
        "End-to-end, the site through the gateway",
        [*GATEWAY, *TESTS, "infra/compose.yaml", "tests/e2e/*", "backend/internal/storage/*", "backend/internal/config/*"],
        # The models are too big for CI, "make e2e-models" checks them.
        f"{PNPM}\n{BROWSER}\nEDGE=1 make e2e",
        node="tests",
        images=True,
        logs=f"EDGE=1 {STACK_LOGS}",
    ),
    backend_tests(1),
    backend_tests(2),
    backend_tests(3),
    check(
        "Moderation",
        ["moderation/*", "api/moderation.yaml", "tests/scripts/check-coverage.sh"],
        # The real models are too big for CI, "make moderation-model-test" checks them.
        """
        cd moderation && ../.tools/sqlc diff
        cd moderation && go test -race -count=1 -coverpkg=./internal/... -coverprofile=coverage.out ./...
        tests/scripts/check-coverage.sh moderation moderation/coverage.out
        cd moderation && go build ./...
        cd moderation && ../scripts/retry.sh scripts/fetch-libs.sh lib
        cd moderation && go vet -tags onnx ./...
        cd moderation && go test -tags onnx -race -count=1 ./internal/onnx ./internal/toxicity ./internal/nsfw ./internal/speech
        """,
        tools="sqlc",
        go="moderation",
        lint="moderation",
        services=True,
    ),
    check(
        "Docker Compose stack",
        [*PLATFORM, "scripts/check-stack.sh", "scripts/check-platform.sh", ".env.example"],
        "scripts/check-platform.sh",
        images=True,
        logs="docker compose -f infra/compose.yaml logs",
    ),
    check(
        "Backend, linters and build",
        BACKEND,
        "cd backend && ../.tools/sqlc diff\ncd backend && go build ./...",
        tools="sqlc",
        go="backend",
        lint="backend",
    ),
    check(
        "Frontend",
        ["frontend/*", "api/platform.yaml"],
        """
        scripts/retry.sh pnpm -C frontend install --frozen-lockfile
        cd frontend && pnpm types && git diff --exit-code src/api
        pnpm -C frontend format:check
        pnpm -C frontend lint
        pnpm -C frontend knip
        pnpm -C frontend messages
        pnpm -C frontend typecheck
        pnpm -C frontend test
        pnpm -C frontend build
        """,
        node="frontend",
    ),
    check(
        "Sources of the demo",
        ["README.md", "backend/cmd/demo/*"],
        # Also one of the tests of the backend, but README.md alone does not start those.
        "go -C backend test -count=1 -run '^TestSourcesAreCreditedInReadme$' ./cmd/demo",
        go="backend",
    ),
    check(
        "Example client",
        ["examples/reviews/*"],
        "cd examples/reviews && go test -race -count=1 ./...\ncd examples/reviews && go build ./...",
        go="examples/reviews",
        lint="examples/reviews",
    ),
    check(
        "Moderation experiment",
        ["experiments/moderation/*"],
        # The models are too big for CI, so the experiment itself runs by hand.
        "cd experiments/moderation && go test -race -count=1 ./...",
        go="experiments/moderation",
        lint="experiments/moderation",
    ),
    check(
        "Contracts, migrations, configs",
        ["api/*", ".spectral.yaml", ".squawk.toml", "scripts/lint-migrations.sh"],
        """
        python3 -B scripts/ci/test_plan.py
        scripts/retry.sh npx --yes @stoplight/spectral-cli@6.17.1 --version
        npx --yes @stoplight/spectral-cli@6.17.1 lint 'api/*.yaml' --fail-severity warn
        scripts/lint-migrations.sh
        .tools/actionlint
        .tools/hadolint backend/Dockerfile moderation/Dockerfile frontend/Dockerfile
        shellcheck infra/edge/lumen-edge
        shellcheck infra/k8s/lumen-backup infra/k8s/demo.sh infra/monitoring/lumen-monitor infra/monitoring/base/grafana/prepare.sh
        shellcheck infra/update/lumen-update infra/update/check-manual.sh
        shellcheck scripts/ci/*.sh scripts/retry.sh scripts/check-platform.sh
        infra/update/check-manual.sh
        """,
        tools="actionlint hadolint squawk",
        always=True,
    ),
]


def matches(path, patterns):
    return any(fnmatchcase(path, pattern) for pattern in patterns)


def is_nothing(path):
    return matches(path, NOTHING) and not any(path in one["paths"] for one in CHECKS)


def select(changed):
    """The checks for these files, None means all of them."""
    everything = changed is None or any(
        matches(path, EVERYTHING)
        or not (is_nothing(path) or any(matches(path, one["paths"]) for one in CHECKS))
        for path in changed
    )
    changed = [path for path in changed or [] if not is_nothing(path)]
    return [
        one
        for one in CHECKS
        if everything or one.get("always") or any(matches(path, one["paths"]) for path in changed)
    ]


if __name__ == "__main__":
    for one in select(sys.argv[1:] or None):
        print(one["name"])
