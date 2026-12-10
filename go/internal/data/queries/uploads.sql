-- Upload (app/models/upload.rb).

-- name: GetUpload :one
SELECT * FROM uploads WHERE id = $1;

-- name: LatestUploadForSID :one
-- Upload.latest_for_sid: the latest record (created_at) for a submission id.
SELECT * FROM uploads WHERE submission_id = $1
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: MaxUploadID :one
SELECT coalesce(max(id), 0)::bigint FROM uploads;

-- name: CreateUpload :one
INSERT INTO uploads (file_data, emma_data, user_id, repository, submission_id, fmt, ext, state,
    created_at, updated_at, phase, edit_state, edit_user, edit_file_data, edit_emma_data, edited_at,
    review_user, review_success, review_comment, reviewed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
RETURNING *;

-- name: UpdateUpload :one
UPDATE uploads SET file_data = $2, emma_data = $3, user_id = $4, repository = $5, submission_id = $6,
    fmt = $7, ext = $8, state = $9, created_at = $10, updated_at = $11, phase = $12, edit_state = $13,
    edit_user = $14, edit_file_data = $15, edit_emma_data = $16, edited_at = $17, review_user = $18,
    review_success = $19, review_comment = $20, reviewed_at = $21
WHERE id = $1
RETURNING *;

-- name: DeleteUpload :execrows
DELETE FROM uploads WHERE id = $1;

-- name: SetNullUploadStates :execrows
-- UploadConcern#update_null_state_records.
UPDATE uploads SET state = $1 WHERE state IS NULL;
