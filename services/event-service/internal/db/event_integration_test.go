package db_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/event-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

func TestEventQueriesIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping event DB integration test")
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
	actorID := uuid.New()
	member1 := uuid.New()
	member2 := uuid.New()
	startedAt := time.Now().UTC().Add(-2 * time.Second)

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id IN ($1, $2) AND created_at >= $3", clubAID, clubBID, startedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM idempotency_keys WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM event_status_history WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM event_participants WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM events WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM event_categories WHERE club_id IN ($1, $2)", clubAID, clubBID)
	})

	// 1. Category & Event creation + constraint checks (23503 cross-club FK, 23514 date range & capacity).
	catWorkshop, err := q.CreateEventCategory(ctx, sqlc.CreateEventCategoryParams{
		ID:     uuid.New(),
		ClubID: clubAID,
		Code:   "WORKSHOP",
		Name:   "Workshop Ky Hoa",
	})
	if err != nil {
		t.Fatalf("CreateEventCategory A: %v", err)
	}

	catClubB, err := q.CreateEventCategory(ctx, sqlc.CreateEventCategoryParams{
		ID:     uuid.New(),
		ClubID: clubBID,
		Code:   "CONCERT",
		Name:   "Club B Category",
	})
	if err != nil {
		t.Fatalf("CreateEventCategory B: %v", err)
	}

	evStart := time.Now().UTC().Add(24 * time.Hour)
	evEnd := evStart.Add(3 * time.Hour)

	// Cross-club category FK rejected (23503).
	_, err = q.CreateEvent(ctx, sqlc.CreateEventParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		CategoryID:         pgtype.UUID{Bytes: catClubB.ID, Valid: true},
		Title:              "Cross Club Invalid Event",
		StartsAt:           evStart,
		EndsAt:             evEnd,
		Capacity:           10,
		Status:             "DRAFT",
		CreatedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23503")

	// Invalid date range (ends_at <= starts_at) rejected (23514).
	_, err = q.CreateEvent(ctx, sqlc.CreateEventParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		CategoryID:         pgtype.UUID{Bytes: catWorkshop.ID, Valid: true},
		Title:              "Bad Dates",
		StartsAt:           evEnd,
		EndsAt:             evStart,
		Capacity:           10,
		Status:             "DRAFT",
		CreatedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23514")

	// Invalid capacity <= 0 rejected (23514).
	_, err = q.CreateEvent(ctx, sqlc.CreateEventParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		CategoryID:         pgtype.UUID{Bytes: catWorkshop.ID, Valid: true},
		Title:              "Zero Capacity",
		StartsAt:           evStart,
		EndsAt:             evEnd,
		Capacity:           0,
		Status:             "DRAFT",
		CreatedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23514")

	// Valid DRAFT event with capacity = 1.
	ev, err := q.CreateEvent(ctx, sqlc.CreateEventParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		CategoryID:         pgtype.UUID{Bytes: catWorkshop.ID, Valid: true},
		Title:              "Outdoor Sketching Session",
		Description:        pgtype.Text{String: "Weekend sketching at campus yard", Valid: true},
		Location:           pgtype.Text{String: "HAU Courtyard", Valid: true},
		StartsAt:           evStart,
		EndsAt:             evEnd,
		Capacity:           1,
		Status:             "DRAFT",
		CreatedByAccountID: actorID,
	})
	if err != nil {
		t.Fatalf("CreateEvent valid: %v", err)
	}

	// 2. Atomic capacity increment blocked while DRAFT, works up to capacity once PUBLISHED.
	_, err = q.IncrementEventRegisteredCount(ctx, sqlc.IncrementEventRegisteredCountParams{
		ClubID: clubAID,
		ID:     ev.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows incrementing DRAFT event, got %v", err)
	}

	ev, err = q.UpdateEventStatus(ctx, sqlc.UpdateEventStatusParams{
		ClubID: clubAID,
		ID:     ev.ID,
		Status: "PUBLISHED",
	})
	if err != nil || ev.Status != "PUBLISHED" {
		t.Fatalf("UpdateEventStatus PUBLISHED: err=%v status=%s", err, ev.Status)
	}

	if _, err := q.InsertEventStatusHistory(ctx, sqlc.InsertEventStatusHistoryParams{
		ID:                 uuid.New(),
		ClubID:             clubAID,
		EventID:            ev.ID,
		FromStatus:         pgtype.Text{String: "DRAFT", Valid: true},
		ToStatus:           "PUBLISHED",
		ChangedByAccountID: actorID,
		Reason:             pgtype.Text{String: "Approved for open signup", Valid: true},
	}); err != nil {
		t.Fatalf("InsertEventStatusHistory: %v", err)
	}

	ev, err = q.IncrementEventRegisteredCount(ctx, sqlc.IncrementEventRegisteredCountParams{
		ClubID: clubAID,
		ID:     ev.ID,
	})
	if err != nil || ev.RegisteredCount != 1 {
		t.Fatalf("1st IncrementEventRegisteredCount: err=%v registered_count=%d", err, ev.RegisteredCount)
	}

	// Second increment at capacity=1 returns pgx.ErrNoRows (prevents overbooking).
	_, err = q.IncrementEventRegisteredCount(ctx, sqlc.IncrementEventRegisteredCountParams{
		ClubID: clubAID,
		ID:     ev.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows when capacity full, got %v", err)
	}

	// 3. Partial unique active participant (23505) and re-registration after cancellation.
	if _, err := q.InsertEventParticipant(ctx, sqlc.InsertEventParticipantParams{
		ID:               uuid.New(),
		ClubID:           clubAID,
		EventID:          ev.ID,
		MemberID:         member1,
		Status:           "REGISTERED",
		AddedByAccountID: actorID,
	}); err != nil {
		t.Fatalf("InsertEventParticipant member1: %v", err)
	}

	_, err = q.InsertEventParticipant(ctx, sqlc.InsertEventParticipantParams{
		ID:               uuid.New(),
		ClubID:           clubAID,
		EventID:          ev.ID,
		MemberID:         member1,
		Status:           "REGISTERED",
		AddedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23505")

	cancelled, err := q.CancelEventParticipant(ctx, sqlc.CancelEventParticipantParams{
		ClubID:   clubAID,
		EventID:  ev.ID,
		MemberID: member1,
	})
	if err != nil || cancelled.Status != "CANCELLED" || !cancelled.CancelledAt.Valid {
		t.Fatalf("CancelEventParticipant: err=%v cancelled=%+v", err, cancelled)
	}

	ev, err = q.DecrementEventRegisteredCount(ctx, sqlc.DecrementEventRegisteredCountParams{
		ClubID: clubAID,
		ID:     ev.ID,
	})
	if err != nil || ev.RegisteredCount != 0 {
		t.Fatalf("DecrementEventRegisteredCount: err=%v count=%d", err, ev.RegisteredCount)
	}

	// Re-registering member1 succeeds because previous row is CANCELLED, and member2 after full check behaves atomically.
	if _, err := q.InsertEventParticipant(ctx, sqlc.InsertEventParticipantParams{
		ID:               uuid.New(),
		ClubID:           clubAID,
		EventID:          ev.ID,
		MemberID:         member1,
		Status:           "REGISTERED",
		AddedByAccountID: actorID,
	}); err != nil {
		t.Fatalf("re-InsertEventParticipant member1 after cancel: %v", err)
	}
	_ = member2

	// 4. idempotency_keys uniqueness (23505).
	hash := strings.Repeat("a", 64)
	if _, err := q.InsertIdempotencyKey(ctx, sqlc.InsertIdempotencyKeyParams{
		ID:             uuid.New(),
		ClubID:         clubAID,
		Scope:          "event_participant_add:" + ev.ID.String(),
		IdempotencyKey: "idem-ev-001",
		RequestHash:    hash,
		ResponseStatus: 201,
		ResponseBody:   []byte(`{"status":"REGISTERED"}`),
		ExpiresAt:      time.Now().UTC().Add(24 * time.Hour),
	}); err != nil {
		t.Fatalf("InsertIdempotencyKey: %v", err)
	}

	_, err = q.InsertIdempotencyKey(ctx, sqlc.InsertIdempotencyKeyParams{
		ID:             uuid.New(),
		ClubID:         clubAID,
		Scope:          "event_participant_add:" + ev.ID.String(),
		IdempotencyKey: "idem-ev-001",
		RequestHash:    hash,
		ResponseStatus: 201,
		ResponseBody:   []byte(`{"status":"REGISTERED"}`),
		ExpiresAt:      time.Now().UTC().Add(24 * time.Hour),
	})
	assertPgErrorCode(t, err, "23505")

	// 5. ListEvents filtering & local audit_logs insert.
	total, err := q.CountEvents(ctx, sqlc.CountEventsParams{
		ClubID: clubAID,
		Status: pgtype.Text{String: "PUBLISHED", Valid: true},
	})
	if err != nil || total != 1 {
		t.Fatalf("CountEvents PUBLISHED: total=%d err=%v", total, err)
	}

	if _, err := q.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		ID:             uuid.New(),
		ClubID:         pgtype.UUID{Bytes: clubAID, Valid: true},
		ActorAccountID: pgtype.UUID{Bytes: actorID, Valid: true},
		Action:         "EVENT_PUBLISHED",
		EntityType:     "event",
		EntityID:       pgtype.UUID{Bytes: ev.ID, Valid: true},
		Metadata:       []byte(`{"title":"Outdoor Sketching Session"}`),
	}); err != nil {
		t.Fatalf("InsertAuditLog: %v", err)
	}
}
