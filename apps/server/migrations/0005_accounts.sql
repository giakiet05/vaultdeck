-- A reserved, non-login account holds legacy content until an explicit transfer.
CREATE TABLE users (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 google_sub text UNIQUE,
 email text NOT NULL DEFAULT '',
 name text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO users(id, name) VALUES ('00000000-0000-0000-0000-000000000001', 'Legacy content');

ALTER TABLE decks ADD COLUMN user_id uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000001' REFERENCES users(id);
ALTER TABLE vaults ADD COLUMN name_customized boolean NOT NULL DEFAULT false;
ALTER TABLE vaults ADD COLUMN user_id uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000001' REFERENCES users(id);
ALTER TABLE tokens ADD COLUMN user_id uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000001' REFERENCES users(id);
UPDATE tokens SET revoked_at=COALESCE(revoked_at, now());
DROP INDEX decks_name_key;
CREATE UNIQUE INDEX decks_name_key ON decks(user_id, lower(name));
CREATE INDEX vaults_user_idx ON vaults(user_id);
CREATE INDEX tokens_user_idx ON tokens(user_id);

CREATE TABLE user_settings (
 user_id uuid PRIMARY KEY REFERENCES users(id),
 data jsonb NOT NULL DEFAULT '{}'::jsonb,
 updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO user_settings(user_id, data) SELECT '00000000-0000-0000-0000-000000000001', data FROM settings;

CREATE TABLE sessions (
 token_hash bytea PRIMARY KEY,
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 csrf_token text NOT NULL,
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions(user_id);
CREATE INDEX sessions_expiry_idx ON sessions(expires_at);
CREATE TABLE login_transactions (
 state_hash bytea PRIMARY KEY,
 browser_hash bytea NOT NULL,
 nonce text NOT NULL,
 verifier text NOT NULL,
 expires_at timestamptz NOT NULL
);

-- Enforce ownership compatibility for links even when SQL is issued outside HTTP.
CREATE FUNCTION enforce_content_owner() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE deck_owner uuid; vault_owner uuid;
BEGIN
 SELECT user_id INTO deck_owner FROM decks WHERE id=NEW.deck_id;
 IF TG_TABLE_NAME='deck_sources' THEN
   SELECT user_id INTO vault_owner FROM vaults WHERE id=NEW.vault_id;
 ELSE
   IF NEW.note_id IS NULL THEN RETURN NEW; END IF;
   SELECT v.user_id INTO vault_owner FROM notes n JOIN vaults v ON v.id=n.vault_id WHERE n.id=NEW.note_id;
 END IF;
 IF deck_owner IS DISTINCT FROM vault_owner THEN
   RAISE EXCEPTION 'content ownership mismatch' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER deck_sources_owner BEFORE INSERT OR UPDATE ON deck_sources FOR EACH ROW EXECUTE FUNCTION enforce_content_owner();
CREATE TRIGGER deck_notes_owner BEFORE INSERT OR UPDATE ON deck_notes FOR EACH ROW EXECUTE FUNCTION enforce_content_owner();
CREATE TRIGGER cards_owner BEFORE INSERT OR UPDATE OF deck_id, note_id ON cards FOR EACH ROW EXECUTE FUNCTION enforce_content_owner();
