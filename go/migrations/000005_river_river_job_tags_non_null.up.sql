-- River main-line migration 003 (river_job_tags_non_null), copied from
-- github.com/riverqueue/river/riverdriver/riverpgxv5@v0.51.2 migration/main/003_river_job_tags_non_null.up.sql
-- with the "/* TEMPLATE: schema */" placeholder removed (default search_path).
-- Replaces the good_job tables of db/schema.rb.

ALTER TABLE river_job ALTER COLUMN tags SET DEFAULT '{}';
UPDATE river_job SET tags = '{}' WHERE tags IS NULL;
ALTER TABLE river_job ALTER COLUMN tags SET NOT NULL;
