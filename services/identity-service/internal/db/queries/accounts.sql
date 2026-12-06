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
RETURNING id, email, password_hash, full_name, status, created_at, updated_at;

-- name: GetAccountByEmail :one
SELECT id, email, password_hash, full_name, status, created_at, updated_at
FROM accounts
WHERE LOWER(email) = LOWER(TRIM(sqlc.arg(email)::text))
LIMIT 1;

-- name: GetAccountByID :one
SELECT id, email, password_hash, full_name, status, created_at, updated_at
FROM accounts
WHERE id = $1
LIMIT 1;

-- name: ListRoles :many
SELECT id, code, description
FROM roles
ORDER BY code ASC;
