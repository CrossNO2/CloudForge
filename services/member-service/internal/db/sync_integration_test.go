package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/member-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestSpreadsheetSyncQueriesIntegration(t *testing.T) {
	pool := openTestPool(t)
	queries := sqlc.New(pool)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	clubID := uuid.New()
	actorID := uuid.New()
	memberID := uuid.New()

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_import_records WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM sync_conflicts WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM external_record_links WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM sync_runs WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM field_mappings WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM data_sources WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM members WHERE club_id = $1", clubID)
	})

	// Seed a member for foreign-key references in sync tables.
	if _, err := queries.CreateMember(ctx, sqlc.CreateMemberParams{
		ID:         memberID,
		ClubID:     clubID,
		MemberCode: "HAU-SYNC-01",
		FullName:   "Sync Schema Member",
		Status:     "ACTIVE",
	}); err != nil {
		t.Fatalf("CreateMember: %v", err)
	}

	// 1. Data source & field mappings uniqueness
	source, err := queries.CreateDataSource(ctx, sqlc.CreateDataSourceParams{
		ID:         uuid.New(),
		ClubID:     clubID,
		SourceType: "EXCEL",
		SourceName: "CLB Ve Members 2026.xlsx",
		Status:     "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateDataSource: %v", err)
	}

	if _, err := queries.UpsertFieldMapping(ctx, sqlc.UpsertFieldMappingParams{
		ID:           uuid.New(),
		ClubID:       clubID,
		DataSourceID: source.ID,
		SourceColumn: "Ma TV",
		TargetField:  "member_code",
	}); err != nil {
		t.Fatalf("UpsertFieldMapping: %v", err)
	}

	_, dupMapErr := pool.Exec(ctx,
		"INSERT INTO field_mappings (id, club_id, data_source_id, source_column, target_field) VALUES ($1, $2, $3, $4, $5)",
		uuid.New(), clubID, source.ID, "Ma TV", "full_name",
	)
	var pgErr *pgconn.PgError
	if !errors.As(dupMapErr, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("expected 23505 on duplicate (data_source_id, source_column), got %v", dupMapErr)
	}

	// 2. Sync runs: duplicate (club_id, idempotency_key) rejected while multiple NULL keys succeed
	run1, err := queries.CreateSyncRun(ctx, sqlc.CreateSyncRunParams{
		ID:                   uuid.New(),
		ClubID:               clubID,
		DataSourceID:         source.ID,
		TriggeredByAccountID: actorID,
		IdempotencyKey:       pgtype.Text{}, // NULL preview run
		Status:               "PENDING",
	})
	if err != nil {
		t.Fatalf("CreateSyncRun NULL key #1: %v", err)
	}

	run2, err := queries.CreateSyncRun(ctx, sqlc.CreateSyncRunParams{
		ID:                   uuid.New(),
		ClubID:               clubID,
		DataSourceID:         source.ID,
		TriggeredByAccountID: actorID,
		IdempotencyKey:       pgtype.Text{}, // second NULL preview run
		Status:               "PENDING",
	})
	if err != nil {
		t.Fatalf("CreateSyncRun NULL key #2: %v", err)
	}

	if _, err := queries.CreateSyncRun(ctx, sqlc.CreateSyncRunParams{
		ID:                   uuid.New(),
		ClubID:               clubID,
		DataSourceID:         source.ID,
		TriggeredByAccountID: actorID,
		IdempotencyKey:       pgtype.Text{String: "idem-sync-001", Valid: true},
		Status:               "COMPLETED",
	}); err != nil {
		t.Fatalf("CreateSyncRun with idempotency key: %v", err)
	}

	_, dupIdemErr := queries.CreateSyncRun(ctx, sqlc.CreateSyncRunParams{
		ID:                   uuid.New(),
		ClubID:               clubID,
		DataSourceID:         source.ID,
		TriggeredByAccountID: actorID,
		IdempotencyKey:       pgtype.Text{String: "idem-sync-001", Valid: true},
		Status:               "COMPLETED",
	})
	if !errors.As(dupIdemErr, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("expected 23505 on duplicate (club_id, idempotency_key), got %v", dupIdemErr)
	}

	// 3. Sync run items, external record links, conflicts & import records
	if _, err := queries.InsertSyncRunItem(ctx, sqlc.InsertSyncRunItemParams{
		ID:             uuid.New(),
		SyncRunID:      run1.ID,
		RowNumber:      2,
		MemberID:       pgtype.UUID{Bytes: memberID, Valid: true},
		Classification: "UPDATED",
		RawPayload:     []byte(`{"member_code":"HAU-SYNC-01"}`),
	}); err != nil {
		t.Fatalf("InsertSyncRunItem: %v", err)
	}

	link, err := queries.UpsertExternalRecordLink(ctx, sqlc.UpsertExternalRecordLinkParams{
		ID:             uuid.New(),
		ClubID:         clubID,
		DataSourceID:   source.ID,
		MemberID:       memberID,
		LastSeenRunID:  pgtype.UUID{Bytes: run2.ID, Valid: true},
		ExternalRowKey: "HAU-SYNC-01",
	})
	if err != nil {
		t.Fatalf("UpsertExternalRecordLink: %v", err)
	}
	if link.MissingFromSource {
		t.Fatal("expected new external link missing_from_source to be false")
	}

	conflict, err := queries.InsertSyncConflict(ctx, sqlc.InsertSyncConflictParams{
		ID:               uuid.New(),
		ClubID:           clubID,
		SyncRunID:        run1.ID,
		MemberID:         memberID,
		FieldName:        "email",
		ClubhubValue:     pgtype.Text{String: "old@hau.edu.vn", Valid: true},
		SourceValue:      pgtype.Text{String: "new@hau.edu.vn", Valid: true},
		ResolutionStatus: "OPEN",
	})
	if err != nil {
		t.Fatalf("InsertSyncConflict: %v", err)
	}

	resolved, err := queries.ResolveSyncConflict(ctx, sqlc.ResolveSyncConflictParams{
		ClubID:              clubID,
		ID:                  conflict.ID,
		ResolutionStatus:    "USE_SOURCE",
		ResolvedByAccountID: pgtype.UUID{Bytes: actorID, Valid: true},
	})
	if err != nil {
		t.Fatalf("ResolveSyncConflict: %v", err)
	}
	if resolved.ResolutionStatus != "USE_SOURCE" || !resolved.ResolvedAt.Valid {
		t.Fatalf("unexpected resolved conflict: %+v", resolved)
	}

	if _, err := queries.InsertMemberImportRecord(ctx, sqlc.InsertMemberImportRecordParams{
		ID:             uuid.New(),
		ClubID:         clubID,
		SyncRunID:      run1.ID,
		FileName:       "members.xlsx",
		ChecksumSha256: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	}); err != nil {
		t.Fatalf("InsertMemberImportRecord: %v", err)
	}
}
