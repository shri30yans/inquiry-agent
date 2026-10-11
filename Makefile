SHELL := /bin/bash
GO ?= go
LDFLAGS := -ldflags="-s -w"
BIN_DIR := bin
ENV_FILE ?= .env
ifneq ($(wildcard $(ENV_FILE)),)
include $(ENV_FILE)
export
endif

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'

## ------------------------------------------------------------------ environment

.PHONY: setup
setup: ## Create local databases and a .env if missing
	@test -f $(ENV_FILE) || (cp .env.example $(ENV_FILE) && echo "created $(ENV_FILE) - fill in DATABASE_URL and secrets")
	-@createdb $(notdir $(basename $(DATABASE_URL))) 2>/dev/null || true
	-@createdb $(notdir $(basename $(TEST_DATABASE_URL))) 2>/dev/null || true
	@$(MAKE) deps

.PHONY: deps
deps: ## Download Go modules and web dependencies
	$(GO) mod download
	@test -d apps/web || (echo "apps/web not created yet - skipping npm install"; exit 0)
	@cd apps/web && npm ci

## ------------------------------------------------------------------ database

.PHONY: migrate-up
migrate-up: ## Apply all pending migrations
	$(GO) run ./cmd/toolkit migrate up

.PHONY: migrate-down
migrate-down: ## Roll back the most recent migration
	$(GO) run ./cmd/toolkit migrate down 1

.PHONY: migrate-status
migrate-status: ## List applied and pending migrations
	$(GO) run ./cmd/toolkit migrate status

.PHONY: migrate-clean
migrate-clean: ## Drop and recreate the LOCAL dev database (refuses non-dev URLs)
	$(GO) run ./cmd/toolkit migrate clean-and-replay

.PHONY: bootstrap
bootstrap: ## Create the first organization, user and default policy set
	$(GO) run ./cmd/toolkit bootstrap

## ------------------------------------------------------------------ run

.PHONY: run-api
run-api: ## Run the HTTP API server
	$(GO) run $(LDFLAGS) ./services/api

.PHONY: run-worker
run-worker: ## Run the background job/workflow/email-sync worker
	$(GO) run $(LDFLAGS) ./workers/worker

.PHONY: run-stack
run-stack: ## Run API and worker together for local testing
	$(GO) run ./cmd/toolkit run stack

## ------------------------------------------------------------------ quality

.PHONY: fmt
fmt: ## Format Go and web sources
	$(GO) fmt ./...
	@cd apps/web && npm run format --if-present

.PHONY: vet
vet: ## Go static analysis
	$(GO) vet ./...

.PHONY: lint
lint: ## golangci-lint (skips with a message if the binary is absent)
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; else echo "golangci-lint not installed: brew install golangci-lint (CI runs it)"; fi

.PHONY: tidy
tidy: ## go mod tidy
	$(GO) mod tidy

.PHONY: test
test: ## Unit tests only (no database, no network)
	$(GO) test -count=1 ./...

.PHONY: test-race
test-race: ## Unit tests with the race detector
	$(GO) test -race -count=1 ./...

.PHONY: test-integration
test-integration: ## Integration tests against TEST_DATABASE_URL (refuses anything not *_test)
	INTEGRATION=1 $(GO) test -count=1 -tags=integration ./...

.PHONY: test-cover
test-cover: ## Coverage report
	$(GO) test -count=1 -coverprofile=coverage.out ./... && $(GO) tool cover -func=coverage.out | tail -20

.PHONY: openapi-check
openapi-check: ## Verify handlers match docs/api/openapi.yaml
	$(GO) test -count=1 -run TestOpenAPIContract ./internal/httpapi

.PHONY: vuln
vuln: ## Go vulnerability scan
	@if $(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./... ; then echo "govulncheck clean"; else echo "govulncheck reported issues"; exit 1; fi

.PHONY: ci
ci: vet test test-race openapi-check ## Run the checks CI runs on every push

## ------------------------------------------------------------------ web

.PHONY: web-install
web-install: ## Install frontend dependencies
	cd apps/web && npm install

.PHONY: web-dev
web-dev: ## Start the Next.js dev server
	cd apps/web && npm run dev

.PHONY: web-check
web-check: ## Typecheck, lint and build the frontend
	cd apps/web && npm run typecheck && npm run lint && npm run build

.PHONY: web-e2e
web-e2e: ## Playwright end-to-end tests (needs a running stack)
	cd apps/web && npm run e2e

## ------------------------------------------------------------------ build

.PHONY: build
build: ## Build API and worker binaries into ./bin
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(BIN_DIR)/api ./services/api
	CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(BIN_DIR)/worker ./workers/worker

.PHONY: clean
clean: ## Remove build artifacts
	rm -rf $(BIN_DIR) coverage.out coverage.html
