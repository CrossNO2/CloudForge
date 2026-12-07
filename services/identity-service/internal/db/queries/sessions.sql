-- name: CreateAccountSession :one
INSERT INTO account_sessions (
    id,
    account_id,
    token_family_id,
    user_agent,
    ip_address
) VALUES (
    $1,
    $2,
    $3,
    $4,
    $5
)
RETURNING id, account_id, token_family_id, user_agent, ip_address, revoked_at, created_at, last_seen_at;

-- name: TouchAccountSession :exec
UPDATE account_sessions
SET last_seen_at = NOW()
WHERE token_family_id = $1
  AND revoked_at IS NULL;

-- name: RevokeAccountSessionByFamily :exec
UPDATE account_sessions
SET revoked_at = NOW()
WHERE token_family_id = $1
  AND revoked_at IS NULL;

-- name: RevokeAllAccountSessions :exec
UPDATE account_sessions
SET revoked_at = NOW()
WHERE account_id = $1
  AND revoked_at IS NULL;
