-- Server-side session storage for github.com/alexedwards/scs/v2 (postgresstore).
--
-- Replaces the activerecord-session_store "sessions" table of db/schema.rb with
-- the schema that scs postgresstore requires.  There is no session data to
-- migrate.

CREATE TABLE IF NOT EXISTS sessions (
    token   TEXT PRIMARY KEY,
    data    BYTEA NOT NULL,
    expiry  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions (expiry);
