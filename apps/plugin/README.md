# VaultDeck — Obsidian plugin

Sends the notes and folders you select to your self-hosted VaultDeck server, which turns them into spaced-repetition flashcards.

- Right-click a note or folder → **Add to VaultDeck deck…**, or run **VaultDeck: Add current note to deck**.
- Edits are uploaded after a short delay; deletes and renames are mirrored (renames keep card history).
- On startup the plugin reconciles hashes with the server, catching changes made while Obsidian was closed.
- Failed uploads are queued in `data.json` and retried with backoff. The status bar shows `synced`, `N pending` or `offline`; click it to resync.

Settings: server URL, token (created in the VaultDeck web UI), vault key (copy it to other devices using the same vault), upload delay.

Sign into the web UI with Google before creating a token. Tokens belong to that
account and only access its decks and vaults. After upgrading from the anonymous
server, transfer legacy data using the administrator command and replace old tokens;
keep the existing vault key. Authentication failures preserve pending uploads and
show an error until the connection is repaired. Web logout does not revoke plugin tokens.

Build: `make test-plugin` from the repository root (produces `main.js`), then `make plugin-install VAULT=/path/to/vault`.
