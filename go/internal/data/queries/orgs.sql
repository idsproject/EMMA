-- Read-only queries for the "orgs" table needed by the Auth slice
-- (authorization, inactive-account checks, account form menus). Org
-- maintenance is translated with the Orgs slice.

-- name: GetOrg :one
SELECT * FROM orgs WHERE id = $1;

-- name: ListOrgs :many
SELECT * FROM orgs ORDER BY long_name, id;
