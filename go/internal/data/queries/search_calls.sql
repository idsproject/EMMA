-- SearchCall (app/models/search_call.rb). Rows are ordered by the implicit
-- order column (created_at), then id.

-- name: CreateSearchCall :one
INSERT INTO search_calls (query, filter, sort, page, result, user_id, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetSearchCall :one
SELECT * FROM search_calls WHERE id = $1;

-- name: ListSearchCalls :many
SELECT * FROM search_calls
ORDER BY created_at NULLS FIRST, id
LIMIT sqlc.narg('lim')::bigint OFFSET sqlc.arg('off')::bigint;

-- name: CountSearchCalls :one
SELECT count(*) FROM search_calls;

-- name: ListSearchCallsMatching :many
-- SearchCall.matching(*terms, columns: JSON_COLUMNS, type: :json): a
-- partial (case-insensitive) match on the JSON columns as text. The
-- pattern is always a bind parameter.
SELECT * FROM search_calls
WHERE query::text ILIKE sqlc.arg('pattern')::text
   OR filter::text ILIKE sqlc.arg('pattern')::text
   OR sort::text ILIKE sqlc.arg('pattern')::text
   OR page::text ILIKE sqlc.arg('pattern')::text
   OR result::text ILIKE sqlc.arg('pattern')::text
ORDER BY created_at NULLS FIRST, id
LIMIT sqlc.narg('lim')::bigint OFFSET sqlc.arg('off')::bigint;

-- name: CountSearchCallsMatching :one
SELECT count(*) FROM search_calls
WHERE query::text ILIKE sqlc.arg('pattern')::text
   OR filter::text ILIKE sqlc.arg('pattern')::text
   OR sort::text ILIKE sqlc.arg('pattern')::text
   OR page::text ILIKE sqlc.arg('pattern')::text
   OR result::text ILIKE sqlc.arg('pattern')::text;
