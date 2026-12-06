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

func TestAuthEndToEndIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping auth HTTP integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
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
	svc := auth.NewService(pool, tm, 24*time.Hour, testLogger())
	handler := NewAuthHandler(svc, testLogger())
	router := NewRouter(testLogger(), pool, tm, handler)

	unique := uuid.NewString()[:8]
	email := "Member." + unique + "@ClubHub.Edu"
	password := "ClubHubPass123!"
	var createdAccountID string

	t.Cleanup(func() {
		if createdAccountID == "" {
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM accounts WHERE id = $1", createdAccountID)
	})

	// 1. Validation error on short password
	rec := doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":     email,
		"password":  "short",
		"full_name": "Test User",
	}, "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("register invalid password status = %d, want 422 (body: %s)", rec.Code, rec.Body.String())
	}

	// 2. Successful registration
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":     email,
		"password":  password,
		"full_name": "ClubHub Auth User",
	}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var regResp auth.AccountView
	if err := json.Unmarshal(rec.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("unmarshal register response: %v", err)
	}
	createdAccountID = regResp.ID.String()

	// 3. Duplicate registration (case-insensitive) -> 409
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":     "member." + unique + "@clubhub.edu",
		"password":  password,
		"full_name": "Duplicate User",
	}, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d, want 409 (body: %s)", rec.Code, rec.Body.String())
	}

	// 4. Wrong password -> 401
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": "WrongPassword!",
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password login status = %d, want 401", rec.Code)
	}

	// 5. Valid login -> 200 with access_token and refresh_token
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var loginResp auth.AuthResult
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("unmarshal login response: %v", err)
	}
	if loginResp.AccessToken == "" || loginResp.RefreshToken == "" {
		t.Fatal("expected non-empty access_token and refresh_token")
	}

	// 6. GET /api/v1/auth/me without token -> 401; with Bearer token -> 200
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /me status = %d, want 401", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodGet, "/api/v1/auth/me", nil, loginResp.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated /me status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// 7. Refresh token rotation: token1 -> token2
	token1 := loginResp.RefreshToken
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": token1,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh rotation status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var rotatedPair auth.TokenPair
	if err := json.Unmarshal(rec.Body.Bytes(), &rotatedPair); err != nil {
		t.Fatalf("unmarshal rotated token pair: %v", err)
	}
	token2 := rotatedPair.RefreshToken
	if token2 == "" || token2 == token1 {
		t.Fatal("expected a new rotated refresh token")
	}

	// 8. Reuse detection: replaying revoked token1 -> 401 AND revokes token2 in the same family
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": token1,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reused token1 status = %d, want 401", rec.Code)
	}
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": token2,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("family-revoked token2 status = %d, want 401", rec.Code)
	}

	// 9. Fresh login + Logout -> refresh fails with 401
	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("second login status = %d, want 200", rec.Code)
	}
	var secondLogin auth.AuthResult
	if err := json.Unmarshal(rec.Body.Bytes(), &secondLogin); err != nil {
		t.Fatalf("unmarshal second login: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/logout", map[string]string{
		"refresh_token": secondLogin.RefreshToken,
	}, secondLogin.AccessToken)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204 (body: %s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": secondLogin.RefreshToken,
	}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout status = %d, want 401", rec.Code)
	}
}
