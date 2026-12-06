package db_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/member-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("pool.Ping: %v", err)
	}
	return pool
}

func TestMemberQueriesIntegration(t *testing.T) {
	pool := openTestPool(t)
	queries := sqlc.New(pool)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	clubA := uuid.New()
	clubB := uuid.New()
	deptArt := uuid.New()
	deptMedia := uuid.New()
	actorID := uuid.New()

	var createdMemberIDs []uuid.UUID
	var createdUniCohortIDs []uuid.UUID
	var createdClubCohortIDs []uuid.UUID

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		for _, id := range createdMemberIDs {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_status_history WHERE member_id = $1", id)
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_external_identifiers WHERE member_id = $1", id)
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM members WHERE id = $1", id)
		}
		for _, id := range createdUniCohortIDs {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM university_cohorts WHERE id = $1", id)
		}
		for _, id := range createdClubCohortIDs {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM club_cohorts WHERE id = $1", id)
		}
	})

	// 1. Cohorts creation and per-club uniqueness
	uniCohort, err := queries.CreateUniversityCohort(ctx, sqlc.CreateUniversityCohortParams{
		ID:     uuid.New(),
		ClubID: clubA,
		Code:   "k2024",
		Label:  "University Cohort K2024",
	})
	if err != nil {
		t.Fatalf("CreateUniversityCohort: %v", err)
	}
	createdUniCohortIDs = append(createdUniCohortIDs, uniCohort.ID)

	if uniCohort.Code != "K2024" {
		t.Fatalf("uniCohort.Code = %q, want K2024", uniCohort.Code)
	}

	_, dupCohortErr := queries.CreateUniversityCohort(ctx, sqlc.CreateUniversityCohortParams{
		ID:     uuid.New(),
		ClubID: clubA,
		Code:   "K2024",
		Label:  "Duplicate",
	})
	var pgErr *pgconn.PgError
	if !errors.As(dupCohortErr, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("expected 23505 on duplicate cohort in same club, got %v", dupCohortErr)
	}

	clubCohort, err := queries.CreateClubCohort(ctx, sqlc.CreateClubCohortParams{
		ID:     uuid.New(),
		ClubID: clubA,
		Code:   "gen_2026",
		Label:  "Club Gen 2026",
	})
	if err != nil {
		t.Fatalf("CreateClubCohort: %v", err)
	}
	createdClubCohortIDs = append(createdClubCohortIDs, clubCohort.ID)

	// 2. Multi-club member_code isolation: duplicate inside clubA fails, same code in clubB succeeds
	m1, err := queries.CreateMember(ctx, sqlc.CreateMemberParams{
		ID:                  uuid.New(),
		ClubID:              clubA,
		MemberCode:          "HAU-001",
		FullName:            "Nguyen Minh Sketch",
		Email:               pgtype.Text{String: "minh.sketch@example.edu", Valid: true},
		UniversityCohortID:  pgtype.UUID{Bytes: uniCohort.ID, Valid: true},
		ClubCohortID:        pgtype.UUID{Bytes: clubCohort.ID, Valid: true},
		CurrentDepartmentID: pgtype.UUID{Bytes: deptArt, Valid: true},
		Status:              "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateMember m1: %v", err)
	}
	createdMemberIDs = append(createdMemberIDs, m1.ID)

	_, dupCodeErr := queries.CreateMember(ctx, sqlc.CreateMemberParams{
		ID:         uuid.New(),
		ClubID:     clubA,
		MemberCode: "HAU-001",
		FullName:   "Duplicate Same Club",
		Status:     "ACTIVE",
	})
	if !errors.As(dupCodeErr, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("expected 23505 on duplicate member_code in same club, got %v", dupCodeErr)
	}

	mOtherClub, err := queries.CreateMember(ctx, sqlc.CreateMemberParams{
		ID:         uuid.New(),
		ClubID:     clubB,
		MemberCode: "HAU-001",
		FullName:   "Same Code Different Club",
		Status:     "ACTIVE",
	})
	if err != nil {
		t.Fatalf("expected same member_code in different club to succeed, got %v", err)
	}
	createdMemberIDs = append(createdMemberIDs, mOtherClub.ID)

	// 3. Status history + ON DELETE RESTRICT prevents hard delete when history exists
	_, err = queries.InsertMemberStatusHistory(ctx, sqlc.InsertMemberStatusHistoryParams{
		ID:                 uuid.New(),
		ClubID:             clubA,
		MemberID:           m1.ID,
		FromStatus:         pgtype.Text{},
		ToStatus:           "ACTIVE",
		Reason:             "Initial onboarding",
		ChangedByAccountID: actorID,
	})
	if err != nil {
		t.Fatalf("InsertMemberStatusHistory: %v", err)
	}

	_, hardDeleteErr := pool.Exec(ctx, "DELETE FROM members WHERE id = $1", m1.ID)
	if !errors.As(hardDeleteErr, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("expected PostgreSQL FK violation 23503 on hard delete with history, got %v", hardDeleteErr)
	}

	// 4. Department projection + filtering + search
	m2, err := queries.CreateMember(ctx, sqlc.CreateMemberParams{
		ID:                  uuid.New(),
		ClubID:              clubA,
		MemberCode:          "HAU-002",
		FullName:            "Tran Lan Media",
		CurrentDepartmentID: pgtype.UUID{Bytes: deptMedia, Valid: true},
		Status:              "ON_LEAVE",
	})
	if err != nil {
		t.Fatalf("CreateMember m2: %v", err)
	}
	createdMemberIDs = append(createdMemberIDs, m2.ID)

	deptFiltered, err := queries.ListMembers(ctx, sqlc.ListMembersParams{
		ClubID:       clubA,
		DepartmentID: pgtype.UUID{Bytes: deptArt, Valid: true},
		PageLimit:    20,
		PageOffset:   0,
	})
	if err != nil {
		t.Fatalf("ListMembers by department: %v", err)
	}
	if len(deptFiltered) != 1 || deptFiltered[0].ID != m1.ID {
		t.Fatalf("expected only m1 for deptArt, got %d rows", len(deptFiltered))
	}

	searchCount, err := queries.CountMembers(ctx, sqlc.CountMembersParams{
		ClubID:    clubA,
		QueryText: pgtype.Text{String: "lan", Valid: true},
	})
	if err != nil {
		t.Fatalf("CountMembers search: %v", err)
	}
	if searchCount != 1 {
		t.Fatalf("searchCount = %d, want 1", searchCount)
	}
}
