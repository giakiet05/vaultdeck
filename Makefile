.PHONY: help test test-go test-web build up up-db down logs web-lock clean-test

COMPOSE := docker compose

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

test: test-go test-web ## Run every test suite in Docker

test-go: ## Go vet + unit/integration tests against a throwaway Postgres
	$(COMPOSE) --profile test run --rm go-test
	$(COMPOSE) --profile test rm -sf test-postgres

test-web: ## Web typecheck + vitest
	$(COMPOSE) --profile test run --rm web-test

build: ## Build the server image (web UI embedded)
	$(COMPOSE) build ofs

up: ## Start ofs against DATABASE_URL from .env
	$(COMPOSE) up -d --build ofs

up-db: ## Start ofs with the bundled Postgres
	COMPOSE_PROFILES=db $(COMPOSE) up -d --build

down: ## Stop everything
	$(COMPOSE) --profile db --profile test down

logs: ## Follow ofs logs
	$(COMPOSE) logs -f ofs

web-lock: ## Regenerate web/package-lock.json inside a Node container
	docker run --rm -u $$(id -u):$$(id -g) -e HOME=/tmp -v $$(pwd)/web:/src -w /src node:26-alpine \
		npm install --package-lock-only --no-audit --no-fund
