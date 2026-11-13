# 0002. Built-in review with FSRS instead of a third-party flashcard platform

- Status: accepted
- Date: 2026-11-13

## Context
The original idea was to generate cards and push them to Mochi or Anki, to avoid building scheduling and a review UI. Findings:
- Mochi's API requires a paid Pro plan, and Mochi is not open source.
- Anki is FOSS but has no cloud API. Writing cards needs AnkiConnect (desktop Anki must be running) or Anki's Python library plus a self-hosted sync server: a second runtime and several moving parts.
- FSRS, the scheduler Anki uses, has an official Go library (`go-fsrs`), so scheduling is a function call, not an algorithm to implement.
- ofs already needs a web UI (admin); a responsive review page, installable as a PWA, covers PC and Android with one codebase.

## Decision
Cards live in ofs and are reviewed in the ofs web UI. Scheduling uses `go-fsrs`. No third-party platform in the MVP.

## Consequences
- One self-contained, fully FOSS app; no paid subscriptions or extra services.
- ofs owns the review UX, data and backups; it will be less polished than Anki at first.
- Offline review is not in the MVP.
- An Anki export can be added later as an escape hatch.

## Addendum (implementation)
- The PWA uses a hand-written `manifest.webmanifest` and a small network-first service worker (`web/public/sw.js`) instead of `vite-plugin-pwa`, avoiding the Workbox dependency tree. API calls are never cached, so review data is always fresh.
