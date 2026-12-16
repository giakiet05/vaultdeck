-- Development mock data: only decks flagged here may be bulk-deleted by the dev tools
-- endpoint; their cards and review logs go with them via ON DELETE CASCADE.
ALTER TABLE decks ADD COLUMN is_mock boolean NOT NULL DEFAULT false;
