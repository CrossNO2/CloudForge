-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (
    id,
    account_id,
    token_family_id,
    token_hash,
    expires_at
) VALUES (
    $1,
    $2,
    $3,
    $4,
    $5
)
RETURNING id, account_id, token_family_id, token_hash, expires_at, revoked_at, replaced_by_id, created_at;

-- name: GetRefreshTokenByHash :one
SELECT id, account_id, token_family_id, token_hash, expires_at, revoked_at, replaced_by_id, created_at
FROM refresh_tokens
WHERE token_hash = $1
LIMIT 1;

-- name: GetRefreshTokenByHashForUpdate :one
SELECT id, account_id, token_family_id, token_hash, expires_at, revoked_at, replaced_by_id, created_at
FROM refresh_tokens
WHERE token_hash = $1
LIMIT 1
FOR UPDATE;

-- name: RevokeRefreshTokenWithReplacement :execrows
UPDATE refresh_tokens
SET revoked_at = NOW(),
    replaced_by_id = $2
WHERE id = $1
  AND revoked_at IS NULL;

-- name: RevokeRefreshTokenByHash :execrows
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE token_hash = $1
  AND account_id = $2
  AND revoked_at IS NULL;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE token_family_id = $1
  AND revoked_at IS NULL;

-- name: RevokeAllRefreshTokensForAccount :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE account_id = $1
  AND revoked_at IS NULL;
