-- Queries for the "enrollments" table (app/models/enrollment.rb).

-- name: GetEnrollment :one
SELECT * FROM enrollments WHERE id = $1;

-- name: ListEnrollments :many
-- Enrollment.implicit_order_column = :created_at
SELECT * FROM enrollments ORDER BY created_at, id;

-- name: ListEnrollmentsByName :many
-- items_menu sort: { long_name: :asc }
SELECT * FROM enrollments ORDER BY long_name, id;

-- name: ListEnrollmentsByIDs :many
SELECT * FROM enrollments WHERE id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY created_at, id;

-- name: GetEnrollmentByName :one
SELECT * FROM enrollments
WHERE short_name = sqlc.arg(name)::text OR long_name = sqlc.arg(name)::text
ORDER BY created_at, id
LIMIT 1;

-- name: CountEnrollmentsByShortName :one
SELECT count(*) FROM enrollments WHERE short_name = $1;

-- name: CountEnrollmentsByLongName :one
SELECT count(*) FROM enrollments WHERE long_name = $1;

-- name: MaxEnrollmentID :one
SELECT coalesce(max(id), 0)::bigint FROM enrollments;

-- name: CreateEnrollment :one
INSERT INTO enrollments (
    short_name, long_name, ip_domain, org_users, request_notes, admin_notes,
    created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $7
)
RETURNING *;

-- name: UpdateEnrollment :one
UPDATE enrollments SET
    short_name    = $2,
    long_name     = $3,
    ip_domain     = $4,
    org_users     = $5,
    request_notes = $6,
    admin_notes   = $7,
    updated_at    = $8
WHERE id = $1
RETURNING *;

-- name: DeleteEnrollment :execrows
DELETE FROM enrollments WHERE id = $1;
