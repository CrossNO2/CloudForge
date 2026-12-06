-- name: CreateDataSource :one
INSERT INTO data_sources (
    id,
    club_id,
    source_type,
    source_name,
    external_resource_id,
    status
) VALUES (
    $1, $2, $3, TRIM(sqlc.arg(source_name)::text), $4, $5
)
RETURNING id, club_id, source_type, source_name, external_resource_id, status, created_at;

-- name: GetDataSourceByID :one
SELECT id, club_id, source_type, source_name, external_resource_id, status, created_at
FROM data_sources
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: ListDataSources :many
SELECT id, club_id, source_type, source_name, external_resource_id, status, created_at
FROM data_sources
WHERE club_id = $1
ORDER BY created_at DESC;

-- name: UpsertFieldMapping :one
INSERT INTO field_mappings (
    id,
    club_id,
    data_source_id,
    source_column,
    target_field
) VALUES (
    $1, $2, $3, TRIM(sqlc.arg(source_column)::text), TRIM(sqlc.arg(target_field)::text)
)
ON CONFLICT (data_source_id, source_column)
DO UPDATE SET target_field = EXCLUDED.target_field
RETURNING id, club_id, data_source_id, source_column, target_field;

-- name: ListFieldMappings :many
SELECT id, club_id, data_source_id, source_column, target_field
FROM field_mappings
WHERE club_id = $1
  AND data_source_id = $2
ORDER BY source_column ASC;

-- name: CreateSyncRun :one
INSERT INTO sync_runs (
    id,
    club_id,
    data_source_id,
    triggered_by_account_id,
    idempotency_key,
    status
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING id, club_id, data_source_id, triggered_by_account_id, idempotency_key, status, total_read, created_count, updated_count, unchanged_count, error_count, conflict_count, started_at, finished_at;

-- name: GetSyncRunByID :one
SELECT id, club_id, data_source_id, triggered_by_account_id, idempotency_key, status, total_read, created_count, updated_count, unchanged_count, error_count, conflict_count, started_at, finished_at
FROM sync_runs
WHERE club_id = $1
  AND id = $2
LIMIT 1;

-- name: GetSyncRunByIdempotencyKey :one
SELECT id, club_id, data_source_id, triggered_by_account_id, idempotency_key, status, total_read, created_count, updated_count, unchanged_count, error_count, conflict_count, started_at, finished_at
FROM sync_runs
WHERE club_id = $1
  AND idempotency_key = $2
LIMIT 1;

-- name: UpdateSyncRunResult :one
UPDATE sync_runs
SET status = $3,
    idempotency_key = COALESCE($4, idempotency_key),
    total_read = $5,
    created_count = $6,
    updated_count = $7,
    unchanged_count = $8,
    error_count = $9,
    conflict_count = $10,
    finished_at = $11
WHERE club_id = $1
  AND id = $2
RETURNING id, club_id, data_source_id, triggered_by_account_id, idempotency_key, status, total_read, created_count, updated_count, unchanged_count, error_count, conflict_count, started_at, finished_at;

-- name: ListSyncRuns :many
SELECT id, club_id, data_source_id, triggered_by_account_id, idempotency_key, status, total_read, created_count, updated_count, unchanged_count, error_count, conflict_count, started_at, finished_at
FROM sync_runs
WHERE club_id = $1
ORDER BY started_at DESC
LIMIT $2
OFFSET $3;

-- name: InsertSyncRunItem :one
INSERT INTO sync_run_items (
    id,
    sync_run_id,
    row_number,
    member_id,
    classification,
    raw_payload,
    error_message
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, sync_run_id, row_number, member_id, classification, raw_payload, error_message;

-- name: ListSyncRunItems :many
SELECT id, sync_run_id, row_number, member_id, classification, raw_payload, error_message
FROM sync_run_items
WHERE sync_run_id = $1
ORDER BY row_number ASC;

-- name: UpsertExternalRecordLink :one
INSERT INTO external_record_links (
    id,
    club_id,
    data_source_id,
    external_row_key,
    member_id,
    last_seen_run_id,
    missing_from_source
) VALUES (
    $1, $2, $3, TRIM(sqlc.arg(external_row_key)::text), $4, $5, FALSE
)
ON CONFLICT (data_source_id, external_row_key)
DO UPDATE SET member_id = EXCLUDED.member_id,
              last_seen_run_id = EXCLUDED.last_seen_run_id,
              missing_from_source = FALSE
RETURNING id, club_id, data_source_id, external_row_key, member_id, last_seen_run_id, missing_from_source;

-- name: GetExternalRecordLink :one
SELECT id, club_id, data_source_id, external_row_key, member_id, last_seen_run_id, missing_from_source
FROM external_record_links
WHERE club_id = $1
  AND data_source_id = $2
  AND external_row_key = TRIM(sqlc.arg(external_row_key)::text)
LIMIT 1;

-- name: ListExternalRecordLinksBySource :many
SELECT id, club_id, data_source_id, external_row_key, member_id, last_seen_run_id, missing_from_source
FROM external_record_links
WHERE club_id = $1
  AND data_source_id = $2
ORDER BY external_row_key ASC;

-- name: MarkExternalLinkMissing :execrows
UPDATE external_record_links
SET missing_from_source = TRUE
WHERE club_id = $1
  AND id = $2;

-- name: InsertSyncConflict :one
INSERT INTO sync_conflicts (
    id,
    club_id,
    sync_run_id,
    member_id,
    field_name,
    clubhub_value,
    source_value,
    resolution_status
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, club_id, sync_run_id, member_id, field_name, clubhub_value, source_value, resolution_status, resolved_by_account_id, resolved_at;

-- name: ListSyncConflictsByRun :many
SELECT id, club_id, sync_run_id, member_id, field_name, clubhub_value, source_value, resolution_status, resolved_by_account_id, resolved_at
FROM sync_conflicts
WHERE club_id = $1
  AND sync_run_id = $2
ORDER BY id ASC;

-- name: ResolveSyncConflict :one
UPDATE sync_conflicts
SET resolution_status = $3,
    resolved_by_account_id = $4,
    resolved_at = NOW()
WHERE club_id = $1
  AND id = $2
  AND resolution_status = 'OPEN'
RETURNING id, club_id, sync_run_id, member_id, field_name, clubhub_value, source_value, resolution_status, resolved_by_account_id, resolved_at;

-- name: InsertMemberImportRecord :one
INSERT INTO member_import_records (
    id,
    club_id,
    sync_run_id,
    file_name,
    checksum_sha256
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING id, club_id, sync_run_id, file_name, checksum_sha256, created_at;
