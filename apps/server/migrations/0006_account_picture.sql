-- Store the verified Google profile picture for avatar rendering in existing sessions.
ALTER TABLE users ADD COLUMN picture text NOT NULL DEFAULT '';
