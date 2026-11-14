# 0006. LLM-graded challenge cards alongside self-rated flashcards

- Status: accepted
- Date: 2026-11-14
- Amends: 0002 (review is no longer LLM-free for every card type)

## Context
Most notes are IT/software engineering material: trade-offs, mechanisms, design decisions. Self-rated flashcards (ADR 0002) work for vocabulary and facts, but for conceptual material they have two weaknesses:
- Recognition and "I roughly knew that" self-rating inflate FSRS ratings (illusion of competence).
- They never make the learner *produce* an explanation, apply a concept to a scenario or argue a trade-off, which is what the material is for.

Options considered:
1. **Keep flashcards only, push "understanding/application" difficulty into the prompt.** Cheap, but answers are still self-rated against a short back side.
2. **Separate "study mode" outside FSRS** (free-form chat or quiz with the LLM). Engaging, but no scheduling, so nothing is retained long term, and it duplicates the review UI.
3. **A new card type graded by the LLM against a rubric, scheduled by FSRS like any card.** The learner types an answer; the model compares it with a rubric written at generation time and suggests a rating the learner can override.

## Decision
Option 3. Add a `challenge` card type:
- Generated from notes by the same pipeline. `front` is an open prompt (explain, apply to a scenario, compare, predict/debug), `back` is a reference answer, `data.rubric` holds 2-6 key points a good answer must cover. The user reviews and edits drafts (rubric included) like any other draft.
- Review: `POST /api/review/{id}/grade` sends the typed answer, question, reference answer and rubric to the LLM, which returns a verdict per rubric point (covered / partial / missed), misconceptions and short feedback. The server, not the model, maps that to a suggested FSRS rating so grading stays consistent. The UI pre-selects it; the user still submits the rating through the existing `POST /api/review/{id}`, so FSRS and review logs are unchanged.
- "I don't know" skips the LLM call and reveals the reference answer.
- Review sessions get a mode: `all` (default), `quick` (flashcards only, no LLM, phone-friendly) and `deep` (challenges only).
- Challenge weight defaults to 0, so existing settings and decks behave exactly as before until the user enables it.

The grader is a separate `llm.Grader` interface next to `llm.Client`, so the generation service and its tests do not change, and providers implement both.

## Consequences
- Conceptual notes get effortful, generative practice while FSRS keeps the long-term scheduling.
- Each challenge review costs one LLM call (seconds of latency, tokens). Usage is returned with every grade so it stays visible. Quick mode needs no LLM at all.
- Challenge review needs the server and the LLM provider to be reachable; with no API key, grading returns 503 and quick mode still works.
- Grading against a rubric derived from the user's own note is far more reliable than open-ended judging, but can still be too strict or lenient; the suggested rating is never applied without the user's click.
- Graded answers are not stored (YAGNI). If answer history becomes useful, add nullable `answer`/`feedback` columns to `review_logs`.
