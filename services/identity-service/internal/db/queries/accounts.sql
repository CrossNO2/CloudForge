-- name: CreateAccount :one
INSERT INTO accounts (
    id,
    email,
    password_hash,
    full_name,
    status
) VALUES (
    $1,
    LOWER(TRIM(sqlc.arg(email)::text)),
    $2,
    $3,
    $4
)
RETURNING id, email, password_hash, full_name, status, created_at, updated_at, failed_login_attempts, locked_until;

-- name: GetAccountByEmail :one
SELECT id, email, password_hash, full_name, status, created_at, updated_at, failed_login_attempts, locked_until
FROM accounts
WHERE LOWER(email) = LOWER(TRIM(sqlc.arg(email)::text))
LIMIT 1;

-- name: GetAccountByID :one
SELECT id, email, password_hash, full_name, status, created_at, updated_at, failed_login_attempts, locked_until
FROM accounts
WHERE id = $1
LIMIT 1;

-- name: RecordFailedLogin :one
UPDATE accounts
SET failed_login_attempts = failed_login_attempts + 1,
    locked_until = CASE
        WHEN failed_login_attempts + 1 >= sqlc.arg(max_attempts)::int THEN sqlc.arg(lock_until)::timestamptz
        ELSE locked_until
    END,
    updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING id, failed_login_attempts, locked_until;

-- name: ResetFailedLogin :exec
UPDATE accounts
SET failed_login_attempts = 0,
    locked_until = NULL,
    updated_at = NOW()
WHERE id = $1
  AND (failed_login_attempts <> 0 OR locked_until IS NOT NULL);

-- name: CountSuperAdmins :one
SELECT COUNT(*)::bigint
FROM account_club_roles acr
INNER JOIN roles r ON r.id = acr.role_id
WHERE r.code = 'SUPER_ADMIN'
  AND acr.revoked_at IS NULL;

-- name: ListRoles :many
SELECT id, code, description, is_login_allowed
FROM roles
ORDER BY code ASC;
