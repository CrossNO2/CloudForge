-- name: CreateClub :one
INSERT INTO clubs (
    id,
    code,
    name,
    description,
    status
) VALUES (
    $1, TRIM(sqlc.arg(code)::text), TRIM(sqlc.arg(name)::text), $2, $3
)
RETURNING id, code, name, description, status, created_at, updated_at;

-- name: GetClubByID :one
SELECT id, code, name, description, status, created_at, updated_at
FROM clubs
WHERE id = $1
LIMIT 1;

-- name: ListClubs :many
SELECT id, code, name, description, status, created_at, updated_at
FROM clubs
ORDER BY created_at DESC;

-- name: CreateDepartment :one
INSERT INTO departments (
    id,
    club_id,
    code,
    name,
    description,
    status
) VALUES (
    $1, $2, TRIM(sqlc.arg(code)::text), TRIM(sqlc.arg(name)::text), $3, $4
)
RETURNING id, club_id, code, name, description, status, created_at, updated_at;

-- name: GetDepartmentByID :one
SELECT id, club_id, code, name, description, status, created_at, updated_at
FROM departments
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: ListDepartments :many
SELECT id, club_id, code, name, description, status, created_at, updated_at
FROM departments
WHERE club_id = $1
ORDER BY name ASC;

-- name: CreatePosition :one
INSERT INTO positions (
    id,
    club_id,
    code,
    name,
    scope
) VALUES (
    $1, $2, TRIM(sqlc.arg(code)::text), TRIM(sqlc.arg(name)::text), $3
)
RETURNING id, club_id, code, name, scope, created_at;

-- name: GetPositionByID :one
SELECT id, club_id, code, name, scope, created_at
FROM positions
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: ListPositions :many
SELECT id, club_id, code, name, scope, created_at
FROM positions
WHERE club_id = $1
ORDER BY scope ASC, name ASC;

-- name: GetActiveDepartmentAssignment :one
SELECT id, club_id, member_id, department_id, start_date, end_date, assigned_by_account_id, note
FROM member_department_assignments
WHERE club_id = $1
  AND member_id = $2
  AND end_date IS NULL
LIMIT 1
FOR UPDATE;

-- name: CloseActiveDepartmentAssignment :one
UPDATE member_department_assignments
SET end_date = sqlc.arg(end_date),
    note = COALESCE(sqlc.narg(note)::text, note)
WHERE club_id = sqlc.arg(club_id)
  AND member_id = sqlc.arg(member_id)
  AND end_date IS NULL
RETURNING id, club_id, member_id, department_id, start_date, end_date, assigned_by_account_id, note;

-- name: InsertDepartmentAssignment :one
INSERT INTO member_department_assignments (
    id,
    club_id,
    member_id,
    department_id,
    start_date,
    assigned_by_account_id,
    note
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, club_id, member_id, department_id, start_date, end_date, assigned_by_account_id, note;

-- name: ListMemberDepartmentAssignments :many
SELECT id, club_id, member_id, department_id, start_date, end_date, assigned_by_account_id, note
FROM member_department_assignments
WHERE club_id = $1
  AND member_id = $2
ORDER BY start_date DESC;

-- name: InsertPositionAppointment :one
INSERT INTO member_position_appointments (
    id,
    club_id,
    member_id,
    position_id,
    scope,
    department_id,
    start_date,
    appointed_by_account_id,
    note
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING id, club_id, member_id, position_id, scope, department_id, start_date, end_date, appointed_by_account_id, note;

-- name: GetPositionAppointmentByID :one
SELECT id, club_id, member_id, position_id, scope, department_id, start_date, end_date, appointed_by_account_id, note
FROM member_position_appointments
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: RevokePositionAppointment :one
UPDATE member_position_appointments
SET end_date = NOW(),
    note = COALESCE(sqlc.narg(note)::text, note)
WHERE club_id = sqlc.arg(club_id)
  AND id = sqlc.arg(id)
  AND end_date IS NULL
RETURNING id, club_id, member_id, position_id, scope, department_id, start_date, end_date, appointed_by_account_id, note;

-- name: ListMemberPositionAppointments :many
SELECT id, club_id, member_id, position_id, scope, department_id, start_date, end_date, appointed_by_account_id, note
FROM member_position_appointments
WHERE club_id = $1
  AND member_id = $2
ORDER BY start_date DESC;
