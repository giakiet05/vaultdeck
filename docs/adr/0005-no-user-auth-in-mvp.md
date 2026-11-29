# 0005. No user authentication in the MVP

- Status: superseded by [ADR 0007](0007-google-accounts-and-vault-ownership.md)
- Date: 2026-11-13

## Context
ofs is self-hosted for one person (possibly a few trusted people) on a home network. It is not a SaaS product in the MVP.

## Decision
- The web UI has no login.
- Clients that write data (the Obsidian plugin) authenticate with revocable bearer tokens created in the web UI; only their SHA-256 is stored.
- ofs must only be reachable on the LAN or through a VPN such as Tailscale. It must never be exposed directly to the internet.

## Consequences
- Anyone who can reach the web UI can read and change all data, hence the network restriction.
- User accounts and sessions can be added later without changing the data model of decks and cards.
