GO ?= go
MIGRATE ?= migrate
MIGRATIONS_DIR ?= internal/database/migrations

.PHONY: run build test lint migrate-up migrate-down seed-admin cleanup-tokens cleanup-refresh-tokens

run: build
	./bin/api

build:
	$(GO) build -o bin/api ./cmd/api

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...

migrate-up migrate-down:
ifeq ($(wildcard $(MIGRATIONS_DIR)/*.up.sql),)
	@printf '%s\n' 'No SQL migrations exist yet.'
else
	@: "$${DATABASE_URL:?export DATABASE_URL before running migrations}"
	@$(MIGRATE) -path "$(MIGRATIONS_DIR)" -database "$$DATABASE_URL" $(if $(filter migrate-up,$@),up,down 1)
endif

seed-admin:
	$(GO) run ./cmd/seed-admin

cleanup-tokens:
	$(GO) run ./cmd/cleanup-tokens

cleanup-refresh-tokens: cleanup-tokens
