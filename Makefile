.PHONY: help test test-go test-web test-plugin build up up-db down logs web-lock plugin-lock plugin-install

COMPOSE := docker compose -f deploy/compose.yaml -f deploy/compose.override.yaml -f deploy/compose.dev.yaml

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-14s %s\n", $$1, $$2}'

test: test-go test-web test-plugin ## Run every test suite in Docker

test-go: ## Go vet + unit/integration tests against a throwaway Postgres
	$(COMPOSE) --profile test run --rm go-test
	$(COMPOSE) --profile test rm -sf test-postgres

test-web: ## Web typecheck + vitest
	$(COMPOSE) --profile test run --rm web-test

test-plugin: ## Obsidian plugin typecheck + vitest + production bundle (apps/plugin/main.js)
	$(COMPOSE) --profile test run --rm plugin-test

build: ## Build the separate API server and Web UI images
	$(COMPOSE) build server web

up: ## Start server + web against DATABASE_URL from deploy/.env
	$(COMPOSE) up -d --build server web

up-db: ## Start server + web with the bundled Postgres
	COMPOSE_PROFILES=db $(COMPOSE) up -d --build

down: ## Stop everything
	$(COMPOSE) --profile db --profile test down

logs: ## Follow server and web logs
	$(COMPOSE) logs -f server web

web-lock: ## Regenerate apps/web/package-lock.json inside a Node container
	docker run --rm -u $$(id -u):$$(id -g) -e HOME=/tmp -v $$(pwd)/apps/web:/src -w /src node:26-alpine \
		npm install --package-lock-only --no-audit --no-fund

plugin-lock: ## Regenerate apps/plugin/package-lock.json inside a Node container
	docker run --rm -u $$(id -u):$$(id -g) -e HOME=/tmp -v $$(pwd)/apps/plugin:/src -w /src node:26-alpine \
		npm install --package-lock-only --no-audit --no-fund

plugin-install: test-plugin ## Build the plugin and copy it into a vault: make plugin-install VAULT=~/notes
	@test -n "$(VAULT)" || (echo "usage: make plugin-install VAULT=/path/to/vault" && exit 1)
	mkdir -p "$(VAULT)/.obsidian/plugins/vaultdeck-sync"
	cp apps/plugin/manifest.json apps/plugin/main.js "$(VAULT)/.obsidian/plugins/vaultdeck-sync/"
	@echo "Installed. In Obsidian: Settings -> Community plugins -> enable 'VaultDeck'."
