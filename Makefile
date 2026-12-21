.PHONY: help api web install test lint fmt build

help: ## Show available targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-10s %s\n", $$1, $$2}'

api: ## Run the Go API server on :8080
	cd backend && go run ./cmd/api

web: ## Run the frontend dev server (proxies /api to :8080)
	cd frontend && pnpm dev

install: ## Install frontend dependencies
	cd frontend && pnpm install

test: ## Run backend and frontend tests
	cd backend && go test -race ./...
	cd frontend && pnpm test

lint: ## Run linters and type checks
	cd backend && go vet ./...
	cd frontend && pnpm lint && pnpm typecheck && pnpm format:check

fmt: ## Format backend and frontend code
	cd backend && gofmt -w .
	cd frontend && pnpm format

build: ## Build the Docker images locally
	docker build -t lumen-stream-backend backend
	docker build -t lumen-stream-frontend frontend
