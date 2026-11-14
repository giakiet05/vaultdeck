-- Challenge cards: open prompts graded by the LLM against a rubric (ADR 0006).
-- The rubric lives in cards.data, so only the type constraint changes.
ALTER TABLE cards DROP CONSTRAINT cards_type_check;
ALTER TABLE cards ADD CONSTRAINT cards_type_check
    CHECK (type IN ('basic', 'cloze', 'mcq', 'reversed', 'challenge'));
