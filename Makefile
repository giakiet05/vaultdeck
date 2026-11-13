.PHONY: help test test-go test-web test-plugin build up up-db down logs web-lock plugin-lock plugin-install

COMPOSE := docker compose

help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

test: test-go test-web test-plugin ## Run every test suite in Docker

test-go: ## Go vet + unit/integration tests against a throwaway Postgres
	$(COMPOSE) --profile test run --rm go-test
	$(COMPOSE) --profile test rm -sf test-postgres

test-web: ## Web typecheck + vitest
	$(COMPOSE) --profile test run --rm web-test

test-plugin: ## Obsidian plugin typecheck + vitest + production bundle (plugin/main.js)
	$(COMPOSE) --profile test run --rm plugin-test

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

plugin-lock: ## Regenerate plugin/package-lock.json inside a Node container
	docker run --rm -u $$(id -u):$$(id -g) -e HOME=/tmp -v $$(pwd)/plugin:/src -w /src node:26-alpine \
		npm install --package-lock-only --no-audit --no-fund

plugin-install: test-plugin ## Build the plugin and copy it into a vault: make plugin-install VAULT=~/notes
	@test -n "$(VAULT)" || (echo "usage: make plugin-install VAULT=/path/to/vault" && exit 1)
	mkdir -p "$(VAULT)/.obsidian/plugins/ofs-sync"
	cp plugin/manifest.json plugin/main.js "$(VAULT)/.obsidian/plugins/ofs-sync/"
	@echo "Installed. In Obsidian: Settings -> Community plugins -> enable 'ofs Flashcards'."
