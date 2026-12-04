-- Queries for the "users" table (app/models/user.rb).

-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: GetUserByEmailOrPreferred :one
-- User.instance_for(String): where(email: v).or(where(preferred_email: v)).first
SELECT * FROM users
WHERE email = sqlc.arg(account)::text OR preferred_email = sqlc.arg(account)::text
ORDER BY id
LIMIT 1;

-- name: GetUserByResetPasswordToken :one
SELECT * FROM users WHERE reset_password_token = $1;

-- name: ListTestUsers :many
-- User.test_users: email LIKE 'test\_%@%'
SELECT * FROM users WHERE email LIKE 'test\_%@%' ORDER BY id;

-- name: ListUsersByOrg :many
SELECT * FROM users WHERE org_id = $1 ORDER BY id;

-- name: ListOrgManagers :many
-- Org#managers: users.where(role: 'manager')
SELECT * FROM users WHERE org_id = $1 AND role = 'manager' ORDER BY id;

-- name: CreateUser :one
INSERT INTO users (
    email, encrypted_password, first_name, last_name, preferred_email, phone,
    address, status, status_date, org_id, role, provider, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13
)
RETURNING *;

-- name: UpdateUser :one
UPDATE users SET
    email              = $2,
    encrypted_password = $3,
    first_name         = $4,
    last_name          = $5,
    preferred_email    = $6,
    phone              = $7,
    address            = $8,
    status             = $9,
    status_date        = $10,
    org_id             = $11,
    role               = $12,
    provider           = $13,
    updated_at         = $14
WHERE id = $1
RETURNING *;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = $1;

-- name: UpdateUserTracking :exec
-- Devise::Models::Trackable#update_tracked_fields!
UPDATE users SET
    sign_in_count      = $2,
    last_sign_in_at    = $3,
    current_sign_in_at = $4,
    last_sign_in_ip    = $5,
    current_sign_in_ip = $6,
    updated_at         = $7
WHERE id = $1;

-- name: SetUserResetPasswordToken :exec
-- Devise::Models::Recoverable#set_reset_password_token
UPDATE users SET
    reset_password_token   = $2,
    reset_password_sent_at = $3,
    updated_at             = $4
WHERE id = $1;

-- name: ResetUserPassword :exec
-- Devise::Models::Recoverable#reset_password (clears the reset token).
UPDATE users SET
    encrypted_password     = $2,
    reset_password_token   = NULL,
    reset_password_sent_at = NULL,
    updated_at             = $3
WHERE id = $1;

-- name: SetUserRememberCreatedAt :exec
-- Devise::Models::Rememberable#remember_me! / #forget_me!
UPDATE users SET
    remember_created_at = $2,
    updated_at          = $3
WHERE id = $1;

-- name: CountUserUploads :one
SELECT count(*) FROM uploads WHERE user_id = $1;

-- name: CountUserManifests :one
SELECT count(*) FROM manifests WHERE user_id = $1;

-- name: CountUsers :one
SELECT count(*) FROM users;
