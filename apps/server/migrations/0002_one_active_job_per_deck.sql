-- At most one queued/running generation job per deck, so two "Sync" clicks
-- cannot generate the same drafts twice.
CREATE UNIQUE INDEX generation_jobs_one_active_per_deck
    ON generation_jobs (deck_id) WHERE status IN ('queued', 'running');
