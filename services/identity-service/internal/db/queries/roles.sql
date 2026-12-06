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
