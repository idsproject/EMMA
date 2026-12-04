-- River main-line migration 001 (create_river_migration), copied from
-- github.com/riverqueue/river/riverdriver/riverpgxv5@v0.51.2 migration/main/001_create_river_migration.down.sql
-- with the "/* TEMPLATE: schema */" placeholder removed (default search_path).
-- Replaces the good_job tables of db/schema.rb.

DROP TABLE river_migration;