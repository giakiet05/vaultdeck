# 0003. Pluggable LLM provider, OpenAI first

- Status: accepted
- Date: 2026-11-13

## Context
Cards are generated from note content by an LLM. The maintainer already pays for and uses the OpenAI API. Local models (Ollama) or other providers may be wanted later.

## Decision
- Generation depends on an `LLM` interface; OpenAI is the first implementation.
- The OpenAI client is a thin `net/http` call (one endpoint) rather than the SDK.
- Responses use Structured Outputs with a JSON schema, so the model returns typed cards that are validated before becoming drafts.
- The API key comes from the environment only and is never stored in the database or shown in the UI.

## Consequences
- Adding a provider means one new implementation of the interface.
- Without an SDK we maintain the request/response types ourselves; the surface is small.
- Generated cards always land as drafts, so model mistakes are caught before review.
