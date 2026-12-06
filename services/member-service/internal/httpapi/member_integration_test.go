package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/member-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/member-service/internal/member"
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

func TestMemberEndToEndIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping member HTTP integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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
	svc := member.NewService(pool, testLogger())
	handler := NewMemberHandler(svc, testLogger())
	router := NewRouter(testLogger(), pool, verifier, handler, nil)

	clubA := uuid.New()
	clubB := uuid.New()
	deptArt := uuid.New()
	deptMedia := uuid.New()

	clubAdminA := issueTestJWT(t, uuid.New(), "admin@clubA.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &clubA},
	})
	clubAdminB := issueTestJWT(t, uuid.New(), "admin@clubB.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &clubB},
	})
	deptLeaderArt := issueTestJWT(t, uuid.New(), "leader@clubA.edu", []auth.RoleBinding{
		{RoleCode: "DEPARTMENT_LEADER", ClubID: &clubA, DepartmentID: &deptArt},
	})

	testStartedAt := time.Now().UTC().Add(-1 * time.Second)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id IN ($1, $2) AND created_at >= $3", clubA, clubB, testStartedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_status_history WHERE club_id IN ($1, $2)", clubA, clubB)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM members WHERE club_id IN ($1, $2)", clubA, clubB)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM university_cohorts WHERE club_id IN ($1, $2)", clubA, clubB)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM club_cohorts WHERE club_id IN ($1, $2)", clubA, clubB)
	})

	// 1. Cohorts creation + duplicate 409
	rec := doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/university-cohorts", map[string]string{
		"code":  "K2024",
		"label": "Khoa K2024",
	}, clubAdminA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create university cohort status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var uniCohort member.CohortView
	_ = json.Unmarshal(rec.Body.Bytes(), &uniCohort)

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/university-cohorts", map[string]string{
		"code":  "k2024",
		"label": "Duplicate",
	}, clubAdminA)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate university cohort status = %d, want 409", rec.Code)
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/club-cohorts", map[string]string{
		"code":  "CLB_K2026",
		"label": "Gen 2026",
	}, clubAdminA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create club cohort status = %d, want 201", rec.Code)
	}
	var clubCohort member.CohortView
	_ = json.Unmarshal(rec.Body.Bytes(), &clubCohort)

	// 2. Create two members in different departments + duplicate member_code 409
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/members", map[string]any{
		"member_code":           "VE-001",
		"full_name":             "Nguyen An Art",
		"email":                 "an@hau.edu.vn",
		"university_cohort_id":  uniCohort.ID,
		"club_cohort_id":        clubCohort.ID,
		"current_department_id": deptArt,
		"joined_at":             "2026-10-01",
	}, clubAdminA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create m1 status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var m1 member.MemberView
	_ = json.Unmarshal(rec.Body.Bytes(), &m1)

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/members", map[string]any{
		"member_code":           "VE-001",
		"full_name":             "Duplicate Code",
		"current_department_id": deptArt,
	}, clubAdminA)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate member_code status = %d, want 409", rec.Code)
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/members", map[string]any{
		"member_code":           "VE-002",
		"full_name":             "Le Binh Media",
		"current_department_id": deptMedia,
	}, clubAdminA)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create m2 status = %d, want 201", rec.Code)
	}
	var m2 member.MemberView
	_ = json.Unmarshal(rec.Body.Bytes(), &m2)

	// 3. Cross-club isolation: Club B admin calling Club A -> 403
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/clubs/"+clubA.String()+"/members", nil, clubAdminB)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-club GET /members status = %d, want 403", rec.Code)
	}

	// 4. DEPARTMENT_LEADER scope enforcement:
	// Even when trying to query ?department_id=deptMedia, backend forces deptArt!
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/clubs/"+clubA.String()+"/members?department_id="+deptMedia.String(), nil, deptLeaderArt)
	if rec.Code != http.StatusOK {
		t.Fatalf("dept leader list members status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var deptPage member.MemberListPage
	_ = json.Unmarshal(rec.Body.Bytes(), &deptPage)
	if len(deptPage.Data) != 1 || deptPage.Data[0].ID != m1.ID {
		t.Fatalf("expected only m1 from deptArt, got %+v", deptPage.Data)
	}

	// Accessing or updating another department's member -> 403
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/clubs/"+clubA.String()+"/members/"+m2.ID.String(), nil, deptLeaderArt)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader get other dept member status = %d, want 403", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPatch, "/api/v1/clubs/"+clubA.String()+"/members/"+m2.ID.String(), map[string]string{
		"full_name": "Should Fail",
	}, deptLeaderArt)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader patch other dept member status = %d, want 403", rec.Code)
	}
	// Transitioning status as DEPARTMENT_LEADER -> 403
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/members/"+m1.ID.String()+"/status", map[string]string{
		"to_status": "ON_LEAVE",
		"reason":    "Not allowed",
	}, deptLeaderArt)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader transition status = %d, want 403", rec.Code)
	}

	// 5. Update profile (200) & Lifecycle status transitions + history
	rec = doJSONRequest(t, router, http.MethodPatch, "/api/v1/clubs/"+clubA.String()+"/members/"+m1.ID.String(), map[string]string{
		"hometown": "Hanoi",
	}, deptLeaderArt)
	if rec.Code != http.StatusOK {
		t.Fatalf("dept leader update own dept member status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/members/"+m1.ID.String()+"/status", map[string]string{
		"to_status": "REJOINED",
		"reason":    "Invalid direct ACTIVE -> REJOINED",
	}, clubAdminA)
	if rec.Code != http.StatusConflict {
		t.Fatalf("invalid transition ACTIVE->REJOINED status = %d, want 409", rec.Code)
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/members/"+m1.ID.String()+"/status", map[string]string{
		"to_status": "ON_LEAVE",
		"reason":    "Semester exams",
	}, clubAdminA)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid transition ACTIVE->ON_LEAVE status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/clubs/"+clubA.String()+"/members/"+m1.ID.String()+"/status-history", nil, clubAdminA)
	if rec.Code != http.StatusOK {
		t.Fatalf("status history status = %d, want 200", rec.Code)
	}
	var histResp struct {
		Data []member.StatusHistoryView `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &histResp)
	if len(histResp.Data) != 2 {
		t.Fatalf("status history count = %d, want 2", len(histResp.Data))
	}

	// 6. Search, filter, and pagination
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/clubs/"+clubA.String()+"/members?q=Binh&page=1&page_size=1", nil, clubAdminA)
	if rec.Code != http.StatusOK {
		t.Fatalf("search members status = %d, want 200", rec.Code)
	}
	var searchPage member.MemberListPage
	_ = json.Unmarshal(rec.Body.Bytes(), &searchPage)
	if searchPage.Pagination.TotalItems != 1 || len(searchPage.Data) != 1 || searchPage.Data[0].ID != m2.ID {
		t.Fatalf("unexpected search page: %+v", searchPage)
	}

	// 7. Audit logs verification
	for _, action := range []string{"MEMBER_CREATED", "MEMBER_UPDATED", "MEMBER_STATUS_CHANGED"} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE club_id = $1 AND action = $2 AND created_at >= $3", clubA, action, testStartedAt).Scan(&count); err != nil {
			t.Fatalf("query audit_logs %s: %v", action, err)
		}
		if count == 0 {
			t.Fatalf("expected audit_logs entry for %s", action)
		}
	}
}
