-- name: CreateAttendanceSession :one
INSERT INTO attendance_sessions (
    id,
    club_id,
    event_id,
    name,
    session_type,
    starts_at,
    ends_at,
    status,
    created_by_account_id
) VALUES (
    $1, $2, $3, TRIM(sqlc.arg(name)::text), $4, $5, $6, $7, $8
)
RETURNING id, club_id, event_id, name, session_type, starts_at, ends_at, status, created_by_account_id, created_at, updated_at;

-- name: GetAttendanceSessionByID :one
SELECT id, club_id, event_id, name, session_type, starts_at, ends_at, status, created_by_account_id, created_at, updated_at
FROM attendance_sessions
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: ListAttendanceSessionsByEvent :many
SELECT id, club_id, event_id, name, session_type, starts_at, ends_at, status, created_by_account_id, created_at, updated_at
FROM attendance_sessions
WHERE club_id = $1
  AND event_id = $2
ORDER BY starts_at ASC;

-- name: UpdateAttendanceSessionStatus :one
UPDATE attendance_sessions
SET status = $3,
    updated_at = NOW()
WHERE club_id = $1
  AND id = $2
RETURNING id, club_id, event_id, name, session_type, starts_at, ends_at, status, created_by_account_id, created_at, updated_at;

-- name: InsertAttendanceRecord :one
INSERT INTO attendance_records (
    id,
    club_id,
    session_id,
    event_id,
    member_id,
    status,
    recorded_by_account_id,
    note
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, club_id, session_id, event_id, member_id, status, recorded_by_account_id, recorded_at, updated_by_account_id, updated_at, note;

-- name: GetAttendanceRecordByID :one
SELECT id, club_id, session_id, event_id, member_id, status, recorded_by_account_id, recorded_at, updated_by_account_id, updated_at, note
FROM attendance_records
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: UpdateAttendanceRecordStatus :one
UPDATE attendance_records
SET status = sqlc.arg(status),
    updated_by_account_id = sqlc.arg(updated_by_account_id),
    updated_at = NOW(),
    note = COALESCE(sqlc.narg(note)::text, note)
WHERE club_id = sqlc.arg(club_id)
  AND id = sqlc.arg(id)
RETURNING id, club_id, session_id, event_id, member_id, status, recorded_by_account_id, recorded_at, updated_by_account_id, updated_at, note;

-- name: ListAttendanceRecordsBySession :many
SELECT id, club_id, session_id, event_id, member_id, status, recorded_by_account_id, recorded_at, updated_by_account_id, updated_at, note
FROM attendance_records
WHERE club_id = $1
  AND session_id = $2
ORDER BY recorded_at ASC;

-- name: InsertAttendanceChangeHistory :one
INSERT INTO attendance_change_history (
    id,
    club_id,
    attendance_record_id,
    from_status,
    to_status,
    reason,
    changed_by_account_id
) VALUES (
    $1, $2, $3, $4, $5, TRIM(sqlc.arg(reason)::text), $6
)
RETURNING id, club_id, attendance_record_id, from_status, to_status, reason, changed_by_account_id, changed_at;

-- name: ListAttendanceChangeHistoryByRecord :many
SELECT id, club_id, attendance_record_id, from_status, to_status, reason, changed_by_account_id, changed_at
FROM attendance_change_history
WHERE club_id = $1
  AND attendance_record_id = $2
ORDER BY changed_at ASC;

-- name: ListAttendanceChangeHistoryBySession :many
SELECT h.id, h.club_id, h.attendance_record_id, h.from_status, h.to_status, h.reason, h.changed_by_account_id, h.changed_at
FROM attendance_change_history h
JOIN attendance_records r ON r.id = h.attendance_record_id
WHERE h.club_id = $1
  AND r.session_id = $2
ORDER BY h.changed_at ASC;
