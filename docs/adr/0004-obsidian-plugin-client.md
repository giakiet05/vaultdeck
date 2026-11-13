# 0004. Obsidian plugin with one-way ingest REST as the client

- Status: accepted
- Date: 2026-11-13

## Context
The server runs on the homeserver; the notes live on the maintainer's laptop. Almost all study material is in Obsidian vaults. Real-time sync is not required: catching up when Obsidian opens is fine (notes are sometimes written into the vault while Obsidian is closed).

## Options
1. **Syncthing to the homeserver**: near real-time, but adds infrastructure every self-hoster must run, needs an extra step to share each new folder, and syncing whole trees wastes disk.
2. **Generic local agent** (Go binary, any folder): needs a two-way WebSocket so the web UI can browse the laptop, a file watcher, an allowed-roots security guard and a systemd service.
3. **Manual upload**: simple, but no updates when notes change.
4. **Server on the laptop, UI on the homeserver**: cards and review history would live on the laptop, so reviewing on the phone needs the laptop online.
5. **Obsidian plugin**: picking happens in Obsidian's own file tree; vault events (modify/create/delete/rename) come for free; it only sees the vault; renames keep identity.

## Decision
Option 5. The plugin pushes to a client-agnostic ingest API (`sources`, `files`, `rename`, `reconcile`) over plain REST with a bearer token. The server never calls the client. On startup the plugin reconciles hashes; the server detects renames done outside Obsidian by matching hashes.

## Consequences
- Much smaller MVP: no WebSocket, watcher, path guard or extra binary.
- Scope is limited to Obsidian vaults; a folder agent can be added later against the same ingest API.
- Changes made while Obsidian is closed reach the server when it next opens.
