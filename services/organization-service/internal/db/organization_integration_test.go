package db_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/organization-service/internal/db/sqlc"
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

func TestOrganizationQueriesIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping organization DB integration test")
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
	memberID := uuid.New()
	startedAt := time.Now().UTC().Add(-2 * time.Second)

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id IN ($1, $2) AND created_at >= $3", clubAID, clubBID, startedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_position_appointments WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_department_assignments WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM positions WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM departments WHERE club_id IN ($1, $2)", clubAID, clubBID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM clubs WHERE id IN ($1, $2)", clubAID, clubBID)
	})

	// 1. Create Clubs, Departments, and Positions (CLUB and DEPARTMENT scopes).
	clubA, err := q.CreateClub(ctx, sqlc.CreateClubParams{
		ID:          clubAID,
		Code:        "ART-" + clubAID.String()[:8],
		Name:        "CLB Ve HAU",
		Description: pgtype.Text{String: "Architectural drawing club", Valid: true},
		Status:      "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateClub A: %v", err)
	}

	clubB, err := q.CreateClub(ctx, sqlc.CreateClubParams{
		ID:     clubBID,
		Code:   "MUSIC-" + clubBID.String()[:8],
		Name:   "CLB Music",
		Status: "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateClub B: %v", err)
	}

	deptArt, err := q.CreateDepartment(ctx, sqlc.CreateDepartmentParams{
		ID:     uuid.New(),
		ClubID: clubA.ID,
		Code:   "MYTHUAT",
		Name:   "Ban My Thuat",
		Status: "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateDepartment deptArt: %v", err)
	}

	deptMedia, err := q.CreateDepartment(ctx, sqlc.CreateDepartmentParams{
		ID:     uuid.New(),
		ClubID: clubA.ID,
		Code:   "TRUYENTHONG",
		Name:   "Ban Truyen Thong",
		Status: "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateDepartment deptMedia: %v", err)
	}

	deptClubB, err := q.CreateDepartment(ctx, sqlc.CreateDepartmentParams{
		ID:     uuid.New(),
		ClubID: clubB.ID,
		Code:   "VOCAL",
		Name:   "Ban Vocal",
		Status: "ACTIVE",
	})
	if err != nil {
		t.Fatalf("CreateDepartment deptClubB: %v", err)
	}

	posClubViceHead, err := q.CreatePosition(ctx, sqlc.CreatePositionParams{
		ID:     uuid.New(),
		ClubID: clubA.ID,
		Code:   "VICE_PRESIDENT",
		Name:   "Pho Chu Nhiem",
		Scope:  "CLUB",
	})
	if err != nil {
		t.Fatalf("CreatePosition CLUB: %v", err)
	}

	posDeptLead, err := q.CreatePosition(ctx, sqlc.CreatePositionParams{
		ID:     uuid.New(),
		ClubID: clubA.ID,
		Code:   "DEPT_HEAD",
		Name:   "Truong Ban",
		Scope:  "DEPARTMENT",
	})
	if err != nil {
		t.Fatalf("CreatePosition DEPARTMENT: %v", err)
	}

	depts, err := q.ListDepartments(ctx, clubA.ID)
	if err != nil || len(depts) != 2 {
		t.Fatalf("ListDepartments: len=%d err=%v", len(depts), err)
	}
	positions, err := q.ListPositions(ctx, clubA.ID)
	if err != nil || len(positions) != 2 {
		t.Fatalf("ListPositions: len=%d err=%v", len(positions), err)
	}

	// 2. Single-active-department constraint & atomic transfer history.
	t0 := time.Now().UTC().Add(-10 * time.Minute)
	_, err = q.InsertDepartmentAssignment(ctx, sqlc.InsertDepartmentAssignmentParams{
		ID:                  uuid.New(),
		ClubID:              clubA.ID,
		MemberID:            memberID,
		DepartmentID:        deptArt.ID,
		StartDate:           t0,
		AssignedByAccountID: actorID,
		Note:                pgtype.Text{String: "Initial assignment", Valid: true},
	})
	if err != nil {
		t.Fatalf("InsertDepartmentAssignment initial: %v", err)
	}

	_, err = q.InsertDepartmentAssignment(ctx, sqlc.InsertDepartmentAssignmentParams{
		ID:                  uuid.New(),
		ClubID:              clubA.ID,
		MemberID:            memberID,
		DepartmentID:        deptMedia.ID,
		StartDate:           t0.Add(time.Minute),
		AssignedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23505")

	// Close first active assignment, then transfer to deptMedia.
	t1 := t0.Add(5 * time.Minute)
	closed, err := q.CloseActiveDepartmentAssignment(ctx, sqlc.CloseActiveDepartmentAssignmentParams{
		EndDate:  pgtype.Timestamptz{Time: t1, Valid: true},
		Note:     pgtype.Text{String: "Transferred to media", Valid: true},
		ClubID:   clubA.ID,
		MemberID: memberID,
	})
	if err != nil || !closed.EndDate.Valid {
		t.Fatalf("CloseActiveDepartmentAssignment: err=%v closed=%+v", err, closed)
	}

	_, err = q.InsertDepartmentAssignment(ctx, sqlc.InsertDepartmentAssignmentParams{
		ID:                  uuid.New(),
		ClubID:              clubA.ID,
		MemberID:            memberID,
		DepartmentID:        deptMedia.ID,
		StartDate:           t1,
		AssignedByAccountID: actorID,
		Note:                pgtype.Text{String: "Joined media team", Valid: true},
	})
	if err != nil {
		t.Fatalf("InsertDepartmentAssignment transfer: %v", err)
	}

	deptHistory, err := q.ListMemberDepartmentAssignments(ctx, sqlc.ListMemberDepartmentAssignmentsParams{
		ClubID:   clubA.ID,
		MemberID: memberID,
	})
	if err != nil || len(deptHistory) != 2 {
		t.Fatalf("ListMemberDepartmentAssignments: len=%d err=%v", len(deptHistory), err)
	}

	// 3. Cross-club composite FK (department_id, club_id) blocks assigning Club A member to Club B dept.
	_, err = q.InsertDepartmentAssignment(ctx, sqlc.InsertDepartmentAssignmentParams{
		ID:                  uuid.New(),
		ClubID:              clubA.ID,
		MemberID:            uuid.New(),
		DepartmentID:        deptClubB.ID,
		StartDate:           time.Now().UTC(),
		AssignedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23503")

	// 4. Position scope CHECK (23514) and composite FK (position_id, club_id, scope) (23503).
	_, err = q.InsertPositionAppointment(ctx, sqlc.InsertPositionAppointmentParams{
		ID:                   uuid.New(),
		ClubID:               clubA.ID,
		MemberID:             memberID,
		PositionID:           posClubViceHead.ID,
		Scope:                "CLUB",
		DepartmentID:         pgtype.UUID{Bytes: deptMedia.ID, Valid: true}, // invalid for CLUB scope
		StartDate:            time.Now().UTC(),
		AppointedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23514")

	_, err = q.InsertPositionAppointment(ctx, sqlc.InsertPositionAppointmentParams{
		ID:                   uuid.New(),
		ClubID:               clubA.ID,
		MemberID:             memberID,
		PositionID:           posDeptLead.ID, // defined as DEPARTMENT scope
		Scope:                "CLUB",         // mismatched scope
		DepartmentID:         pgtype.UUID{},
		StartDate:            time.Now().UTC(),
		AppointedByAccountID: actorID,
	})
	assertPgErrorCode(t, err, "23503")

	// Concurrent valid appointments: CLUB position + DEPARTMENT position simultaneously.
	apptClub, err := q.InsertPositionAppointment(ctx, sqlc.InsertPositionAppointmentParams{
		ID:                   uuid.New(),
		ClubID:               clubA.ID,
		MemberID:             memberID,
		PositionID:           posClubViceHead.ID,
		Scope:                "CLUB",
		DepartmentID:         pgtype.UUID{},
		StartDate:            time.Now().UTC(),
		AppointedByAccountID: actorID,
	})
	if err != nil {
		t.Fatalf("InsertPositionAppointment CLUB: %v", err)
	}

	_, err = q.InsertPositionAppointment(ctx, sqlc.InsertPositionAppointmentParams{
		ID:                   uuid.New(),
		ClubID:               clubA.ID,
		MemberID:             memberID,
		PositionID:           posDeptLead.ID,
		Scope:                "DEPARTMENT",
		DepartmentID:         pgtype.UUID{Bytes: deptMedia.ID, Valid: true},
		StartDate:            time.Now().UTC(),
		AppointedByAccountID: actorID,
	})
	if err != nil {
		t.Fatalf("InsertPositionAppointment DEPARTMENT: %v", err)
	}

	revoked, err := q.RevokePositionAppointment(ctx, sqlc.RevokePositionAppointmentParams{
		Note:   pgtype.Text{String: "End of term", Valid: true},
		ClubID: clubA.ID,
		ID:     apptClub.ID,
	})
	if err != nil || !revoked.EndDate.Valid {
		t.Fatalf("RevokePositionAppointment: err=%v revoked=%+v", err, revoked)
	}

	appts, err := q.ListMemberPositionAppointments(ctx, sqlc.ListMemberPositionAppointmentsParams{
		ClubID:   clubA.ID,
		MemberID: memberID,
	})
	if err != nil || len(appts) != 2 {
		t.Fatalf("ListMemberPositionAppointments: len=%d err=%v", len(appts), err)
	}

	// 5. Local audit_logs insertion.
	if _, err := q.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		ID:             uuid.New(),
		ClubID:         pgtype.UUID{Bytes: clubA.ID, Valid: true},
		ActorAccountID: pgtype.UUID{Bytes: actorID, Valid: true},
		Action:         "DEPARTMENT_TRANSFERRED",
		EntityType:     "member",
		EntityID:       pgtype.UUID{Bytes: memberID, Valid: true},
		Metadata:       []byte(`{"department":"TRUYENTHONG"}`),
	}); err != nil {
		t.Fatalf("InsertAuditLog: %v", err)
	}
}
