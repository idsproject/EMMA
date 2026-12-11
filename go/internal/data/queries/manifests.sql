-- Manifest (app/models/manifest.rb).

-- name: GetManifest :one
SELECT * FROM manifests WHERE id = $1;

-- name: CreateManifest :one
INSERT INTO manifests (name, user_id, created_at, updated_at)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateManifest :one
UPDATE manifests SET name = $2, user_id = $3, updated_at = $4
WHERE id = $1
RETURNING *;

-- name: DeleteManifest :execrows
DELETE FROM manifests WHERE id = $1;

-- name: ManifestItemCounts :one
-- Manifest::ItemMethods counts (item_count, saved_item_count, ...).
SELECT
    count(*) FILTER (WHERE deleting IS NOT TRUE)::bigint AS active,
    count(*) FILTER (WHERE deleting IS NOT TRUE AND last_saved >= updated_at)::bigint AS saved,
    count(*) FILTER (WHERE deleting IS NOT TRUE AND (last_saved IS NULL OR last_saved < updated_at))::bigint AS pending,
    count(*) FILTER (WHERE last_saved >= updated_at)::bigint AS completed,
    count(*) FILTER (WHERE last_saved < updated_at)::bigint AS unsaved,
    count(*) FILTER (WHERE last_saved IS NULL)::bigint AS never_saved,
    count(*) FILTER (WHERE last_saved IS NULL OR last_saved < updated_at)::bigint AS incomplete,
    count(*) FILTER (WHERE deleting = true)::bigint AS to_delete
FROM manifest_items WHERE manifest_id = $1;

-- JobResult (app/models/job_result.rb).

-- name: CreateJobResult :one
INSERT INTO job_results (active_job_id, output, error, diagnostic, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateJobResult :exec
UPDATE job_results SET output = $2, error = $3, diagnostic = $4, updated_at = $5
WHERE id = $1;

-- name: JobResultsFor :many
SELECT * FROM job_results WHERE active_job_id = $1 ORDER BY id;
