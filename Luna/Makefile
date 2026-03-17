# ── Config ────────────────────────────────────────────────────────────────────
MYSQL_USER  ?= root
MYSQL_PASS  ?= secret
MYSQL_DB    ?= taskmanager
COMPOSE     ?= docker-compose

.PHONY: run down test lint migrate fmt tidy

# ── Primary targets ───────────────────────────────────────────────────────────

## run: build images and start all services (app + mysql + redis + prometheus)
run:
	$(COMPOSE) up --build

## down: stop and remove containers, networks, and anonymous volumes
down:
	$(COMPOSE) down -v

## test: run the full test suite with race detection
test:
	go test -race -count=1 ./...

## lint: run golangci-lint (must be installed: https://golangci-lint.run/usage/install/)
lint:
	golangci-lint run ./...

## migrate: apply SQL migration files against the running MySQL container
migrate:
	@echo "==> Applying migrations..."
	@for f in internal/database/migrations/*.sql; do \
		echo "  $$f"; \
		$(COMPOSE) exec -T mysql \
			mysql -u$(MYSQL_USER) -p$(MYSQL_PASS) $(MYSQL_DB) < "$$f"; \
	done
	@echo "==> Done"

# ── Utility targets ───────────────────────────────────────────────────────────

## fmt: format all Go source files
fmt:
	gofmt -s -w .

## tidy: tidy and verify the module graph
tidy:
	go mod tidy
	go mod verify

# ── Help ──────────────────────────────────────────────────────────────────────

help:
	@grep -E '^##' Makefile | sed 's/## //'
