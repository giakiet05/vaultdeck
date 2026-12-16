# CI contract (github.com/giakiet05/ci-templates): `lint` and `test`, optional `test-integration`.

PG_TEST_CONTAINER := vaultdeck-server-pg-test
PG_TEST_PORT := 5439

.PHONY: lint test test-integration

## lint: static checks with go vet
lint:
	go vet ./...

## test: unit tests with the race detector (Postgres tests skip without TEST_DATABASE_URL)
test:
	go test -race -count=1 ./...

## test-integration: full suite against a disposable Postgres 18 container
test-integration:
	docker run --detach --rm --name $(PG_TEST_CONTAINER) \
		-e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test \
		-p 127.0.0.1:$(PG_TEST_PORT):5432 postgres:18-alpine >/dev/null
	trap 'docker stop $(PG_TEST_CONTAINER) >/dev/null' EXIT; \
	for attempt in $$(seq 1 30); do \
		docker exec $(PG_TEST_CONTAINER) pg_isready -U test -d test >/dev/null 2>&1 && break; \
		sleep 1; \
	done; \
	TEST_DATABASE_URL="postgres://test:test@127.0.0.1:$(PG_TEST_PORT)/test?sslmode=disable" go test -race -count=1 ./...
