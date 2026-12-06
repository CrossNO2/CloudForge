-- name: ListActiveAccountRoles :many
SELECT
    acr.id,
    r.code AS role_code,
    acr.club_id,
    acr.department_id
FROM account_club_roles acr
INNER JOIN roles r ON r.id = acr.role_id
WHERE acr.account_id = $1
  AND acr.revoked_at IS NULL
ORDER BY r.code ASC;

-- name: GetRoleByCode :one
SELECT id, code, description, is_login_allowed
FROM roles
WHERE code = $1
LIMIT 1;

-- name: AssignAccountRole :one
INSERT INTO account_club_roles (
    id,
    account_id,
    role_id,
    club_id,
    department_id,
    granted_by
) VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6
)
RETURNING id, account_id, role_id, club_id, department_id, granted_by, created_at, revoked_at;

-- name: RevokeAccountRole :execrows
UPDATE account_club_roles
SET revoked_at = NOW()
WHERE id = $1
  AND account_id = $2
  AND club_id = $3
  AND revoked_at IS NULL;
