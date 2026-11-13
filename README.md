# ofs — Obsidian Flashcard Server

Self-hosted app that turns Obsidian notes into flashcards with an LLM and lets you review them with FSRS spaced repetition from any device.

- **Server** (Go): stores note copies, generates cards, serves the API and the web UI.
- **Web UI** (React + TS, embedded in the server binary): admin and review.
- **Obsidian plugin** (TS, `plugin/`, coming in Milestone 3): pick notes/folders for a deck and push changes.

Design decisions live in [`docs/adr/`](docs/adr). Do not expose ofs to the internet: there is no user login (see ADR 0005). Use your LAN or Tailscale.

## Run

```sh
cp .env.example .env      # set DATABASE_URL to your Postgres, or leave it and use the bundled one
make up                   # ofs against DATABASE_URL
make up-db                # ofs + bundled Postgres
make logs
```

Open http://localhost:8080. Health check: `GET /api/health`.

## Develop

```sh
make test                 # Go vet + tests (with a throwaway Postgres) and web typecheck + vitest, all in Docker
make web-lock             # refresh web/package-lock.json after editing web/package.json
```

Web dev server with hot reload (proxies `/api` to the Go server on :8080):

```sh
cd web && npm install && npm run dev
```

## Configuration

| Variable | Default | Description |
|---|---|---|
| `DATABASE_URL` | — (required) | PostgreSQL URL |
| `PORT` | `8080` | HTTP port inside the container |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `json` | `json` or `text` |
| `SHUTDOWN_TIMEOUT` | `15s` | graceful shutdown limit |
