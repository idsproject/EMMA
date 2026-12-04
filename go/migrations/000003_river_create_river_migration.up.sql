-- River main-line migration 001 (create_river_migration), copied from
-- github.com/riverqueue/river/riverdriver/riverpgxv5@v0.51.2 migration/main/001_create_river_migration.up.sql
-- with the "/* TEMPLATE: schema */" placeholder removed (default search_path).
-- Replaces the good_job tables of db/schema.rb.

CREATE TABLE river_migration(
  id bigserial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT NOW(),
  version bigint NOT NULL,
  CONSTRAINT version CHECK (version >= 1)
);

CREATE UNIQUE INDEX ON river_migration USING btree(version);