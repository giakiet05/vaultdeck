# ofs — Obsidian Flashcard Server

Self-hosted app that turns your Obsidian notes into flashcards with an LLM and lets you review them with FSRS spaced repetition from any device.

```
Obsidian (plugin) ──push notes──▶ ofs server (Go + Postgres) ──LLM──▶ draft cards
                                        │
                                        └──▶ web UI / phone PWA: approve drafts, review with FSRS
```

- **Server** (Go): stores copies of the selected notes, generates cards, schedules reviews, serves the API and the web UI.
- **Web UI** (React, embedded in the server binary, installable as a PWA): dashboard, decks, drafts, card browser, review, settings.
- **Obsidian plugin** (`plugin/`): pick notes/folders for a deck, push edits, catch up after Obsidian was closed.

Design decisions live in [`docs/adr/`](docs/adr). **Do not expose ofs to the internet**: there is no user login (ADR 0005). Use your LAN or Tailscale.

## Quick start

```sh
cp .env.example .env      # set DATABASE_URL (or use the bundled Postgres) and OPENAI_API_KEY
make up                   # ofs against DATABASE_URL from .env
# or
make up-db                # ofs + bundled Postgres
```

Open `http://<server>:8080`. To try it without an OpenAI key, set `LLM_PROVIDER=fake` (placeholder cards).

### Connect Obsidian

1. In the web UI: **Settings → Obsidian plugin tokens → Create token**. Copy it.
2. Build and install the plugin into your vault:
   ```sh
   make plugin-install VAULT=~/path/to/vault
   ```
   (or copy `plugin/manifest.json` and `plugin/main.js` into `<vault>/.obsidian/plugins/ofs-sync/`).
3. In Obsidian: **Settings → Community plugins** → enable **ofs Flashcards**, then open its settings and fill in the server URL and token.
4. Right-click a note or folder → **Add to ofs deck…** → pick or create a deck.

Using the same vault on several devices? Copy the plugin's **Vault key** to every device so they share deck sources.

### Daily flow

1. Write notes as usual. Edits are pushed a couple of seconds after you stop typing; notes changed while Obsidian was closed are caught up when it opens.
2. A deck with changes shows **needs sync**. Press **Sync** on the deck page: the LLM generates **drafts**.
3. **Review drafts**: edit, regenerate or reject the bad ones, then **Approve all**. When a note changed, its old cards stay reviewable until the new drafts are approved, then they are archived (history kept).
4. **Review** on PC or phone. Keyboard: `Space` reveal, `1`–`4` rate. On Android, open the site in Chrome → *Add to Home screen*.

Add `ofs: false` to a note's frontmatter to exclude it from generation.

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

Mock data: start the server with `OFS_DEV_TOOLS=true`, then use Settings → *Developer* → **Create mock data**. It adds 3 decks (marked "mock") with about 90 days of simulated reviews, so the dashboard charts fill up. **Delete mock data** removes only those decks; decks you created are never touched. Leave the flag off on a real server: without it the `/api/dev/*` routes do not exist.

Web dev server with hot reload (proxies `/api` to a running server on :8080): `cd web && npm install && npm run dev`.

Layout: `cmd/server` (wiring), `internal/<module>` (settings, token, deck, source, card, llm, generation, review, export, devtools; each with store + handler), `internal/platform` (database, httpx, logger), `migrations/`, `web/`, `plugin/`.

## Configuration

| Variable | Default | Description |
|---|---|---|
| `DATABASE_URL` | — (required) | PostgreSQL URL |
| `OPENAI_API_KEY` | — | Enables card generation |
| `OPENAI_BASE_URL` | `https://api.openai.com/v1` | Any OpenAI-compatible server (e.g. Ollama) |
| `OPENAI_MODEL` | `gpt-5-mini` | Default model; Settings → *LLM model override* wins |
| `LLM_PROVIDER` | `openai` | `fake` = offline placeholder cards |
| `GENERATION_WORKERS` | `2` | Decks generated in parallel |
| `OFS_DEV_TOOLS` | `false` | Development only: enables Settings → *Developer* (mock data) |
| `PORT` | `8080` | HTTP port inside the container |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `json` | `json` or `text` |
| `SHUTDOWN_TIMEOUT` | `15s` | Graceful shutdown limit |

Everything else (card types, density, language, daily limits, retention, timezone, excludes) is in the web UI under **Settings**, with per-deck overrides on each deck page.

## Backup

**Settings → Download backup** (or `GET /api/export`) returns one JSON file with decks, sources, note copies, cards and review history. Tokens are never exported. Backing up the Postgres database works too.
