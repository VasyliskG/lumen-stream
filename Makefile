.PHONY: help api web install hooks tools test lint audit fmt build up down logs ps

COMPOSE = docker compose -f infra/compose.yaml $(if $(wildcard .env),--env-file .env,)

help: ## Show available targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-10s %s\n", $$1, $$2}'

api: ## Run the Go API server on :8080
	cd backend && go run ./cmd/api

web: ## Run the frontend dev server (proxies /api to :8080)
	cd frontend && pnpm dev

install: ## Install frontend dependencies
	cd frontend && pnpm install

hooks: ## Install the Git hooks (run after make install)
	frontend/node_modules/.bin/lefthook install

tools: ## Download pinned lint and security tools into .tools/
	scripts/install-tools.sh

test: ## Run backend and frontend tests
	cd backend && go test -race ./...
	cd frontend && pnpm test

lint: ## Run linters and type checks
	cd backend && go vet ./...
	cd frontend && pnpm lint && pnpm typecheck && pnpm format:check && pnpm knip

audit: ## Look for secrets and vulnerable dependencies (needs make tools)
	.tools/gitleaks git --redact --no-banner
	.tools/trivy fs --scanners vuln,misconfig --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 .

fmt: ## Format backend and frontend code
	cd backend && gofmt -w .
	cd frontend && pnpm format

build: ## Build the Docker images locally
	docker build -t lumen-stream-backend backend
	docker build -t lumen-stream-frontend frontend

up: ## Start the full stack in Docker (web on :3000, API on :8080)
	$(COMPOSE) up -d --build --wait

down: ## Stop the stack (data volumes are kept)
	$(COMPOSE) down

logs: ## Follow logs of all services
	$(COMPOSE) logs -f

ps: ## Show service status
	$(COMPOSE) ps
