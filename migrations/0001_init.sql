-- Initial ofs schema. See the plan's "Data model" section and docs/adr/0001.
-- gen_random_uuid() is built into PostgreSQL 13+.

-- Global configuration: a single JSON document (defaults for decks, FSRS params, ...).
CREATE TABLE settings (
    id         smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    data       jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO settings (id) VALUES (1);

-- Bearer tokens used by clients (the Obsidian plugin). Only the SHA-256 is stored.
CREATE TABLE tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name         text NOT NULL,
    token_hash   bytea NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at   timestamptz
);

-- Obsidian vaults, identified by the vault key the plugin generates.
CREATE TABLE vaults (
    id           uuid PRIMARY KEY,
    name         text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE decks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    -- Per-deck overrides of the global generation/FSRS options; missing keys inherit.
    options     jsonb NOT NULL DEFAULT '{}'::jsonb,
    needs_sync  boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX decks_name_key ON decks (lower(name));

-- What the user selected for a deck: a single note or a folder (recursive).
CREATE TABLE deck_sources (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    deck_id    uuid NOT NULL REFERENCES decks (id) ON DELETE CASCADE,
    vault_id   uuid NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    path       text NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('file', 'folder')),
    exclude    text[] NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (deck_id, vault_id, path)
);

-- Server-side copy of each tracked note, so generation works while the client is offline.
-- Soft-deleted rows keep their id so cards and review history survive.
CREATE TABLE notes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    vault_id   uuid NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    path       text NOT NULL,
    sha256     bytea NOT NULL,
    content    text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX notes_vault_path_key ON notes (vault_id, path) WHERE deleted_at IS NULL;
-- Supports hash-based rename detection during reconcile.
CREATE INDEX notes_vault_sha256_idx ON notes (vault_id, sha256);

-- Membership of notes in decks plus their generation state per deck.
CREATE TABLE deck_notes (
    deck_id               uuid NOT NULL REFERENCES decks (id) ON DELETE CASCADE,
    note_id               uuid NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
    status                text NOT NULL DEFAULT 'new'
                          CHECK (status IN ('new', 'changed', 'unchanged', 'deleted')),
    last_generated_sha256 bytea,
    PRIMARY KEY (deck_id, note_id)
);
CREATE INDEX deck_notes_note_idx ON deck_notes (note_id);

CREATE TABLE cards (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    deck_id        uuid NOT NULL REFERENCES decks (id) ON DELETE CASCADE,
    note_id        uuid REFERENCES notes (id) ON DELETE SET NULL,
    -- Links the two directions of a reversed card.
    pair_id        uuid,
    type           text NOT NULL CHECK (type IN ('basic', 'cloze', 'mcq', 'reversed')),
    front          text NOT NULL,
    back           text NOT NULL,
    -- Type-specific payload: MCQ options/answer, cloze source, alternative phrasings.
    data           jsonb NOT NULL DEFAULT '{}'::jsonb,
    tags           text[] NOT NULL DEFAULT '{}',
    status         text NOT NULL DEFAULT 'draft'
                   CHECK (status IN ('draft', 'active', 'stale', 'archived')),
    -- FSRS scheduling state (mirrors go-fsrs Card).
    fsrs_state     smallint NOT NULL DEFAULT 0,
    due            timestamptz NOT NULL DEFAULT now(),
    stability      double precision NOT NULL DEFAULT 0,
    difficulty     double precision NOT NULL DEFAULT 0,
    elapsed_days   integer NOT NULL DEFAULT 0,
    scheduled_days integer NOT NULL DEFAULT 0,
    reps           integer NOT NULL DEFAULT 0,
    lapses         integer NOT NULL DEFAULT 0,
    last_review    timestamptz,
    -- 'simple' config: notes mix Vietnamese and English, so no language-specific stemming.
    search         tsvector GENERATED ALWAYS AS (to_tsvector('simple', front || ' ' || back)) STORED,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX cards_deck_status_due_idx ON cards (deck_id, status, due);
CREATE INDEX cards_note_idx ON cards (note_id);
CREATE INDEX cards_search_idx ON cards USING gin (search);

CREATE TABLE review_logs (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    card_id      uuid NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
    rating       smallint NOT NULL CHECK (rating BETWEEN 1 AND 4),
    reviewed_at  timestamptz NOT NULL DEFAULT now(),
    state_before jsonb NOT NULL,
    state_after  jsonb NOT NULL
);
CREATE INDEX review_logs_card_idx ON review_logs (card_id);
CREATE INDEX review_logs_reviewed_at_idx ON review_logs (reviewed_at);

CREATE TABLE generation_jobs (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    deck_id       uuid NOT NULL REFERENCES decks (id) ON DELETE CASCADE,
    status        text NOT NULL DEFAULT 'queued'
                  CHECK (status IN ('queued', 'running', 'done', 'failed')),
    notes_total   integer NOT NULL DEFAULT 0,
    notes_done    integer NOT NULL DEFAULT 0,
    cards_created integer NOT NULL DEFAULT 0,
    tokens_in     bigint NOT NULL DEFAULT 0,
    tokens_out    bigint NOT NULL DEFAULT 0,
    error         text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    started_at    timestamptz,
    finished_at   timestamptz
);
CREATE INDEX generation_jobs_deck_idx ON generation_jobs (deck_id, created_at DESC);
