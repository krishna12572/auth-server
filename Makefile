# Project tasks. Run "make help" to list them.
# Works on Linux, macOS, WSL and GitHub Codespaces.

# Load .env (if present) and export it, so atlas and docker compose see DB_*.
-include .env
export

.DEFAULT_GOAL := help
.PHONY: help setup db-up db-down generate build run test test-unit lint fmt migrate-diff migrate tools

help: ## List the available tasks
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

setup: ## First-time setup: create .env with a random JWT_SECRET
	@test -f .env || (cp .env.example .env && sed -i.bak "s|^JWT_SECRET=.*|JWT_SECRET=$$(openssl rand -base64 32)|" .env && rm -f .env.bak && echo "created .env")

db-up: ## Start PostgreSQL and wait until it is healthy
	docker compose up -d --wait

db-down: ## Stop PostgreSQL (data is kept in a Docker volume)
	docker compose down

# Ent's code generator must run on the Go version in go.mod: newer Go releases
# can break its source loader ("package ... without types" errors).
GO_VERSION := $(shell awk '/^go /{print $$2}' go.mod)

generate: ## Regenerate Ent and gqlgen code from the schemas
	GOTOOLCHAIN=go$(GO_VERSION) go generate ./...

build: ## Build the server binary into bin/
	go build -o bin/auth-server .

run: db-up ## Start the database, then the server
	go run .

test-unit: ## Unit tests only (no database needed)
	go test -race ./...

test: db-up ## All tests, including PostgreSQL integration tests
	docker exec auth_postgres psql -U $(DB_USER) -d $(DB_NAME) -tc "SELECT 1 FROM pg_database WHERE datname = '$(DB_NAME)_test'" | grep -q 1 || docker exec auth_postgres createdb -U $(DB_USER) $(DB_NAME)_test
	TEST_DATABASE_URL="host=$(DB_HOST) port=$(DB_PORT) user=$(DB_USER) password=$(DB_PASSWORD) dbname=$(DB_NAME)_test sslmode=disable" go test -race -count=1 -p 1 ./...

lint: ## go vet, plus fail if any file is not gofmt-formatted
	go vet ./...
	@test -z "$$(gofmt -l .)" || (echo "not gofmt-formatted:"; gofmt -l .; exit 1)

fmt: ## Format all Go code
	gofmt -w .

migrate-diff: ## Create a new migration from schema changes: make migrate-diff name=add_x
	atlas migrate diff $(name) --env local

migrate: db-up ## Apply pending migrations to the database
	atlas migrate apply --env local

tools: ## Install the Atlas CLI
	curl -sSf https://atlasgo.sh | sh
