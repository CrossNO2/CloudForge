package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/organization-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/organization-service/internal/organization"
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

func doJSONRequest(t *testing.T, router http.Handler, method, path string, body any, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestOrganizationEndToEndIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping organization HTTP integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	verifier, err := auth.NewVerifier(testJWTSecret, "clubhub-identity")
	if err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}

	type projectionCall struct {
		Path         string
		DepartmentID string
	}
	var (
		mu              sync.Mutex
		projectionCalls []projectionCall
	)
	mockMemberSvc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			DepartmentID string `json:"department_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		projectionCalls = append(projectionCalls, projectionCall{
			Path:         r.URL.Path,
			DepartmentID: body.DepartmentID,
		})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer mockMemberSvc.Close()

	notifier := organization.NewHTTPProjectionNotifier(mockMemberSvc.URL)
	svc := organization.NewService(pool, notifier, testLogger())
	handler := NewOrganizationHandler(svc, testLogger())
	router := NewRouter(testLogger(), pool, verifier, handler)

	superAdminToken := issueTestJWT(t, uuid.New(), "superadmin@cloudforge.dev", []auth.RoleBinding{
		{RoleCode: "SUPER_ADMIN"},
	})
	tempClubID := uuid.New()
	unauthClubAdminToken := issueTestJWT(t, uuid.New(), "tempadmin@club.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &tempClubID},
	})

	var createdClubID uuid.UUID
	testStartedAt := time.Now().UTC().Add(-2 * time.Second)
	t.Cleanup(func() {
		if createdClubID == uuid.Nil {
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", createdClubID, testStartedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_position_appointments WHERE club_id = $1", createdClubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_department_assignments WHERE club_id = $1", createdClubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM positions WHERE club_id = $1", createdClubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM departments WHERE club_id = $1", createdClubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM clubs WHERE id = $1", createdClubID)
	})

	// 1. CLUB_ADMIN is denied creating a club (403); SUPER_ADMIN creates a club (201).
	rec := doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs", map[string]any{
		"code": "FORBIDDEN",
		"name": "Unauthorized Club",
	}, unauthClubAdminToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("club admin create club status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	clubCode := "VEHAU-" + uuid.NewString()[:8]
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs", map[string]any{
		"code":        clubCode,
		"name":        "CLB Ve HAU",
		"description": "University drawing club",
	}, superAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("super admin create club status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var club organization.ClubView
	if err := json.Unmarshal(rec.Body.Bytes(), &club); err != nil {
		t.Fatalf("unmarshal club: %v", err)
	}
	createdClubID = club.ID

	clubAdminToken := issueTestJWT(t, uuid.New(), "admin@vehau.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &club.ID},
	})
	baseClubPath := fmt.Sprintf("/api/v1/clubs/%s", club.ID)

	// 2. CLUB_ADMIN creates 2 departments (MYTHUAT, TRUYENTHONG) and 2 positions (CLUB, DEPARTMENT).
	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/departments", map[string]any{
		"code": "MYTHUAT",
		"name": "Ban My Thuat",
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create deptArt status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var deptArt organization.DepartmentView
	if err := json.Unmarshal(rec.Body.Bytes(), &deptArt); err != nil {
		t.Fatalf("unmarshal deptArt: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/departments", map[string]any{
		"code": "TRUYENTHONG",
		"name": "Ban Truyen Thong",
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create deptMedia status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var deptMedia organization.DepartmentView
	if err := json.Unmarshal(rec.Body.Bytes(), &deptMedia); err != nil {
		t.Fatalf("unmarshal deptMedia: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/positions", map[string]any{
		"code":  "VICE_PRESIDENT",
		"name":  "Pho Chu Nhiem",
		"scope": "CLUB",
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create club position status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var posClub organization.PositionView
	if err := json.Unmarshal(rec.Body.Bytes(), &posClub); err != nil {
		t.Fatalf("unmarshal posClub: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/positions", map[string]any{
		"code":  "DEPT_HEAD",
		"name":  "Truong Ban",
		"scope": "DEPARTMENT",
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create dept position status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var posDept organization.PositionView
	if err := json.Unmarshal(rec.Body.Bytes(), &posDept); err != nil {
		t.Fatalf("unmarshal posDept: %v", err)
	}

	deptLeaderArtToken := issueTestJWT(t, uuid.New(), "artlead@vehau.edu", []auth.RoleBinding{
		{RoleCode: "DEPARTMENT_LEADER", ClubID: &club.ID, DepartmentID: &deptArt.ID},
	})
	memberID := uuid.New()

	// 3. DEPARTMENT_LEADER (Art) scoped boundary checks.
	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/departments", map[string]any{
		"code": "HACKED",
		"name": "Unauthorized Dept",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader create department status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/department-assignment", baseClubPath, memberID), map[string]any{
		"department_id": deptArt.ID,
	}, deptLeaderArtToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader assign department status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/position-appointments", baseClubPath, memberID), map[string]any{
		"position_id": posClub.ID,
	}, deptLeaderArtToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader appoint CLUB position status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/position-appointments", baseClubPath, memberID), map[string]any{
		"position_id":   posDept.ID,
		"department_id": deptMedia.ID,
	}, deptLeaderArtToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader appoint another dept status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	// DEPARTMENT_LEADER (Art) IS allowed to appoint & revoke DEPT_HEAD inside Art.
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/position-appointments", baseClubPath, memberID), map[string]any{
		"position_id":   posDept.ID,
		"department_id": deptArt.ID,
		"note":          "Promoted in Art",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("dept leader appoint own dept status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var artAppt organization.PositionAppointmentView
	if err := json.Unmarshal(rec.Body.Bytes(), &artAppt); err != nil {
		t.Fatalf("unmarshal artAppt: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/position-appointments/%s/revoke", baseClubPath, artAppt.ID), map[string]any{
		"note": "Rotation complete",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("dept leader revoke own dept status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var revokedAppt organization.PositionAppointmentView
	if err := json.Unmarshal(rec.Body.Bytes(), &revokedAppt); err != nil {
		t.Fatalf("unmarshal revokedAppt: %v", err)
	}
	if revokedAppt.EndDate == nil {
		t.Fatalf("expected revoked appointment end_date to be set")
	}

	// 4. CLUB_ADMIN assigns member to Art, rejects duplicate assign (409), transfers to Media (201), fires projection hook.
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/department-assignment", baseClubPath, memberID), map[string]any{
		"department_id": deptArt.ID,
		"note":          "Initial Art placement",
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("assign deptArt status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/department-assignment", baseClubPath, memberID), map[string]any{
		"department_id": deptArt.ID,
	}, clubAdminToken)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate assign same dept status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/department-assignment", baseClubPath, memberID), map[string]any{
		"department_id": deptMedia.ID,
		"note":          "Transferred to Media",
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("transfer deptMedia status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}

	mu.Lock()
	gotProjCount := len(projectionCalls)
	var firstProj, secondProj projectionCall
	if gotProjCount >= 2 {
		firstProj = projectionCalls[0]
		secondProj = projectionCalls[1]
	}
	mu.Unlock()
	if gotProjCount != 2 || firstProj.DepartmentID != deptArt.ID.String() || secondProj.DepartmentID != deptMedia.ID.String() {
		t.Fatalf("unexpected projection calls: count=%d calls=%+v", gotProjCount, projectionCalls)
	}

	// 5. CLUB_ADMIN position scope validation (422 if CLUB position has department_id) and valid concurrent CLUB appointment.
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/position-appointments", baseClubPath, memberID), map[string]any{
		"position_id":   posClub.ID,
		"department_id": deptMedia.ID,
	}, clubAdminToken)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("CLUB position with department_id status = %d, want 422 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/members/%s/position-appointments", baseClubPath, memberID), map[string]any{
		"position_id": posClub.ID,
		"note":        "Vice President",
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("appoint CLUB position status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}

	// 6. GET /members/{member_id}/organization-history returns active Media dept + 2 dept assignments + 2 position appointments.
	rec = doJSONRequest(t, router, http.MethodGet, fmt.Sprintf("%s/members/%s/organization-history", baseClubPath, memberID), nil, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("get organization history status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var history organization.MemberOrganizationHistoryView
	if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
		t.Fatalf("unmarshal history: %v", err)
	}
	if history.CurrentDepartment == nil || history.CurrentDepartment.DepartmentID != deptMedia.ID {
		t.Fatalf("expected current_department = %s, got %+v", deptMedia.ID, history.CurrentDepartment)
	}
	if len(history.DepartmentAssignments) != 2 {
		t.Fatalf("expected 2 department_assignments, got %d", len(history.DepartmentAssignments))
	}
	if len(history.PositionAppointments) != 2 {
		t.Fatalf("expected 2 position_appointments, got %d", len(history.PositionAppointments))
	}

	// 7. Verify audit_logs persisted all key organization actions.
	requiredActions := []string{
		"CLUB_CREATED",
		"DEPARTMENT_ASSIGNED",
		"DEPARTMENT_TRANSFERRED",
		"POSITION_APPOINTED",
		"POSITION_REVOKED",
	}
	for _, action := range requiredActions {
		var cnt int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE club_id = $1 AND action = $2", club.ID, action).Scan(&cnt); err != nil {
			t.Fatalf("query audit_logs for %s: %v", action, err)
		}
		if cnt == 0 {
			t.Fatalf("expected audit_logs entry for action %s, got 0", action)
		}
	}
}
