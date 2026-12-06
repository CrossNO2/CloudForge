-- name: CreateEventCategory :one
INSERT INTO event_categories (
    id,
    club_id,
    code,
    name
) VALUES (
    $1, $2, TRIM(sqlc.arg(code)::text), TRIM(sqlc.arg(name)::text)
)
RETURNING id, club_id, code, name;

-- name: GetEventCategoryByID :one
SELECT id, club_id, code, name
FROM event_categories
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: ListEventCategories :many
SELECT id, club_id, code, name
FROM event_categories
WHERE club_id = $1
ORDER BY name ASC;

-- name: CreateEvent :one
INSERT INTO events (
    id,
    club_id,
    department_id,
    category_id,
    title,
    description,
    location,
    starts_at,
    ends_at,
    capacity,
    status,
    created_by_account_id
) VALUES (
    $1, $2, $3, $4, TRIM(sqlc.arg(title)::text), $5, $6, $7, $8, $9, $10, $11
)
RETURNING id, club_id, department_id, category_id, title, description, location, starts_at, ends_at, capacity, registered_count, status, created_by_account_id, created_at, updated_at;

-- name: GetEventByID :one
SELECT id, club_id, department_id, category_id, title, description, location, starts_at, ends_at, capacity, registered_count, status, created_by_account_id, created_at, updated_at
FROM events
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: CountEvents :one
SELECT COUNT(*)::bigint
FROM events
WHERE club_id = sqlc.arg(club_id)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(category_id)::uuid IS NULL OR category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(department_id)::uuid IS NULL OR department_id = sqlc.narg(department_id)::uuid);

-- name: ListEvents :many
SELECT id, club_id, department_id, category_id, title, description, location, starts_at, ends_at, capacity, registered_count, status, created_by_account_id, created_at, updated_at
FROM events
WHERE club_id = sqlc.arg(club_id)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(category_id)::uuid IS NULL OR category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(department_id)::uuid IS NULL OR department_id = sqlc.narg(department_id)::uuid)
ORDER BY starts_at DESC, created_at DESC
LIMIT sqlc.arg(limit_count)
OFFSET sqlc.arg(offset_count);

-- name: UpdateEventStatus :one
UPDATE events
SET status = $3,
    updated_at = NOW()
WHERE club_id = $1
  AND id = $2
RETURNING id, club_id, department_id, category_id, title, description, location, starts_at, ends_at, capacity, registered_count, status, created_by_account_id, created_at, updated_at;

-- name: IncrementEventRegisteredCount :one
UPDATE events
SET registered_count = registered_count + 1,
    updated_at = NOW()
WHERE club_id = $1
  AND id = $2
  AND status = 'PUBLISHED'
  AND registered_count < capacity
RETURNING id, club_id, department_id, category_id, title, description, location, starts_at, ends_at, capacity, registered_count, status, created_by_account_id, created_at, updated_at;

-- name: DecrementEventRegisteredCount :one
UPDATE events
SET registered_count = registered_count - 1,
    updated_at = NOW()
WHERE club_id = $1
  AND id = $2
  AND registered_count > 0
RETURNING id, club_id, department_id, category_id, title, description, location, starts_at, ends_at, capacity, registered_count, status, created_by_account_id, created_at, updated_at;

-- name: InsertEventStatusHistory :one
INSERT INTO event_status_history (
    id,
    club_id,
    event_id,
    from_status,
    to_status,
    changed_by_account_id,
    reason
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, club_id, event_id, from_status, to_status, changed_by_account_id, reason, changed_at;

-- name: ListEventStatusHistory :many
SELECT id, club_id, event_id, from_status, to_status, changed_by_account_id, reason, changed_at
FROM event_status_history
WHERE club_id = $1
  AND event_id = $2
ORDER BY changed_at ASC;

-- name: InsertEventParticipant :one
INSERT INTO event_participants (
    id,
    club_id,
    event_id,
    member_id,
    status,
    added_by_account_id
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING id, club_id, event_id, member_id, status, added_by_account_id, registered_at, cancelled_at;

-- name: CancelEventParticipant :one
UPDATE event_participants
SET status = 'CANCELLED',
    cancelled_at = NOW()
WHERE club_id = $1
  AND event_id = $2
  AND member_id = $3
  AND status = 'REGISTERED'
RETURNING id, club_id, event_id, member_id, status, added_by_account_id, registered_at, cancelled_at;

-- name: ListEventParticipants :many
SELECT id, club_id, event_id, member_id, status, added_by_account_id, registered_at, cancelled_at
FROM event_participants
WHERE club_id = $1
  AND event_id = $2
ORDER BY registered_at ASC;

-- name: GetIdempotencyKey :one
SELECT id, club_id, scope, idempotency_key, request_hash, response_status, response_body, created_at, expires_at
FROM idempotency_keys
WHERE club_id = $1
  AND scope = $2
  AND idempotency_key = $3
LIMIT 1;

-- name: InsertIdempotencyKey :one
INSERT INTO idempotency_keys (
    id,
    club_id,
    scope,
    idempotency_key,
    request_hash,
    response_status,
    response_body,
    expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, club_id, scope, idempotency_key, request_hash, response_status, response_body, created_at, expires_at;
