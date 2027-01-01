.PHONY: help services mail api worker grant-role demo moderation moderation-client moderation-model moderation-model-test web install hooks tools sqlc test coverage e2e edge-test e2e-models load k8s-lint k8s-test k8s-deploy monitoring-lint monitoring-test monitoring update-test lint audit fmt build up down logs ps

-include .env

POSTGRES_USER ?= lumen
POSTGRES_PASSWORD ?= lumen-dev-password
POSTGRES_DB ?= lumen
POSTGRES_PORT ?= 5432
REDIS_PORT ?= 6379
S3_PORT ?= 8333
export DATABASE_URL ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable
export REDIS_URL ?= redis://localhost:$(REDIS_PORT)/0
MODERATION_DATABASE_URL ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/moderation?sslmode=disable
export S3_ENDPOINT ?= http://localhost:$(S3_PORT)
export S3_PUBLIC_URL ?= http://localhost:5173
export S3_ACCESS_KEY ?= lumen
export S3_SECRET_KEY ?= lumen-dev-secret

# Integration tests create and drop their own databases on the local server.
TEST_ENV = $(shell $(COMPOSE) ps --status running -q postgres redis s3 2>/dev/null | grep -c . | grep -q 3 && echo TEST_DATABASE_URL='$(DATABASE_URL)' TEST_REDIS_URL='$(REDIS_URL)' TEST_S3_ENDPOINT='$(S3_ENDPOINT)' TEST_S3_ACCESS_KEY='$(S3_ACCESS_KEY)' TEST_S3_SECRET_KEY='$(S3_SECRET_KEY)')

COMPOSE = docker compose -f infra/compose.yaml $(if $(wildcard .env),--env-file .env,)

help: ## Show available targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-18s %s\n", $$1, $$2}'

services: ## Start only PostgreSQL, Redis and S3 in Docker
	$(COMPOSE) up -d --wait postgres redis s3

mail: ## Start a mailbox for development on http://localhost:8025, see README.md
	$(COMPOSE) up -d --wait mail

# In .env the address may be the one inside Docker, but this process runs outside.
api: export SMTP_ADDR := $(patsubst mail:%,localhost:$(or $(SMTP_PORT),1025),$(SMTP_ADDR))
api: export SMTP_USERNAME := $(value SMTP_USERNAME)
api: export SMTP_PASSWORD := $(value SMTP_PASSWORD)
api: export MAIL_FROM := $(value MAIL_FROM)
api: ## Run the Go API server on :8080 (needs make services)
	cd backend && go run ./cmd/api

worker: ## Run the background worker (needs make services and FFmpeg)
	cd backend && go run ./cmd/worker

grant-role: ## Give a role: make grant-role EMAIL=me@example.com ROLE=admin
	cd backend && go run ./cmd/api grant-role "$(EMAIL)" "$(ROLE)"

