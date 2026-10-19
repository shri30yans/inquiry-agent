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
deps: ## Download Go modules
	$(GO) mod download

## ------------------------------------------------------------------ database

.PHONY: migrate-up
migrate-up: ## Apply all pending migrations
	$(GO) run ./cmd/toolkit migrate up

.PHONY: migrate-down
migrate-down: ## Roll back recent reversible migrations (retired-schema cleanup is irreversible)
	$(GO) run ./cmd/toolkit migrate down 1

.PHONY: migrate-status
migrate-status: ## List applied and pending migrations
	$(GO) run ./cmd/toolkit migrate status

.PHONY: migrate-clean
migrate-clean: ## Drop and re-apply every migration (disposable databases only)
	@ALLOW_DESTRUCTIVE_MIGRATIONS=true $(GO) run ./cmd/toolkit migrate clean-replay
	@echo "clean-replay only succeeds against a *_dev / *_local / *_test / *_integration / *_ci database on this machine"

## ------------------------------------------------------------------ quality

.PHONY: fmt
fmt: ## Format Go sources
	gofmt -w $$(find . -name '*.go' -not -path './node_modules/*')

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
test-integration: ## Integration tests against TEST_DATABASE_URL (refuses anything but a *_dev / *_local / *_test / *_integration / *_ci database on this machine)
	INTEGRATION=1 $(GO) test -count=1 -tags=integration ./...

.PHONY: test-email-flow
test-email-flow: ## End-to-end email auto-reply over loopback IMAP/SMTP (needs TEST_DATABASE_URL)
	INTEGRATION=1 $(GO) test -count=1 -tags=integration ./internal/scenarios -run 'TestIntegration(InboundEmail|UngroundedEmail|EmailPredating)' -v

.PHONY: test-cover
test-cover: ## Coverage report
	$(GO) test -count=1 -coverprofile=coverage.out ./... && $(GO) tool cover -func=coverage.out | tail -20

.PHONY: vuln
vuln: ## Go vulnerability scan
	@if $(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./... ; then echo "govulncheck clean"; else echo "govulncheck reported issues"; exit 1; fi

.PHONY: ci
ci: vet test test-race ## Run the checks CI runs on every push

## ------------------------------------------------------------------ run

.PHONY: run-api
run-api: ## Run the HTTP API server
	$(GO) run $(LDFLAGS) ./services/api

.PHONY: run-worker
run-worker: ## Run the scheduled email sync worker
	$(GO) run $(LDFLAGS) ./workers/worker

.PHONY: build
build: web-build ## Build the frontend and the API and worker binaries into ./bin
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(BIN_DIR)/api ./services/api
	CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $(BIN_DIR)/worker ./workers/worker

## ------------------------------------------------------------------ web

WEB_DIR := apps/web

.PHONY: web-deps
web-deps: ## Install frontend dependencies from the lockfile
	npm --prefix $(WEB_DIR) ci

.PHONY: web-dev
web-dev: ## Run the Vite dev server; proxies /api to INQUIRY_API_ORIGIN (default http://localhost:8080)
	npm --prefix $(WEB_DIR) run dev

.PHONY: web-check
web-check: ## Typecheck, lint and unit-test the frontend
	npm --prefix $(WEB_DIR) run check

.PHONY: web-build
web-build: ## Build the frontend into apps/web/dist (served by the API)
	npm --prefix $(WEB_DIR) run build

## ------------------------------------------------------------------ cleanup

.PHONY: clean
clean: ## Remove build artifacts
	rm -rf $(BIN_DIR) coverage.out coverage.html
