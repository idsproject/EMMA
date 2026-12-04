-- River main-line migration 008 (job_id_autoincrement), copied from
-- github.com/riverqueue/river/riverdriver/riverpgxv5@v0.51.2 migration/main/008_job_id_autoincrement.down.sql
-- with the "/* TEMPLATE: schema */" placeholder removed (default search_path).
-- Replaces the good_job tables of db/schema.rb.

-- No-op. Postgres sequences already prevent automatically generated job IDs
-- from being reused.
SELECT 1;
