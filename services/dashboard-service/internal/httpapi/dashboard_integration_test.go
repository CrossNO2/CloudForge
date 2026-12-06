package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/dashboard"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testJWTSecret = "integration-test-jwt-secret-min-32-chars"

func issueTestJWT(t *testing.T, accountID uuid.UUID, email string, roles []auth.RoleBinding) string {
	t.Helper()
	now := time.Now().UTC()
	claims := auth.AccessClaims{
		AccountID: accountID,
		Email:     email,
		Roles:     roles,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "clubhub-identity",
			Subject:   accountID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(15 * time.Minute)),
			ID:        uuid.NewString(),
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("sign test jwt: %v", err)
	}
	return tok
}

func doGETRequest(t *testing.T, router http.Handler, path, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestDashboardAndAuditEndToEndIntegration(t *testing.T) {
	idDSN := os.Getenv("TEST_IDENTITY_DATABASE_URL")
	memDSN := os.Getenv("TEST_MEMBER_DATABASE_URL")
	orgDSN := os.Getenv("TEST_ORGANIZATION_DATABASE_URL")
	evDSN := os.Getenv("TEST_EVENT_DATABASE_URL")
	attDSN := os.Getenv("TEST_ATTENDANCE_DATABASE_URL")
	if idDSN == "" || memDSN == "" || orgDSN == "" || evDSN == "" || attDSN == "" {
		t.Skip("TEST_*_DATABASE_URL env vars not all set; skipping dashboard multi-DB integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	open := func(name, dsn string) *pgxpool.Pool {
		p, err := pgxpool.New(ctx, dsn)
		if err != nil {
			t.Fatalf("pgxpool.New (%s): %v", name, err)
		}
		t.Cleanup(p.Close)
		return p
	}

	idPool := open("identity", idDSN)
	memPool := open("member", memDSN)
	orgPool := open("organization", orgDSN)
	evPool := open("event", evDSN)
	attPool := open("attendance", attDSN)

	verifier, err := auth.NewVerifier(testJWTSecret, "clubhub-identity")
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}

	svc := dashboard.NewService(dashboard.Pools{
		Identity:     idPool,
		Member:       memPool,
		Organization: orgPool,
		Event:        evPool,
		Attendance:   attPool,
	}, testLogger())
	handler := NewDashboardHandler(svc, testLogger())
	router := NewRouter(testLogger(), idPool, verifier, handler)

	clubID := uuid.New()
	deptArtID := uuid.New()
	deptMediaID := uuid.New()
	actorID := uuid.New()
	uniCohortID := uuid.New()
	clubCohortID := uuid.New()
	member1 := uuid.New()
	member2 := uuid.New()
	member3 := uuid.New()
	event1 := uuid.New()
	event2 := uuid.New()
	session1 := uuid.New()
	startedAt := time.Now().UTC().Add(-5 * time.Second)

	t.Cleanup(func() {
		cCtx, cCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cCancel()
		_, _ = idPool.Exec(cCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, startedAt)

		_, _ = memPool.Exec(cCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, startedAt)
		_, _ = memPool.Exec(cCtx, "DELETE FROM members WHERE club_id = $1", clubID)
		_, _ = memPool.Exec(cCtx, "DELETE FROM university_cohorts WHERE club_id = $1", clubID)
		_, _ = memPool.Exec(cCtx, "DELETE FROM club_cohorts WHERE club_id = $1", clubID)

		_, _ = orgPool.Exec(cCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, startedAt)
		_, _ = orgPool.Exec(cCtx, "DELETE FROM positions WHERE club_id = $1", clubID)
		_, _ = orgPool.Exec(cCtx, "DELETE FROM departments WHERE club_id = $1", clubID)
		_, _ = orgPool.Exec(cCtx, "DELETE FROM clubs WHERE id = $1", clubID)

		_, _ = evPool.Exec(cCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, startedAt)
		_, _ = evPool.Exec(cCtx, "DELETE FROM event_participants WHERE club_id = $1", clubID)
		_, _ = evPool.Exec(cCtx, "DELETE FROM events WHERE club_id = $1", clubID)

		_, _ = attPool.Exec(cCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, startedAt)
		_, _ = attPool.Exec(cCtx, "DELETE FROM attendance_records WHERE club_id = $1", clubID)
		_, _ = attPool.Exec(cCtx, "DELETE FROM attendance_sessions WHERE club_id = $1", clubID)
	})

	// Seed organization_db.
	if _, err := orgPool.Exec(ctx,
		`INSERT INTO clubs (id, code, name, status) VALUES ($1, $2, 'CLB Ve HAU', 'ACTIVE')`,
		clubID, "DASH-"+clubID.String()[:8],
	); err != nil {
		t.Fatalf("seed club: %v", err)
	}
	if _, err := orgPool.Exec(ctx,
		`INSERT INTO departments (id, club_id, code, name, status) VALUES ($1, $3, 'ART', 'Ban My Thuat', 'ACTIVE'), ($2, $3, 'MEDIA', 'Ban Truyen Thong', 'ACTIVE')`,
		deptArtID, deptMediaID, clubID,
	); err != nil {
		t.Fatalf("seed departments: %v", err)
	}
	if _, err := orgPool.Exec(ctx,
		`INSERT INTO positions (id, club_id, code, name, scope) VALUES ($1, $2, 'DEPT_HEAD', 'Truong Ban', 'DEPARTMENT')`,
		uuid.New(), clubID,
	); err != nil {
		t.Fatalf("seed position: %v", err)
	}

	// Seed member_db: 2 ACTIVE (1 missing_from_source=true in Art), 1 ALUMNI (in Media).
	if _, err := memPool.Exec(ctx,
		`INSERT INTO university_cohorts (id, club_id, code, label) VALUES ($1, $2, 'K24', 'Khoa 2024')`,
		uniCohortID, clubID,
	); err != nil {
		t.Fatalf("seed university_cohort: %v", err)
	}
	if _, err := memPool.Exec(ctx,
		`INSERT INTO club_cohorts (id, club_id, code, label) VALUES ($1, $2, 'GEN12', 'The he 12')`,
		clubCohortID, clubID,
	); err != nil {
		t.Fatalf("seed club_cohort: %v", err)
	}
	if _, err := memPool.Exec(ctx, `
INSERT INTO members (id, club_id, member_code, full_name, status, university_cohort_id, club_cohort_id, current_department_id, missing_from_source)
VALUES
  ($1, $4, 'M01', 'Nguyen Van A', 'ACTIVE', $5, $6, $7, FALSE),
  ($2, $4, 'M02', 'Tran Thi B', 'ACTIVE', $5, $6, $7, TRUE),
  ($3, $4, 'M03', 'Le Van C', 'ALUMNI', $5, $6, $8, FALSE)`,
		member1, member2, member3, clubID, uniCohortID, clubCohortID, deptArtID, deptMediaID,
	); err != nil {
		t.Fatalf("seed members: %v", err)
	}

	// Seed event_db: event1 PUBLISHED (Art, 1 REGISTERED participant), event2 DRAFT (Media).
	now := time.Now().UTC()
	if _, err := evPool.Exec(ctx, `
INSERT INTO events (id, club_id, department_id, title, starts_at, ends_at, capacity, registered_count, status, created_by_account_id)
VALUES
  ($1, $3, $4, 'Art Exhibition', $6, $7, 30, 1, 'PUBLISHED', $8),
  ($2, $3, $5, 'Media Planning', $6, $7, 15, 0, 'DRAFT', $8)`,
		event1, event2, clubID, deptArtID, deptMediaID, now.Add(24*time.Hour), now.Add(26*time.Hour), actorID,
	); err != nil {
		t.Fatalf("seed events: %v", err)
	}
	if _, err := evPool.Exec(ctx, `
INSERT INTO event_participants (id, club_id, event_id, member_id, status, added_by_account_id)
VALUES ($1, $2, $3, $4, 'REGISTERED', $5)`,
		uuid.New(), clubID, event1, member1, actorID,
	); err != nil {
		t.Fatalf("seed event participant: %v", err)
	}

	// Seed attendance_db: 1 OPEN session on event1 with 2 PRESENT + 1 ABSENT (attendance_rate = 2/3).
	if _, err := attPool.Exec(ctx, `
INSERT INTO attendance_sessions (id, club_id, event_id, name, session_type, starts_at, ends_at, status, created_by_account_id)
VALUES ($1, $2, $3, 'Morning Session', 'MORNING', $4, $5, 'OPEN', $6)`,
		session1, clubID, event1, now.Add(24*time.Hour), now.Add(25*time.Hour), actorID,
	); err != nil {
		t.Fatalf("seed attendance session: %v", err)
	}
	if _, err := attPool.Exec(ctx, `
INSERT INTO attendance_records (id, club_id, session_id, event_id, member_id, status, recorded_by_account_id)
VALUES
  ($1, $4, $5, $6, $7, 'PRESENT', $10),
  ($2, $4, $5, $6, $8, 'PRESENT', $10),
  ($3, $4, $5, $6, $9, 'ABSENT', $10)`,
		uuid.New(), uuid.New(), uuid.New(), clubID, session1, event1, member1, member2, member3, actorID,
	); err != nil {
		t.Fatalf("seed attendance records: %v", err)
	}

	// Seed 1 audit_log in each of the 5 DBs with distinct timestamps.
	baseT := time.Now().UTC()
	if _, err := idPool.Exec(ctx,
		`INSERT INTO audit_logs (id, club_id, action, entity_type, metadata, created_at) VALUES ($1, $2, 'ADMIN_ACCOUNT_CREATED', 'account', '{}'::jsonb, $3)`,
		uuid.New(), clubID, baseT.Add(-4*time.Minute),
	); err != nil {
		t.Fatalf("seed identity audit_log: %v", err)
	}
	if _, err := memPool.Exec(ctx,
		`INSERT INTO audit_logs (id, club_id, actor_account_id, action, entity_type, metadata, created_at) VALUES ($1, $2, $3, 'MEMBER_CREATED', 'member', '{}'::jsonb, $4)`,
		uuid.New(), clubID, actorID, baseT.Add(-3*time.Minute),
	); err != nil {
		t.Fatalf("seed member audit_log: %v", err)
	}
	if _, err := orgPool.Exec(ctx,
		`INSERT INTO audit_logs (id, club_id, actor_account_id, action, entity_type, metadata, created_at) VALUES ($1, $2, $3, 'DEPARTMENT_ASSIGNED', 'department_assignment', '{}'::jsonb, $4)`,
		uuid.New(), clubID, actorID, baseT.Add(-2*time.Minute),
	); err != nil {
		t.Fatalf("seed org audit_log: %v", err)
	}
	if _, err := evPool.Exec(ctx,
		`INSERT INTO audit_logs (id, club_id, actor_account_id, action, entity_type, metadata, created_at) VALUES ($1, $2, $3, 'EVENT_PUBLISHED', 'event', '{}'::jsonb, $4)`,
		uuid.New(), clubID, actorID, baseT.Add(-1*time.Minute),
	); err != nil {
		t.Fatalf("seed event audit_log: %v", err)
	}
	if _, err := attPool.Exec(ctx,
		`INSERT INTO audit_logs (id, club_id, actor_account_id, action, entity_type, metadata, created_at) VALUES ($1, $2, $3, 'ATTENDANCE_RECORDED', 'attendance_record', '{}'::jsonb, $4)`,
		uuid.New(), clubID, actorID, baseT,
	); err != nil {
		t.Fatalf("seed attendance audit_log: %v", err)
	}

	clubAdminToken := issueTestJWT(t, actorID, "admin@dash.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &clubID},
	})
	boardMemberToken := issueTestJWT(t, uuid.New(), "board@dash.edu", []auth.RoleBinding{
		{RoleCode: "BOARD_MEMBER", ClubID: &clubID},
	})
	deptLeaderArtToken := issueTestJWT(t, uuid.New(), "artlead@dash.edu", []auth.RoleBinding{
		{RoleCode: "DEPARTMENT_LEADER", ClubID: &clubID, DepartmentID: &deptArtID},
	})

	baseClubPath := fmt.Sprintf("/api/v1/clubs/%s", clubID)

	// 1. CLUB_ADMIN receives complete club overview across all DBs.
	rec := doGETRequest(t, router, baseClubPath+"/dashboard/overview", clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("club admin overview status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var ov dashboard.OverviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatalf("unmarshal overview: %v", err)
	}
	if ov.Members.Total != 3 || ov.Members.Active != 2 || ov.Members.Alumni != 1 || ov.Members.MissingFromSource != 1 {
		t.Fatalf("unexpected member stats: %+v", ov.Members)
	}
	if ov.Organization.ActiveDepartments != 2 || ov.Organization.PositionsCount != 1 {
		t.Fatalf("unexpected organization stats: %+v", ov.Organization)
	}
	if ov.Events.Total != 2 || ov.Events.Published != 1 || ov.Events.Draft != 1 || ov.Events.RegisteredParticipations != 1 {
		t.Fatalf("unexpected event stats: %+v", ov.Events)
	}
	if ov.Attendance.TotalSessions != 1 || ov.Attendance.PresentCount != 2 || ov.Attendance.AbsentCount != 1 || math.Abs(ov.Attendance.AttendanceRate-(2.0/3.0)) > 0.001 {
		t.Fatalf("unexpected attendance stats: %+v", ov.Attendance)
	}

	// 2. DEPARTMENT_LEADER (Art) sees Art-scoped overview (2 members, 1 event) and is DENIED audit-logs (403).
	rec = doGETRequest(t, router, baseClubPath+"/dashboard/overview", deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("dept leader overview status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var artOv dashboard.OverviewResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &artOv)
	if artOv.Members.Total != 2 || artOv.Events.Total != 1 {
		t.Fatalf("expected Art-scoped overview (members=2, events=1), got %+v / %+v", artOv.Members, artOv.Events)
	}

	rec = doGETRequest(t, router, baseClubPath+"/audit-logs", deptLeaderArtToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader audit-logs status = %d, want 403", rec.Code)
	}
	rec = doGETRequest(t, router, baseClubPath+"/audit-logs", boardMemberToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("board member audit-logs status = %d, want 403", rec.Code)
	}

	// 3. CLUB_ADMIN receives merged audit logs sorted descending from all 5 service DBs.
	rec = doGETRequest(t, router, baseClubPath+"/audit-logs?page=1&page_size=10", clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("club admin audit-logs status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var logPage dashboard.AuditLogPage
	if err := json.Unmarshal(rec.Body.Bytes(), &logPage); err != nil {
		t.Fatalf("unmarshal audit log page: %v", err)
	}
	if logPage.Pagination.TotalItems != 5 || len(logPage.Data) != 5 {
		t.Fatalf("expected 5 merged audit logs, got total=%d len=%d", logPage.Pagination.TotalItems, len(logPage.Data))
	}
	if logPage.Data[0].Action != "ATTENDANCE_RECORDED" || logPage.Data[4].Action != "ADMIN_ACCOUNT_CREATED" {
		t.Fatalf("unexpected descending order: first=%s last=%s", logPage.Data[0].Action, logPage.Data[4].Action)
	}

	// Filter by action=EVENT_PUBLISHED returns 1 row from event-service.
	rec = doGETRequest(t, router, baseClubPath+"/audit-logs?action=EVENT_PUBLISHED", clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("filtered audit-logs status = %d, want 200", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &logPage)
	if logPage.Pagination.TotalItems != 1 || len(logPage.Data) != 1 || logPage.Data[0].ServiceSource != "event-service" {
		t.Fatalf("unexpected filtered audit log result: %+v", logPage)
	}
}
