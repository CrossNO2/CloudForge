package db_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func assertPgErrorCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected PostgreSQL error code %s, got nil", wantCode)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected *pgconn.PgError (%s), got %T: %v", wantCode, err, err)
	}
	if pgErr.Code != wantCode {
		t.Fatalf("pg error code = %s (%s), want %s", pgErr.Code, pgErr.Message, wantCode)
	}
}

func TestAttendanceQueriesIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping attendance DB integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	q := sqlc.New(pool)

	clubAID := uuid.New()
	clubBID := uuid.New()
	eventAID := uuid.New()
	otherEventID := uuid.New()
	actorID := uuid.New()
	memberID := uuid.New()
	startedAt := time.Now().UTC().Add(-2 * time.Second)

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id IN ($1, $2) AND created_at >= $3", clubAID, clubBID, startedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM attendance_change_history WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM attendance_records WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM attendance_sessions WHERE club_id IN ($1, $2)", clubAID, clubBID)
	})

	sessStart := time.Now().UTC().Add(1 * time.Hour)
	sessEnd := sessStart.Add(2 * time.Hour)

	// 1. Constraint checks on attendance_sessions: bad session_type (23514) and bad date range (23514).
	_, err = q.CreateAttendanceSession(ctx, sqlc.CreateAttendanceSessionParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		EventID:            eventAID,
		Name:               "Invalid Type Session",
		SessionType:        "MIDNIGHT",
		StartsAt:           sessStart,
		EndsAt:             sessEnd,
		Status:             "SCHEDULED",
		CreatedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23514")

	_, err = q.CreateAttendanceSession(ctx, sqlc.CreateAttendanceSessionParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		EventID:            eventAID,
		Name:               "Invalid Dates Session",
		SessionType:        "MORNING",
		StartsAt:           sessEnd,
		EndsAt:             sessStart,
		Status:             "SCHEDULED",
		CreatedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23514")

	// Create valid session & transition SCHEDULED -> OPEN -> CLOSED.
	session, err := q.CreateAttendanceSession(ctx, sqlc.CreateAttendanceSessionParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		EventID:            eventAID,
		Name:               "Buoi sang Ky Hoa",
		SessionType:        "MORNING",
		StartsAt:           sessStart,
		EndsAt:             sessEnd,
		Status:             "SCHEDULED",
		CreatedByAccountID: actorID,
	})
	if err != nil || session.Status != "SCHEDULED" {
		t.Fatalf("CreateAttendanceSession: err=%v session=%+v", err, session)
	}

	session, err = q.UpdateAttendanceSessionStatus(ctx, sqlc.UpdateAttendanceSessionStatusParams{
		ClubID: clubAID,
		ID:     session.ID,
		Status: "OPEN",
	})
	if err != nil || session.Status != "OPEN" {
		t.Fatalf("UpdateAttendanceSessionStatus OPEN: err=%v status=%s", err, session.Status)
	}

	// 2. Composite FK (session_id, club_id, event_id) blocks mismatched club_id or event_id (23503).
	_, err = q.InsertAttendanceRecord(ctx, sqlc.InsertAttendanceRecordParams{
		ID:                  uuid.New(),
		ClubID:              clubBID, // mismatched club
		SessionID:           session.ID,
		EventID:             eventAID,
		MemberID:            memberID,
		Status:              "PRESENT",
		RecordedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23503")

	_, err = q.InsertAttendanceRecord(ctx, sqlc.InsertAttendanceRecordParams{
		ID:                  uuid.New(),
		ClubID:              clubAID,
		SessionID:           session.ID,
		EventID:             otherEventID, // mismatched event
		MemberID:            memberID,
		Status:              "PRESENT",
		RecordedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23503")

	// 3. Valid record insert & UNIQUE(session_id, member_id) duplicate block (23505).
	rec, err := q.InsertAttendanceRecord(ctx, sqlc.InsertAttendanceRecordParams{
		ID:                  uuid.New(),
		ClubID:              clubAID,
		SessionID:           session.ID,
		EventID:             eventAID,
		MemberID:            memberID,
		Status:              "PRESENT",
		RecordedByAccountID: actorID,
		Note:                pgtype.Text{String: "Arrived on time", Valid: true},
	})
	if err != nil {
		t.Fatalf("InsertAttendanceRecord: %v", err)
	}

	_, err = q.InsertAttendanceRecord(ctx, sqlc.InsertAttendanceRecordParams{
		ID:                  uuid.New(),
		ClubID:              clubAID,
		SessionID:           session.ID,
		EventID:             eventAID,
		MemberID:            memberID,
		Status:              "ABSENT",
		RecordedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23505")

	// 4. Correction flow: PRESENT -> EXCUSED + mandatory attendance_change_history + CLOSE session + audit_logs.
	updated, err := q.UpdateAttendanceRecordStatus(ctx, sqlc.UpdateAttendanceRecordStatusParams{
		Status:             "EXCUSED",
		UpdatedByAccountID: pgtype.UUID{Bytes: actorID, Valid: true},
		Note:               pgtype.Text{String: "Medical leave submitted", Valid: true},
		ClubID:             clubAID,
		ID:                 rec.ID,
	})
	if err != nil || updated.Status != "EXCUSED" || !updated.UpdatedAt.Valid {
		t.Fatalf("UpdateAttendanceRecordStatus: err=%v updated=%+v", err, updated)
	}

	if _, err := q.InsertAttendanceChangeHistory(ctx, sqlc.InsertAttendanceChangeHistoryParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		AttendanceRecordID: rec.ID,
		FromStatus:         pgtype.Text{String: "PRESENT", Valid: true},
		ToStatus:           "EXCUSED",
		ChangedByAccountID: actorID,
		Reason:             "Confirmed doctor certificate",
	}); err != nil {
		t.Fatalf("InsertAttendanceChangeHistory: %v", err)
	}

	historyBySession, err := q.ListAttendanceChangeHistoryBySession(ctx, sqlc.ListAttendanceChangeHistoryBySessionParams{
		ClubID:    clubAID,
		SessionID: session.ID,
	})
	if err != nil || len(historyBySession) != 1 || historyBySession[0].ToStatus != "EXCUSED" {
		t.Fatalf("ListAttendanceChangeHistoryBySession: err=%v history=%+v", err, historyBySession)
	}

	session, err = q.UpdateAttendanceSessionStatus(ctx, sqlc.UpdateAttendanceSessionStatusParams{
		ClubID: clubAID,
		ID:     session.ID,
		Status: "CLOSED",
	})
	if err != nil || session.Status != "CLOSED" {
		t.Fatalf("UpdateAttendanceSessionStatus CLOSED: err=%v status=%s", err, session.Status)
	}

	if _, err := q.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		ID:             uuid.New(),
		ClubID:         pgtype.UUID{Bytes: clubAID, Valid: true},
		ActorAccountID: pgtype.UUID{Bytes: actorID, Valid: true},
		Action:         "ATTENDANCE_RECORD_CORRECTED",
		EntityType:     "attendance_record",
		EntityID:       pgtype.UUID{Bytes: rec.ID, Valid: true},
		Metadata:       []byte(`{"from_status":"PRESENT","to_status":"EXCUSED"}`),
	}); err != nil {
		t.Fatalf("InsertAuditLog: %v", err)
	}
}
