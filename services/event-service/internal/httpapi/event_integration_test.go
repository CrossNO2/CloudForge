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

	"github.com/CrossNO2/CloudForge/services/event-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/event-service/internal/event"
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

func doJSONRequest(t *testing.T, router http.Handler, method, path string, body any, bearer string, headers ...map[string]string) *httptest.ResponseRecorder {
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
	for _, h := range headers {
		for k, v := range h {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestEventEndToEndIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping event HTTP integration test")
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

	clubID := uuid.New()
	deptArtID := uuid.New()
	deptMediaID := uuid.New()
	activeMember1 := uuid.New()
	activeMember2 := uuid.New()
	activeMember3 := uuid.New()
	inactiveMember := uuid.New()

	memberStatuses := map[uuid.UUID]string{
		activeMember1:  "ACTIVE",
		activeMember2:  "ACTIVE",
		activeMember3:  "ACTIVE",
		inactiveMember: "SUSPENDED",
	}

	mockMemberSvc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for id, st := range memberStatuses {
			expectedPath := fmt.Sprintf("/api/v1/clubs/%s/members/%s", clubID, id)
			if r.URL.Path == expectedPath {
				WriteJSON(w, http.StatusOK, map[string]string{"id": id.String(), "status": st})
				return
			}
		}
		WriteJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "NOT_FOUND"}})
	}))
	defer mockMemberSvc.Close()

	memberVerifier := event.NewHTTPMemberVerifier(mockMemberSvc.URL)
	svc := event.NewService(pool, memberVerifier, testLogger())
	handler := NewEventHandler(svc, testLogger())
	router := NewRouter(testLogger(), pool, verifier, handler)

	clubAdminToken := issueTestJWT(t, uuid.New(), "admin@eventclub.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &clubID},
	})
	deptLeaderArtToken := issueTestJWT(t, uuid.New(), "artlead@eventclub.edu", []auth.RoleBinding{
		{RoleCode: "DEPARTMENT_LEADER", ClubID: &clubID, DepartmentID: &deptArtID},
	})

	testStartedAt := time.Now().UTC().Add(-2 * time.Second)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, testStartedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM idempotency_keys WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM event_status_history WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM event_participants WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM events WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM event_categories WHERE club_id = $1", clubID)
	})

	baseClubPath := fmt.Sprintf("/api/v1/clubs/%s", clubID)

	// 1. DEPARTMENT_LEADER cannot create categories (403); CLUB_ADMIN creates category (201).
	rec := doJSONRequest(t, router, http.MethodPost, baseClubPath+"/event-categories", map[string]any{
		"code": "FORBIDDEN",
		"name": "Blocked Category",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader create category status = %d, want 403", rec.Code)
	}

	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/event-categories", map[string]any{
		"code": "WORKSHOP",
		"name": "Art Workshop",
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("club admin create category status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var cat event.CategoryView
	if err := json.Unmarshal(rec.Body.Bytes(), &cat); err != nil {
		t.Fatalf("unmarshal category: %v", err)
	}

	// 2. Scoped RBAC: DEPARTMENT_LEADER (Art) denied creating event in Media (403), allowed in Art (201).
	startsAt := time.Now().UTC().Add(48 * time.Hour)
	endsAt := startsAt.Add(3 * time.Hour)

	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/events", map[string]any{
		"department_id": deptMediaID,
		"category_id":   cat.ID,
		"title":         "Media Video Shoot",
		"starts_at":     startsAt,
		"ends_at":       endsAt,
		"capacity":      2,
	}, deptLeaderArtToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader create media event status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/events", map[string]any{
		"department_id": deptArtID,
		"category_id":   cat.ID,
		"title":         "Watercolor Basics",
		"location":      "Studio A2",
		"starts_at":     startsAt,
		"ends_at":       endsAt,
		"capacity":      2,
	}, deptLeaderArtToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("dept leader create art event status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var artEvent event.EventView
	if err := json.Unmarshal(rec.Body.Bytes(), &artEvent); err != nil {
		t.Fatalf("unmarshal artEvent: %v", err)
	}
	if artEvent.Status != "DRAFT" || artEvent.RegisteredCount != 0 {
		t.Fatalf("unexpected initial event state: %+v", artEvent)
	}

	// 3. Invalid complete while still DRAFT (409), then Publish DRAFT -> PUBLISHED (200).
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/events/%s/complete", baseClubPath, artEvent.ID), nil, deptLeaderArtToken)
	if rec.Code != http.StatusConflict {
		t.Fatalf("complete DRAFT event status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/events/%s/publish", baseClubPath, artEvent.ID), map[string]any{
		"reason": "Ready for member registration",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("publish event status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	// 4. Participant add validations, idempotency replay & conflict, and duplicate block.
	participantsURL := fmt.Sprintf("%s/events/%s/participants", baseClubPath, artEvent.ID)

	// Missing Idempotency-Key -> 400.
	rec = doJSONRequest(t, router, http.MethodPost, participantsURL, map[string]any{
		"member_id": activeMember1,
	}, deptLeaderArtToken)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing idempotency key status = %d, want 400", rec.Code)
	}

	// Inactive (SUSPENDED) member -> 422 VALIDATION_ERROR.
	rec = doJSONRequest(t, router, http.MethodPost, participantsURL, map[string]any{
		"member_id": inactiveMember,
	}, deptLeaderArtToken, map[string]string{"Idempotency-Key": "idem-inactive"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("inactive member status = %d, want 422 (%s)", rec.Code, rec.Body.String())
	}

	// Valid registration -> 201 (seat 1 of 2 taken).
	rec = doJSONRequest(t, router, http.MethodPost, participantsURL, map[string]any{
		"member_id": activeMember1,
	}, deptLeaderArtToken, map[string]string{"Idempotency-Key": "idem-m1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("add activeMember1 status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}

	// Replay with identical key & payload -> 201 replayed=true.
	rec = doJSONRequest(t, router, http.MethodPost, participantsURL, map[string]any{
		"member_id": activeMember1,
	}, deptLeaderArtToken, map[string]string{"Idempotency-Key": "idem-m1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("replay add activeMember1 status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var replayPart event.ParticipantView
	if err := json.Unmarshal(rec.Body.Bytes(), &replayPart); err != nil {
		t.Fatalf("unmarshal replayPart: %v", err)
	}
	if !replayPart.Replayed {
		t.Fatalf("expected replayed=true on idempotent retry")
	}

	// Reusing Idempotency-Key with DIFFERENT member_id -> 409 IDEMPOTENCY_CONFLICT.
	rec = doJSONRequest(t, router, http.MethodPost, participantsURL, map[string]any{
		"member_id": activeMember2,
	}, deptLeaderArtToken, map[string]string{"Idempotency-Key": "idem-m1"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("idempotency mismatch status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	var env ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err == nil && env.Error.Code != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("error code = %q, want IDEMPOTENCY_CONFLICT", env.Error.Code)
	}

	// Duplicate active registration for activeMember1 with new key -> 409 ALREADY_REGISTERED.
	rec = doJSONRequest(t, router, http.MethodPost, participantsURL, map[string]any{
		"member_id": activeMember1,
	}, deptLeaderArtToken, map[string]string{"Idempotency-Key": "idem-m1-dup"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate registration status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// 5. Concurrency race test: 1 seat left (capacity=2, registered_count=1); 2 goroutines compete concurrently.
	type raceOutcome struct {
		code int
		err  string
	}
	outcomes := make(chan raceOutcome, 2)
	var wg sync.WaitGroup
	wg.Add(2)

	raceCall := func(memberID uuid.UUID, key string) {
		defer wg.Done()
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(map[string]any{"member_id": memberID})
		req := httptest.NewRequest(http.MethodPost, participantsURL, &buf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+deptLeaderArtToken)
		req.Header.Set("Idempotency-Key", key)
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)

		var errCode string
		if r.Code != http.StatusCreated {
			var e ErrorEnvelope
			if err := json.Unmarshal(r.Body.Bytes(), &e); err == nil {
				errCode = e.Error.Code
			}
		}
		outcomes <- raceOutcome{code: r.Code, err: errCode}
	}

	go raceCall(activeMember2, "idem-race-2")
	go raceCall(activeMember3, "idem-race-3")
	wg.Wait()
	close(outcomes)

	var createdWins, capacityLosses int
	for out := range outcomes {
		switch out.code {
		case http.StatusCreated:
			createdWins++
		case http.StatusConflict:
			if out.err == "CAPACITY_EXHAUSTED" {
				capacityLosses++
			}
		default:
			t.Fatalf("unexpected concurrent status %d (%s)", out.code, out.err)
		}
	}
	if createdWins != 1 || capacityLosses != 1 {
		t.Fatalf("concurrent last-seat race expected 1 win + 1 CAPACITY_EXHAUSTED, got wins=%d losses=%d", createdWins, capacityLosses)
	}

	// Verify registered_count == 2 (capacity full).
	rec = doJSONRequest(t, router, http.MethodGet, fmt.Sprintf("%s/events/%s", baseClubPath, artEvent.ID), nil, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("get event status = %d, want 200", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &artEvent)
	if artEvent.RegisteredCount != 2 {
		t.Fatalf("expected registered_count=2, got %d", artEvent.RegisteredCount)
	}

	// 6. Remove activeMember1 -> decrements registered_count to 1, allowing subsequent completion.
	rec = doJSONRequest(t, router, http.MethodDelete, fmt.Sprintf("%s/%s", participantsURL, activeMember1), nil, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("remove participant status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodGet, fmt.Sprintf("%s/events/%s", baseClubPath, artEvent.ID), nil, deptLeaderArtToken)
	_ = json.Unmarshal(rec.Body.Bytes(), &artEvent)
	if artEvent.RegisteredCount != 1 {
		t.Fatalf("expected registered_count=1 after removal, got %d", artEvent.RegisteredCount)
	}

	// Complete & create second event to test Cancel lifecycle.
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/events/%s/complete", baseClubPath, artEvent.ID), nil, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete event status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, baseClubPath+"/events", map[string]any{
		"title":     "Cancelled Picnic",
		"starts_at": startsAt.Add(24 * time.Hour),
		"ends_at":   endsAt.Add(24 * time.Hour),
		"capacity":  20,
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create second event status = %d, want 201", rec.Code)
	}
	var cancelEvent event.EventView
	_ = json.Unmarshal(rec.Body.Bytes(), &cancelEvent)

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/events/%s/cancel", baseClubPath, cancelEvent.ID), map[string]any{
		"reason": "Weather forecast heavy rain",
	}, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel event status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	// 7. Verify audit_logs captured all major lifecycle and participant events.
	for _, action := range []string{
		"EVENT_CATEGORY_CREATED",
		"EVENT_CREATED",
		"EVENT_PUBLISHED",
		"EVENT_PARTICIPANT_ADDED",
		"EVENT_PARTICIPANT_REMOVED",
		"EVENT_COMPLETED",
		"EVENT_CANCELLED",
	} {
		var cnt int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE club_id = $1 AND action = $2", clubID, action).Scan(&cnt); err != nil {
			t.Fatalf("query audit_logs for %s: %v", action, err)
		}
		if cnt == 0 {
			t.Fatalf("expected audit_logs entry for action %s, got 0", action)
		}
	}
}
