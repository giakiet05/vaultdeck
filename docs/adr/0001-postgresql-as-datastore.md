# 0001. PostgreSQL as the only datastore

- Status: accepted
- Date: 2026-11-13

## Context
ofs stores decks, note copies, cards, FSRS state, review logs and generation jobs. It is a single-user, self-hosted app. Generation workers and the web UI write concurrently. The maintainer already runs PostgreSQL (with backups) on the homeserver.

## Options
1. **SQLite** (embedded, pure Go driver): zero operations, backup = copy one file. Single writer; fewer types.
2. **PostgreSQL**: needs a running server. Proper concurrent writes, `jsonb`, `timestamptz`, `uuid`, built-in full-text search.

## Decision
PostgreSQL via `pgx/v5`, hand-written SQL, forward-only embedded migrations applied at startup under an advisory lock.

## Consequences
- The maintainer reuses the existing homeserver instance at no extra operational cost.
- Other self-hosters get a bundled `postgres` service (`compose` profile `db`).
- Integration tests need a real Postgres; it runs as a throwaway container (`make test`), one schema per test.
- Repositories stay behind interfaces, so switching stores later stays contained.