# "export" and "value" keep the password out of the printed command and leave a $ in it alone.
demo: export DEMO_PASSWORD := $(value DEMO_PASSWORD)
demo: export MODERATION_API_KEY := $(value MODERATION_API_KEY)
demo: export APP_ENV := $(APP_ENV)
demo: export DEMO_API_URL ?= http://localhost:$(or $(API_PORT),8080)
# In .env the address may be the one inside Docker, but the command runs outside.
demo: export MODERATION_URL := $(patsubst http://moderation:%,http://localhost:$(or $(MODERATION_PORT),8090),$(MODERATION_URL))
demo: ## Fill an empty platform with demo data: make demo DEMO_PASSWORD=... (needs FFmpeg), ARGS=remove deletes it
	@cd backend && go run ./cmd/demo $(ARGS)

moderation: ## Run the moderation service on :8090 (needs make services)
	cd moderation && DATABASE_URL='$(MODERATION_DATABASE_URL)' S3_PUBLIC_URL='$(S3_ENDPOINT)' go run ./cmd/moderation

moderation-client: ## Add a moderation client: make moderation-client NAME=platform SCOPES=check,review
	cd moderation && DATABASE_URL='$(MODERATION_DATABASE_URL)' S3_PUBLIC_URL='$(S3_ENDPOINT)' go run ./cmd/moderation create-client "$(NAME)" --scopes "$(SCOPES)"

moderation-model: ## Prepare the models in moderation/models (needs Docker and 6 GB of disk)
	moderation/scripts/prepare-model.sh

moderation-model-test: ## Test the moderation service with the prepared models
	docker build --target test -t lumen-stream-moderation-test moderation
	docker run --rm -v '$(CURDIR)/moderation/models:/models:ro' \
		-e TEST_TEXT_MODEL=/models/text -e TEST_IMAGE_MODEL=/models/image \
		-e TEST_SPEECH_MODEL=/models/speech lumen-stream-moderation-test

web: ## Run the frontend dev server (proxies /api to :8080)
	cd frontend && pnpm dev

install: ## Install frontend dependencies
	cd frontend && pnpm install

hooks: ## Install the Git hooks (run after make install)
	frontend/node_modules/.bin/lefthook install

tools: ## Download pinned lint and security tools into .tools/
	scripts/install-tools.sh

sqlc: ## Generate typed queries from SQL (needs make tools)
	cd backend && ../.tools/sqlc generate
	cd moderation && ../.tools/sqlc generate

test: ## Run all tests; with make services running, integration tests run too
	cd backend && $(TEST_ENV) go test -race ./...
	cd moderation && $(TEST_ENV) go test -race ./...
	cd frontend && pnpm test

coverage: ## Count the coverage of the core as CI does (needs make services)
	cd backend && $(TEST_ENV) go test -coverpkg=./internal/... -coverprofile=coverage.out ./...
	tests/scripts/check-coverage.sh backend backend/coverage.out
	cd moderation && $(TEST_ENV) go test -coverpkg=./internal/... -coverprofile=coverage.out ./...
	tests/scripts/check-coverage.sh moderation moderation/coverage.out

# After a failure the stack stays for a look; "tests/scripts/stack.sh down" removes it.
e2e: ## Check the whole platform in a browser, on its own stack in Docker; EDGE=1 adds the gateway
	cd tests && pnpm install --frozen-lockfile
	tests/scripts/stack.sh up mail
	cd tests && pnpm e2e
	tests/scripts/stack.sh down

edge-test: ## Check the gateway of infra/edge without the platform, about a minute
	cd tests && pnpm install --frozen-lockfile && pnpm edge

e2e-models: ## The same for the moderation models (needs make moderation-model)
	cd tests && pnpm install --frozen-lockfile
	tests/scripts/stack.sh up models
	cd tests && pnpm models
	tests/scripts/stack.sh down

load: ## Measure capacity and delays on an idle machine, see tests/load/README.md
	cd tests && pnpm install --frozen-lockfile
	tests/scripts/stack.sh up models
	tests/scripts/stack.sh demo
	cd tests && pnpm start-time && node load/capacity.ts && node load/moderation.ts
	tests/scripts/stack.sh down

k8s-lint: ## Check the Kubernetes manifests (needs make tools)
	@for variant in ci home; do \
		.tools/kubectl kustomize infra/k8s/$$variant >infra/k8s/test/rendered.yaml && \
		.tools/kubeconform -strict -summary -kubernetes-version 1.37.4 infra/k8s/test/rendered.yaml && \
		.tools/kube-linter lint --config infra/k8s/kube-linter.yaml infra/k8s/test/rendered.yaml || exit 1; \
	done

# After a failure the cluster stays for a look; "infra/k8s/test/cluster.sh down" removes it.
k8s-test: ## Check updates, failures and copies in a test cluster, about 7 minutes (needs make tools)
	infra/k8s/test/cluster.sh up
	infra/k8s/test/security.sh
	infra/k8s/test/smoke.sh
	infra/k8s/test/backup.sh
	infra/k8s/test/update.sh
	infra/k8s/test/failures.sh
	infra/k8s/test/cluster.sh down

k8s-deploy: ## Install or update the platform on the home server, see docs/kubernetes.md
	KUBECTL="$(or $(KUBECTL),sudo k3s kubectl)" infra/k8s/deploy.sh home

monitoring-lint: ## Check the manifests of the monitoring (needs make tools)
	.tools/kubectl kustomize infra/monitoring/ci >/dev/null
	.tools/kubectl kustomize infra/monitoring/home >infra/k8s/test/rendered.yaml
	.tools/kubeconform -strict -summary -kubernetes-version 1.37.4 infra/k8s/test/rendered.yaml
	.tools/kube-linter lint --config infra/k8s/kube-linter.yaml infra/k8s/test/rendered.yaml
	rm infra/k8s/test/rendered.yaml

# After a failure the cluster and the VPS stay for a look.
monitoring-test: ## Check the monitoring with a VPS in a container, about 20 minutes (needs make tools)
	infra/k8s/test/cluster.sh up
	infra/monitoring/test/install.sh
	infra/monitoring/test/vps.sh up
	infra/monitoring/test/access.sh
	infra/monitoring/test/request.sh
	infra/monitoring/test/private.sh
	infra/monitoring/test/failures.sh
	infra/monitoring/test/fill.sh
	infra/monitoring/test/panels.sh
	infra/monitoring/test/vps.sh down
	infra/k8s/test/cluster.sh down

monitoring: ## Install or update the monitoring on the home server, see docs/monitoring.md
	KUBECTL="$(or $(KUBECTL),sudo k3s kubectl)" infra/monitoring/lumen-monitor install $(ADDRESS)

# After a failure the servers stay for a look, "infra/update/test/home.sh down" removes them.
update-test: ## Check how both servers update themselves, about 30 minutes (needs make tools)
	infra/update/check-manual.sh
	infra/update/test/home.sh
	infra/update/test/vps.sh

lint: ## Run linters and type checks
	cd backend && go vet ./...
	cd moderation && go vet ./...
	cd frontend && pnpm lint && pnpm typecheck && pnpm format:check && pnpm knip && pnpm messages

audit: ## Look for secrets and vulnerable dependencies (needs make tools)
	.tools/gitleaks git --redact --no-banner
	.tools/trivy fs --ignorefile .trivyignore.yaml --scanners vuln,misconfig --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 .

fmt: ## Format all code
	cd backend && gofmt -w .
	cd moderation && gofmt -w .
	cd frontend && pnpm format

build: ## Build the Docker images locally
	docker build -t lumen-stream-backend backend
	docker build -t lumen-stream-moderation moderation
	docker build -t lumen-stream-frontend frontend

up: ## Start the full stack in Docker (web on :3000, API on :8080, moderation on :8090)
	$(COMPOSE) up -d --build --wait

down: ## Stop the stack (data volumes are kept)
	$(COMPOSE) --profile mail down

logs: ## Follow logs of all services
	$(COMPOSE) logs -f

ps: ## Show service status
	$(COMPOSE) ps
