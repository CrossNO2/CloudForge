-- name: InsertAuditLog :one
INSERT INTO audit_logs (
    id,
    club_id,
    actor_account_id,
    action,
    entity_type,
    entity_id,
    metadata
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, club_id, actor_account_id, action, entity_type, entity_id, metadata, created_at;
