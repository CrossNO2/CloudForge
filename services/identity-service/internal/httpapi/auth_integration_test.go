package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/identity-service/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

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

func TestIdentityV3EndToEndAcceptance(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping v3.0 identity integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	tm, err := auth.NewTokenManager("integration-test-jwt-secret-min-32-chars", "clubhub-identity", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	svc := auth.NewService(pool, tm, 24*time.Hour, auth.ServiceOptions{
		MaxLoginAttempts: 3,
		LockDuration:     15 * time.Minute,
	}, testLogger())
	handler := NewAuthHandler(svc, testLogger())
	router := NewRouter(testLogger(), pool, tm, handler)

	unique := uuid.NewString()[:8]
	superEmail := "super." + unique + "@clubhub.edu"
	clubAdminEmail := "clubadmin." + unique + "@clubhub.edu"
	deptLeaderEmail := "leader." + unique + "@clubhub.edu"
	password := "ClubHubPass123!"
	clubA := uuid.New()
	clubB := uuid.New()
	deptX := uuid.New()

	var createdAccountIDs []uuid.UUID
	testStartedAt := time.Now().UTC().Add(-1 * time.Second)

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		for _, id := range createdAccountIDs {
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE actor_account_id = $1 OR entity_id = $1", id)
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM accounts WHERE id = $1", id)
		}
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE created_at >= $1 AND actor_account_id IS NULL", testStartedAt)
	})

	// AC2: Public /api/v1/auth/register must not exist (404)
	rec := doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":     superEmail,
		"password":  password,
		"full_name": "Public User",
	}, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("public /auth/register status = %d, want 404", rec.Code)
	}

	// AC2: Idempotent SUPER_ADMIN bootstrap
	created, err := svc.BootstrapSuperAdmin(ctx, superEmail, password, "Super Admin")
	if err != nil {
		t.Fatalf("BootstrapSuperAdmin first run: %v", err)
	}
	if !created {
		t.Fatal("expected BootstrapSuperAdmin to create initial super admin")
	}
	var superID uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT id FROM accounts WHERE email = $1", superEmail).Scan(&superID); err != nil {
		t.Fatalf("lookup bootstrapped super admin: %v", err)
	}
	createdAccountIDs = append(createdAccountIDs, superID)

	createdAgain, err := svc.BootstrapSuperAdmin(ctx, "other."+unique+"@clubhub.edu", password, "Duplicate Super")
	if err != nil {
		t.Fatalf("BootstrapSuperAdmin second run: %v", err)
	}
	if createdAgain {
		t.Fatal("expected second BootstrapSuperAdmin call to be idempotent no-op")
	}

	// AC3: SUPER_ADMIN login + /me + account_sessions check
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    superEmail,
		"password": password,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("super login status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var superLogin auth.AuthResult
	if err := json.Unmarshal(rec.Body.Bytes(), &superLogin); err != nil {
		t.Fatalf("unmarshal super login: %v", err)
	}

	var sessionCount int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM account_sessions WHERE account_id = $1 AND revoked_at IS NULL", superID).Scan(&sessionCount); err != nil {
		t.Fatalf("count account_sessions: %v", err)
	}
	if sessionCount != 1 {
		t.Fatalf("account_sessions count = %d, want 1", sessionCount)
	}

	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", nil, superLogin.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("/me status = %d, want 200", rec.Code)
	}

	// AC2: SUPER_ADMIN provisions CLUB_ADMIN for Club A (201) + duplicate email (409)
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/accounts", map[string]any{
		"email":     clubAdminEmail,
		"password":  password,
		"full_name": "Club A Admin",
		"role_code": "CLUB_ADMIN",
		"club_id":   clubA,
	}, superLogin.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("provision CLUB_ADMIN status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var clubAdminProv auth.ProvisionedAccountView
	if err := json.Unmarshal(rec.Body.Bytes(), &clubAdminProv); err != nil {
		t.Fatalf("unmarshal CLUB_ADMIN provision: %v", err)
	}
	createdAccountIDs = append(createdAccountIDs, clubAdminProv.Account.ID)

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/accounts", map[string]any{
		"email":     strings.ToUpper(clubAdminEmail),
		"password":  password,
		"full_name": "Duplicate Club Admin",
		"role_code": "CLUB_ADMIN",
		"club_id":   clubA,
	}, superLogin.AccessToken)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate email provision status = %d, want 409", rec.Code)
	}

	// CLUB_ADMIN logs in
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    clubAdminEmail,
		"password": password,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("club admin login status = %d, want 200", rec.Code)
	}
	var clubAdminLogin auth.AuthResult
	if err := json.Unmarshal(rec.Body.Bytes(), &clubAdminLogin); err != nil {
		t.Fatalf("unmarshal club admin login: %v", err)
	}

	// AC5: Negative RBAC tests for CLUB_ADMIN
	// 1) Cross-club access -> 403
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubB.String()+"/admin-accounts", map[string]any{
		"email":         deptLeaderEmail,
		"password":      password,
		"full_name":     "Cross Club Target",
		"role_code":     "DEPARTMENT_LEADER",
		"department_id": deptX,
	}, clubAdminLogin.AccessToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-club provision status = %d, want 403", rec.Code)
	}

	// 2) Privilege escalation via global /accounts -> 403
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/accounts", map[string]any{
		"email":     "escalate." + unique + "@clubhub.edu",
		"password":  password,
		"full_name": "Escalated Super",
		"role_code": "SUPER_ADMIN",
	}, clubAdminLogin.AccessToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("privilege escalation /accounts status = %d, want 403", rec.Code)
	}

	// 3) Privilege escalation inside own club (trying to grant CLUB_ADMIN) -> 403
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/admin-accounts", map[string]any{
		"email":     "escalate2." + unique + "@clubhub.edu",
		"password":  password,
		"full_name": "Escalated Club Admin",
		"role_code": "CLUB_ADMIN",
	}, clubAdminLogin.AccessToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("club admin granting CLUB_ADMIN status = %d, want 403", rec.Code)
	}

	// 4) Assigning non-login role MEMBER -> 422
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/admin-accounts", map[string]any{
		"email":     "memberlogin." + unique + "@clubhub.edu",
		"password":  password,
		"full_name": "Not Allowed Member",
		"role_code": "MEMBER",
	}, clubAdminLogin.AccessToken)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("assigning non-login role MEMBER status = %d, want 422 (body: %s)", rec.Code, rec.Body.String())
	}

	// AC2: CLUB_ADMIN provisions DEPARTMENT_LEADER inside Club A -> 201
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/admin-accounts", map[string]any{
		"email":         deptLeaderEmail,
		"password":      password,
		"full_name":     "Dept X Leader",
		"role_code":     "DEPARTMENT_LEADER",
		"department_id": deptX,
	}, clubAdminLogin.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("provision DEPARTMENT_LEADER status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var leaderProv auth.ProvisionedAccountView
	if err := json.Unmarshal(rec.Body.Bytes(), &leaderProv); err != nil {
		t.Fatalf("unmarshal leader provision: %v", err)
	}
	createdAccountIDs = append(createdAccountIDs, leaderProv.Account.ID)

	// Grant & Revoke BOARD_MEMBER role on leader account (AC5 + AC6 audit)
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/accounts/"+leaderProv.Account.ID.String()+"/roles", map[string]any{
		"role_code": "BOARD_MEMBER",
	}, clubAdminLogin.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("grant BOARD_MEMBER status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var grantedRole auth.RoleBinding
	if err := json.Unmarshal(rec.Body.Bytes(), &grantedRole); err != nil {
		t.Fatalf("unmarshal granted role: %v", err)
	}
	rec = doJSONRequest(t, router, http.MethodDelete, "/api/v1/clubs/"+clubA.String()+"/accounts/"+leaderProv.Account.ID.String()+"/roles/"+grantedRole.AssignmentID.String(), nil, clubAdminLogin.AccessToken)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke role status = %d, want 204", rec.Code)
	}

	// AC5: DEPARTMENT_LEADER cannot provision admin accounts -> 403
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    deptLeaderEmail,
		"password": password,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("leader login status = %d, want 200", rec.Code)
	}
	var leaderLogin auth.AuthResult
	if err := json.Unmarshal(rec.Body.Bytes(), &leaderLogin); err != nil {
		t.Fatalf("unmarshal leader login: %v", err)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/clubs/"+clubA.String()+"/admin-accounts", map[string]any{
		"email":         "subleader." + unique + "@clubhub.edu",
		"password":      password,
		"full_name":     "Unauthorized Sub",
		"role_code":     "DEPARTMENT_LEADER",
		"department_id": deptX,
	}, leaderLogin.AccessToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("DEPARTMENT_LEADER creating admin account status = %d, want 403", rec.Code)
	}

	// AC3: Refresh Rotation & Reuse Detection revokes token family + account_sessions
	token1 := leaderLogin.RefreshToken
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": token1,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh rotation status = %d, want 200", rec.Code)
	}
	var rotated auth.TokenPair
	if err := json.Unmarshal(rec.Body.Bytes(), &rotated); err != nil {
		t.Fatalf("unmarshal rotated token: %v", err)
	}
	// Replay token1 -> 401 and token2 is also invalidated
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": token1,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reused token1 status = %d, want 401", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": rotated.RefreshToken,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("family-revoked token2 status = %d, want 401", rec.Code)
	}

	// Logout test on clubAdminLogin -> 204 & refresh fails 401
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/logout", map[string]string{
		"refresh_token": clubAdminLogin.RefreshToken,
	}, clubAdminLogin.AccessToken)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": clubAdminLogin.RefreshToken,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout status = %d, want 401", rec.Code)
	}

	// Logout-all test: two active sessions for superAdmin -> logout-all -> both refresh tokens fail 401
	var superSess2 auth.AuthResult
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    superEmail,
		"password": password,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("second superAdmin login status = %d, want 200", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &superSess2); err != nil {
		t.Fatalf("unmarshal superSess2: %v", err)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/logout-all", nil, superSess2.AccessToken)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout-all status = %d, want 204", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": superLogin.RefreshToken,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh session 1 after logout-all status = %d, want 401", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": superSess2.RefreshToken,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh session 2 after logout-all status = %d, want 401", rec.Code)
	}

	// AC4: Login lockout after 3 failed attempts -> 429 even with correct password
	for i := 1; i <= 2; i++ {
		rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
			"email":    deptLeaderEmail,
			"password": "WrongPassword!",
		}, "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("failed login attempt %d status = %d, want 401", i, rec.Code)
		}
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    deptLeaderEmail,
		"password": "WrongPassword!",
	}, "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd failed login status = %d, want 429", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    deptLeaderEmail,
		"password": password,
	}, "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("login with right password while locked status = %d, want 429", rec.Code)
	}

	// AC6: Verify all expected security audit events persisted with zero secret leaks
	requiredActions := []string{
		"ADMIN_ACCOUNT_CREATED",
		"ROLE_GRANTED",
		"ROLE_REVOKED",
		"LOGIN_SUCCESS",
		"LOGIN_FAILED",
		"ACCOUNT_LOCKED",
		"TOKEN_REUSE_DETECTED",
	}
	for _, action := range requiredActions {
		var count int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE action = $1 AND created_at >= $2", action, testStartedAt).Scan(&count); err != nil {
			t.Fatalf("query audit_logs for %s: %v", action, err)
		}
		if count == 0 {
			t.Fatalf("expected at least 1 audit_logs row for action %s", action)
		}
	}

	var leakCount int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE created_at >= $1 AND metadata::text ILIKE $2", testStartedAt, "%"+password+"%").Scan(&leakCount); err != nil {
		t.Fatalf("check audit_logs secret leakage: %v", err)
	}
	if leakCount > 0 {
		t.Fatalf("detected %d audit_logs rows leaking password", leakCount)
	}
}
