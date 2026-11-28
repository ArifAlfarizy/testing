# KAKILIMA monorepo tasks. Run `make help` for the list.
SHELL := /bin/sh
GOLANGCI := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
TEST_DB_PORT ?= 55433
TEST_DATABASE_URL ?= postgres://test:test@127.0.0.1:$(TEST_DB_PORT)/postgres?sslmode=disable
COMPOSE := docker compose
API_RUN := $(COMPOSE) run --rm --no-deps

.PHONY: help env vapid up down logs migrate seed admin simulate wake \
        test test-api test-db test-pwa test-vendor lint lint-api lint-pwa lint-vendor \
        pwa-install pwa-dev pwa-build vendor-install check all

help:
	@echo "make up            start PostgreSQL + API (creates .env on first run, migrates)"
	@echo "make seed          load synthetic demo data (safe to repeat)"
	@echo "make simulate      walk synthetic vendors around Pondok Labu"
	@echo "make admin ARGS='pending'   approve/reject vendors, reset passwords"
	@echo "make pwa-dev       run the resident PWA on http://localhost:5174"
	@echo "make test          all tests (Go with -race on a throwaway DB, PWA, vendor app)"
	@echo "make lint          all linters and type checks"
	@echo "make check         lint + test"
	@echo "make down          stop the stack (data is kept in a volume)"

env:
	@./scripts/make-env.sh

vapid:
	@cd api && go run ./cmd/vapidkeys

up: env
	$(COMPOSE) up -d --build --wait db api
	@echo "API: http://localhost:$${API_HOST_PORT:-8787}/healthz"

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f api

migrate: env
	$(COMPOSE) up -d --wait db
	$(COMPOSE) run --rm --entrypoint /app/migrate api

seed: env
	$(COMPOSE) up -d --wait db
	$(COMPOSE) run --rm --entrypoint /app/seed api

admin: env
	$(COMPOSE) run --rm --entrypoint /app/admin api $(ARGS)

simulate: env
	$(COMPOSE) run --rm --entrypoint /app/simulate api -api http://api:8787 $(ARGS)

API_BASE_URL ?= http://localhost:8787
wake:
	@./scripts/wake.sh $(API_BASE_URL)

test-db:
	$(COMPOSE) -f docker-compose.test.yml up -d --wait

test-api: test-db
	cd api && TEST_DATABASE_URL='$(TEST_DATABASE_URL)' KAKILIMA_REQUIRE_DB=1 go test -race -count=1 ./...

pwa-install:
	cd pwa && npm ci

vendor-install:
	cd vendor && npm ci

test-pwa:
	cd pwa && npm test

test-vendor:
	cd vendor && npm test

test: test-api test-pwa test-vendor

lint-api:
	cd api && go vet ./... && $(GOLANGCI) run ./...

lint-pwa:
	cd pwa && npm run lint && npm run typecheck

lint-vendor:
	cd vendor && npm run lint && npm run typecheck

lint: lint-api lint-pwa lint-vendor

pwa-dev:
	cd pwa && npm run dev

pwa-build:
	cd pwa && npm run build

check: lint test
all: check
