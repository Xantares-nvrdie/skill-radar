.DEFAULT_GOAL := help

# Load root .env automatically when present (Neon dev branch URL & secrets).
ifneq (,$(wildcard .env))
  include .env
  export
endif

MIGRATION_DATABASE_URL ?= $(DATABASE_URL)
API_DATABASE_URL       ?= $(DATABASE_URL)
ETL_DATABASE_URL       ?= $(DATABASE_URL)

.PHONY: help check-db migrate migrate-down seed api web etl gen test lint

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

check-db:
	@test -n "$(DATABASE_URL)" || test -n "$(MIGRATION_DATABASE_URL)" || (echo "ERROR: Set DATABASE_URL in .env (Neon dev branch connection string)." && exit 1)

migrate: check-db ## Apply DB migrations to Neon (owner role)
	cd apps/api && go tool goose -dir migrations postgres "$(MIGRATION_DATABASE_URL)" up

migrate-down: check-db ## Roll back the last migration (dev branch only)
	cd apps/api && go tool goose -dir migrations postgres "$(MIGRATION_DATABASE_URL)" down

seed: check-db ## Seed taxonomy; ARGS=--with-dummy-jobs for dev data
	cd apps/api && DATABASE_URL="$(MIGRATION_DATABASE_URL)" go run ./cmd/seed --taxonomy ../../data/taxonomy $(ARGS)

api: check-db ## Run the Go API on :8080 against Neon
	cd apps/api && DATABASE_URL="$(API_DATABASE_URL)" APP_ENV=development LOG_LEVEL=debug go run ./cmd/api

web: ## Run Next.js on :3000 (proxies /api to :8080)
	cd apps/web && PORT=3000 bun run dev

etl: ## Run an ETL command, e.g. make etl CMD="validate-taxonomy"
	cd pipeline && ETL_DATABASE_URL="$(ETL_DATABASE_URL)" .venv/bin/python -m skillradar_etl $(CMD)

gen: ## Bundle modular contracts and regenerate Go + TS code
	cd apps/web && bun run bundle:api
	cd apps/api && go tool oapi-codegen -config internal/api/oapi-codegen.yaml ../../contracts/openapi.yaml
	cd apps/web && bun run gen:api

test: ## Run all test suites
	cd apps/api && go test -race ./...
	cd apps/web && bun run test
	cd pipeline && .venv/bin/pytest

lint: ## Run all linters
	cd apps/api && go vet ./...
	cd apps/web && bun run lint && bun run typecheck
	cd pipeline && .venv/bin/ruff check . && .venv/bin/ruff format --check .
