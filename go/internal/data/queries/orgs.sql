-- Queries for the "orgs" table (app/models/org.rb).

-- name: GetOrg :one
SELECT * FROM orgs WHERE id = $1;

-- name: ListOrgs :many
SELECT * FROM orgs ORDER BY id;

-- name: ListOrgsByName :many
-- Org.implicit_order_column = :long_name
SELECT * FROM orgs ORDER BY long_name, id;

-- name: ListOrgsByIDs :many
SELECT * FROM orgs WHERE id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY long_name, id;

-- name: MaxOrgID :one
SELECT coalesce(max(id), 0)::bigint FROM orgs;

-- name: GetOrgByName :one
-- Org.instance_for(String): where(short_name: v).or(where(long_name: v)).first
SELECT * FROM orgs
WHERE short_name = sqlc.arg(name)::text OR long_name = sqlc.arg(name)::text
ORDER BY long_name, id
LIMIT 1;

-- name: CountOrgsByShortName :one
SELECT count(*) FROM orgs WHERE short_name = $1;

-- name: CountOrgsByLongName :one
SELECT count(*) FROM orgs WHERE long_name = $1;

-- name: CreateOrg :one
INSERT INTO orgs (
    short_name, long_name, ip_domain, provider, contact, start_date, status,
    status_date, info, history, ids_school_id, ids_library_id, created_at,
    updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
)
RETURNING *;

-- name: UpdateOrg :one
UPDATE orgs SET
    short_name     = $2,
    long_name      = $3,
    ip_domain      = $4,
    provider       = $5,
    contact        = $6,
    start_date     = $7,
    status         = $8,
    status_date    = $9,
    info           = $10,
    history        = $11,
    ids_school_id  = $12,
    ids_library_id = $13,
    updated_at     = $14
WHERE id = $1
RETURNING *;

-- name: SetOrgContact :exec
-- org.update_columns(contact: ...) (no callbacks, no timestamp change)
UPDATE orgs SET contact = $2 WHERE id = $1;

-- name: DeleteOrg :execrows
DELETE FROM orgs WHERE id = $1;

-- name: SetOrgUsersStatus :exec
-- Org#update_users: users.each { _1.update_column(:status, new_status) }
UPDATE users SET status = $2 WHERE org_id = $1;

-- name: ListOrgUserIDs :many
-- Org#user_ids
SELECT id FROM users WHERE org_id = $1 ORDER BY id;

-- name: ListUsersByIDs :many
-- Org#contacts: User.where(id: contact)
SELECT * FROM users WHERE id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY id;

-- name: CountOrgUploads :one
-- Org#upload_count (uploads through users)
SELECT count(*) FROM uploads INNER JOIN users ON uploads.user_id = users.id
WHERE users.org_id = $1;

-- name: CountOrgManifests :one
-- Org#manifest_count (manifests through users)
SELECT count(*) FROM manifests INNER JOIN users ON manifests.user_id = users.id
WHERE users.org_id = $1;

-- name: ResetOrgsSequence :exec
-- conn.reset_pk_sequence!(Org.table_name)
SELECT setval(pg_get_serial_sequence('orgs', 'id'), coalesce(max(id), 0) + 1, false) FROM orgs;

-- name: ResetUsersSequence :exec
-- conn.reset_pk_sequence!(User.table_name)
SELECT setval(pg_get_serial_sequence('users', 'id'), coalesce(max(id), 0) + 1, false) FROM users;
