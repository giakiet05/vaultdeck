# CI contract (github.com/giakiet05/ci-templates): `lint` and `test`, optional `ci-setup`.

.PHONY: ci-setup lint test

## ci-setup: install locked dependencies once before lint and test
ci-setup:
	npm ci --ignore-scripts --no-fund

## lint: TypeScript type check
lint:
	npm run typecheck

## test: unit and component tests
test:
	npm test
