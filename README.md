# VaultDeck

Self-hosted app that turns your Obsidian notes into flashcards with an LLM and lets you review them with FSRS spaced repetition from any device.

```
Obsidian (plugin) ──push notes──▶ VaultDeck server (Go + Postgres) ──LLM──▶ draft cards
                                        │
                                        └──▶ web UI / phone PWA: approve drafts, review with FSRS
```

- **Server** (`apps/server`, Go): stores copies of the selected notes, generates cards, schedules reviews, serves the HTTP API.
- **Web UI** (`apps/web`, React + Vite + Nginx, installable as a PWA): dashboard, decks, drafts, card browser, review, vaults, settings.
- **Obsidian plugin** (`apps/plugin`): pick notes/folders for a deck, push edits, catch up after Obsidian was closed.

Design decisions live in [`docs/adr/`](docs/adr). Web access uses Google sign-in, restricted to explicitly allowed accounts. Each account owns its vaults, decks, preferences, and review history. See [authentication setup and migration](docs/authentication.md) before upgrading an existing installation.

## Quick start

```sh
cp deploy/.env.example deploy/.env   # set DATABASE_URL (or use the bundled Postgres) and OPENAI_API_KEY
make up                              # VaultDeck against DATABASE_URL from deploy/.env
# or
make up-db                           # VaultDeck + bundled Postgres
```

Configure Google sign-in using [the setup guide](docs/authentication.md), then open `WEB_ORIGIN`. Private APIs remain locked until sign-in is configured (or `APP_MODE=dev` with `DEV_AUTH_DISABLED=true` for local dev). To try generation without an OpenAI key, set `LLM_PROVIDER=fake` (placeholder cards).

### Connect Obsidian

1. Sign into the web UI with Google, then open **Settings → Obsidian plugin tokens → Create token**. Copy it.
2. Build and install the plugin into your vault:
   ```sh
   make plugin-install VAULT=~/path/to/vault
   ```
   (or copy `apps/plugin/manifest.json` and `apps/plugin/main.js` into `<vault>/.obsidian/plugins/vaultdeck-sync/`).
3. In Obsidian: **Settings → Community plugins** → enable **VaultDeck**, then open its settings and fill in the server URL and token.
4. Right-click a note or folder → **Add to VaultDeck deck…** → pick or create a deck.

Using the same vault on several devices? Copy the plugin's **Vault key** to every device so they share deck sources.

### Daily flow

1. Write notes as usual. Edits are pushed a couple of seconds after you stop typing; notes changed while Obsidian was closed are caught up when it opens.
2. A deck with changes shows **needs sync**. Press **Sync** on the deck page: the LLM generates **drafts**.
3. **Review drafts**: edit, regenerate or reject the bad ones, then **Approve all**. When a note changed, its old cards stay reviewable until the new drafts are approved, then they are archived (history kept).
4. **Review** on PC or phone. Keyboard: `Space` reveal, `1`–`4` rate. On Android, open the site in Chrome → *Add to Home screen*.

Add `vaultdeck: false` to a note's frontmatter to exclude it from generation.

### Challenge cards (written answers graded by the LLM)

Flashcards are good for terms and facts. For mechanisms and trade-offs, enable the **Challenge** type in a deck's options (Settings tab → card types) and Sync. Challenges are open questions (explain, apply to a scenario, compare, predict what breaks) with a reference answer and 2-6 key points you can edit in Drafts.

In **Review**, type your answer and press **Check answer** (`Ctrl+Enter`). The LLM marks each key point covered / partial / missed, lists anything wrong, and the server suggests a rating, which you can override. **I don't know** shows the answer without an LLM call. Modes: **All**, **Quick** (flashcards only, no LLM, good on the phone) and **Deep** (challenges only). Each graded answer costs one LLM call; token usage is shown under the result. See [ADR 0006](docs/adr/0006-llm-graded-challenge-cards.md).

## Develop

```sh
make test          # Go (vet + race + Postgres integration), web and plugin suites, all in Docker
make test-go       # only Go
make test-web      # only web
make test-plugin   # only plugin (also builds plugin/main.js)
make web-lock      # refresh web/package-lock.json after editing web/package.json
make plugin-lock   # same for the plugin
```

Mock-data generation is available in development mode (`APP_MODE=dev`) from **Settings → Developer**. Production deployments (`APP_MODE=prod`) do not mount `/api/dev/*`.

Web dev server with hot reload (proxies `/api` to a running server on :8080): `cd apps/web && npm install && npm run dev`.

Layout: `apps/server/` (`cmd/server`, `internal/<module>`, `migrations/`), `apps/web/`, `apps/plugin/`, `deploy/`.

## Configuration

| Variable | Default | Description |
|---|---|---|
| `APP_URL` | `http://localhost:8080` | Canonical browser origin; HTTPS required outside loopback development |
| `GOOGLE_CLIENT_ID` | — | Google OAuth Web application client ID |
| `GOOGLE_CLIENT_SECRET` | — | Server-side Google client secret |
| `AUTH_ALLOWED_EMAILS` | — | Comma-separated verified Google email addresses allowed to sign in |
| `DATABASE_URL` | — (required) | PostgreSQL URL |
| `OPENAI_API_KEY` | — | Enables card generation |
| `OPENAI_BASE_URL` | `https://api.openai.com/v1` | Any OpenAI-compatible server (e.g. Ollama) |
| `OPENAI_MODEL` | `gpt-5-mini` | Default model; Settings → *LLM model override* wins |
| `LLM_PROVIDER` | `openai` | `fake` = offline placeholder cards |
| `GENERATION_WORKERS` | `2` | Decks generated in parallel |
| `APP_MODE` | `prod` | `prod` or `dev` (enables Settings → Developer mock tools) |
| `TAG` | `dev` | Release tag displayed in the UI footer and `/api/health` |
| `PORT` | `8080` | HTTP port inside the container |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `json` | `json` or `text` |
| `SHUTDOWN_TIMEOUT` | `15s` | Graceful shutdown limit |

Everything else (card types, density, language, daily limits, retention, timezone, excludes) is in the web UI under **Settings**, with per-deck overrides on each deck page.

## Backup

**Settings → Download backup** (or `GET /api/export`) returns one JSON file with the signed-in account's decks, sources, note copies, cards, preferences and review history (format version 2). Tokens are never exported. Backing up the Postgres database works too.
