package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/attendance"
	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/auth"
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

func TestAttendanceEndToEndIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping attendance HTTP integration test")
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
	eventID := uuid.New()
	deptArtID := uuid.New()
	member1 := uuid.New()
	member2 := uuid.New()
	cancelledMember := uuid.New()

	mockEventSvc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expectedPath := fmt.Sprintf("/api/v1/clubs/%s/events/%s/participants", clubID, eventID)
		if r.URL.Path != expectedPath {
			WriteJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "NOT_FOUND"}})
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{
			"data": []map[string]any{
				{"member_id": member1.String(), "status": "REGISTERED"},
				{"member_id": member2.String(), "status": "REGISTERED"},
				{"member_id": cancelledMember.String(), "status": "CANCELLED"},
			},
		})
	}))
	defer mockEventSvc.Close()

	eventClient := attendance.NewHTTPEventParticipantsClient(mockEventSvc.URL)
	svc := attendance.NewService(pool, eventClient, testLogger())
	handler := NewAttendanceHandler(svc, testLogger())
	router := NewRouter(testLogger(), pool, verifier, handler)

	clubAdminToken := issueTestJWT(t, uuid.New(), "admin@attclub.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &clubID},
	})
	deptLeaderArtToken := issueTestJWT(t, uuid.New(), "artlead@attclub.edu", []auth.RoleBinding{
		{RoleCode: "DEPARTMENT_LEADER", ClubID: &clubID, DepartmentID: &deptArtID},
	})

	testStartedAt := time.Now().UTC().Add(-2 * time.Second)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, testStartedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM attendance_change_history WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM attendance_records WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM attendance_sessions WHERE club_id = $1", clubID)
	})

	baseClubPath := fmt.Sprintf("/api/v1/clubs/%s", clubID)
	sessionsURL := fmt.Sprintf("%s/events/%s/attendance-sessions", baseClubPath, eventID)

	// 1. DEPARTMENT_LEADER creates SCHEDULED session (201).
	startsAt := time.Now().UTC().Add(1 * time.Hour)
	endsAt := startsAt.Add(3 * time.Hour)
	rec := doJSONRequest(t, router, http.MethodPost, sessionsURL, map[string]any{
		"name":         "Morning Sketching",
		"session_type": "MORNING",
		"starts_at":    startsAt,
		"ends_at":      endsAt,
	}, deptLeaderArtToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create session status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var session attendance.SessionView
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatalf("unmarshal session: %v", err)
	}
	if session.Status != "SCHEDULED" {
		t.Fatalf("initial status = %q, want SCHEDULED", session.Status)
	}

	recordsURL := fmt.Sprintf("%s/%s/records", sessionsURL, session.ID)

	// Recording while SCHEDULED fails (409 RESOURCE_CONFLICT).
	rec = doJSONRequest(t, router, http.MethodPost, recordsURL, map[string]any{
		"member_id": member1,
		"status":    "PRESENT",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusConflict {
		t.Fatalf("record while SCHEDULED status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// Open session -> OPEN (200).
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/%s/open", sessionsURL, session.ID), nil, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("open session status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	// 2. Single record for member1 (201), duplicate blocked (409 ALREADY_RECORDED).
	rec = doJSONRequest(t, router, http.MethodPost, recordsURL, map[string]any{
		"member_id": member1,
		"status":    "PRESENT",
		"note":      "Checked in at entrance",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("record single status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var record1 attendance.RecordView
	if err := json.Unmarshal(rec.Body.Bytes(), &record1); err != nil {
		t.Fatalf("unmarshal record1: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, recordsURL, map[string]any{
		"member_id": member1,
		"status":    "ABSENT",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate record status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	var errEnv ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &errEnv); err == nil && errEnv.Error.Code != "ALREADY_RECORDED" {
		t.Fatalf("error code = %q, want ALREADY_RECORDED", errEnv.Error.Code)
	}

	// 3. Bulk import from mock event-service participants skips already-recorded member1 and cancelledMember, creates member2.
	rec = doJSONRequest(t, router, http.MethodPost, recordsURL+"/bulk", map[string]any{
		"import_from_event_participants": true,
		"default_status":                 "ABSENT",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk import status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var bulkRes attendance.BulkRecordResult
	if err := json.Unmarshal(rec.Body.Bytes(), &bulkRes); err != nil {
		t.Fatalf("unmarshal bulkRes: %v", err)
	}
	if bulkRes.CreatedCount != 1 || bulkRes.SkippedCount != 1 || len(bulkRes.Records) != 1 || bulkRes.Records[0].MemberID != member2 {
		t.Fatalf("unexpected bulk import result: %+v", bulkRes)
	}

	// 4. DEPARTMENT_LEADER denied correcting record (403); CLUB_ADMIN requires reason (422 without, 200 with).
	correctURL := fmt.Sprintf("%s/attendance-records/%s", baseClubPath, record1.ID)
	rec = doJSONRequest(t, router, http.MethodPatch, correctURL, map[string]any{
		"status": "EXCUSED",
		"reason": "Leader trying to edit",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader correct record status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPatch, correctURL, map[string]any{
		"status": "EXCUSED",
		"reason": "",
	}, clubAdminToken)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("correct without reason status = %d, want 422 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPatch, correctURL, map[string]any{
		"status": "EXCUSED",
		"reason": "Medical excuse verified by Board",
		"note":   "Excused absence approved",
	}, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("club admin correct record status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var corrected attendance.RecordView
	_ = json.Unmarshal(rec.Body.Bytes(), &corrected)
	if corrected.Status != "EXCUSED" {
		t.Fatalf("corrected status = %q, want EXCUSED", corrected.Status)
	}

	// 5. GET session records returns 2 records + 1 change history entry.
	rec = doJSONRequest(t, router, http.MethodGet, recordsURL, nil, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("list session records status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var sessView attendance.SessionAttendanceView
	if err := json.Unmarshal(rec.Body.Bytes(), &sessView); err != nil {
		t.Fatalf("unmarshal sessView: %v", err)
	}
	if len(sessView.Records) != 2 || len(sessView.ChangeHistory) != 1 {
		t.Fatalf("expected 2 records and 1 change history, got records=%d history=%d", len(sessView.Records), len(sessView.ChangeHistory))
	}
	if sessView.ChangeHistory[0].ToStatus != "EXCUSED" || sessView.ChangeHistory[0].Reason != "Medical excuse verified by Board" {
		t.Fatalf("unexpected change history entry: %+v", sessView.ChangeHistory[0])
	}

	// 6. Close session -> CLOSED (200); subsequent record attempt fails (409).
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/%s/close", sessionsURL, session.ID), nil, deptLeaderArtToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("close session status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodPost, recordsURL, map[string]any{
		"member_id": cancelledMember,
		"status":    "PRESENT",
	}, deptLeaderArtToken)
	if rec.Code != http.StatusConflict {
		t.Fatalf("record after CLOSED status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// 7. Verify audit_logs captured all attendance actions.
	for _, action := range []string{
		"ATTENDANCE_SESSION_CREATED",
		"ATTENDANCE_SESSION_OPENED",
		"ATTENDANCE_RECORDED",
		"ATTENDANCE_BULK_RECORDED",
		"ATTENDANCE_RECORD_CORRECTED",
		"ATTENDANCE_SESSION_CLOSED",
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
