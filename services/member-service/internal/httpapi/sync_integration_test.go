package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/member-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/member-service/internal/member"
	clubsSync "github.com/CrossNO2/CloudForge/services/member-service/internal/sync"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
)

func doMultipartUpload(
	t *testing.T,
	router http.Handler,
	path string,
	dataSourceID uuid.UUID,
	fileName string,
	fileBytes []byte,
	bearer string,
) *httptest.ResponseRecorder {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("data_source_id", dataSourceID.String()); err != nil {
		t.Fatalf("write data_source_id field: %v", err)
	}
	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(fileBytes); err != nil {
		t.Fatalf("write file bytes: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func doJSONWithHeaders(
	t *testing.T,
	router http.Handler,
	method string,
	path string,
	body any,
	bearer string,
	headers map[string]string,
) *httptest.ResponseRecorder {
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
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func buildTestXLSX(t *testing.T, rows [][]string) []byte {
	t.Helper()

	f := excelize.NewFile()
	defer func() {
		_ = f.Close()
	}()

	sheet := f.GetSheetName(0)
	for rIdx, row := range rows {
		for cIdx, val := range row {
			cell, err := excelize.CoordinatesToCellName(cIdx+1, rIdx+1)
			if err != nil {
				t.Fatalf("cell coordinates: %v", err)
			}
			if err := f.SetCellValue(sheet, cell, val); err != nil {
				t.Fatalf("set cell %s: %v", cell, err)
			}
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx buffer: %v", err)
	}
	return buf.Bytes()
}

func TestSpreadsheetSyncEndToEndIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping sync HTTP integration test")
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

	memberSvc := member.NewService(pool, testLogger())
	memberHandler := NewMemberHandler(memberSvc, testLogger())
	syncSvc := clubsSync.NewService(pool, testLogger())
	syncHandler := NewSyncHandler(syncSvc, testLogger())
	router := NewRouter(testLogger(), pool, verifier, memberHandler, syncHandler)

	clubID := uuid.New()
	deptArtID := uuid.New()
	adminAccountID := uuid.New()
	leaderAccountID := uuid.New()

	clubAdminToken := issueTestJWT(t, adminAccountID, "admin@syncclub.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &clubID},
	})
	deptLeaderToken := issueTestJWT(t, leaderAccountID, "leader@syncclub.edu", []auth.RoleBinding{
		{RoleCode: "DEPARTMENT_LEADER", ClubID: &clubID, DepartmentID: &deptArtID},
	})

	testStartedAt := time.Now().UTC().Add(-2 * time.Second)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, testStartedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_import_records WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM sync_conflicts WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM external_record_links WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM sync_run_items WHERE sync_run_id IN (SELECT id FROM sync_runs WHERE club_id = $1)", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM sync_runs WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM field_mappings WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM data_sources WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_status_history WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM members WHERE club_id = $1", clubID)
	})

	baseSyncPath := fmt.Sprintf("/api/v1/clubs/%s/sync", clubID)
	baseMemberPath := fmt.Sprintf("/api/v1/clubs/%s/members", clubID)

	// 1. DEPARTMENT_LEADER is denied club-wide sync endpoints (403 Forbidden).
	rec := doJSONRequest(t, router, http.MethodPost, baseSyncPath+"/sources", map[string]any{
		"source_type": "CSV",
		"source_name": "Unauthorized Attempt",
	}, deptLeaderToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader create source status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodGet, baseSyncPath+"/runs", nil, deptLeaderToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dept leader list runs status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}

	// 2. CLUB_ADMIN creates a CSV/Excel data source with custom Vietnamese column mappings.
	rec = doJSONRequest(t, router, http.MethodPost, baseSyncPath+"/sources", map[string]any{
		"source_type": "CSV",
		"source_name": "Club Roster Spreadsheet",
		"field_mappings": map[string]string{
			"MSSV":   "member_code",
			"Ho Ten": "full_name",
			"Email":  "email",
			"SDT":    "phone",
		},
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create source status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var source clubsSync.DataSourceView
	if err := json.Unmarshal(rec.Body.Bytes(), &source); err != nil {
		t.Fatalf("unmarshal source: %v", err)
	}
	if len(source.Mappings) != 4 {
		t.Fatalf("expected 4 field mappings, got %d", len(source.Mappings))
	}

	// 3. Preview CSV import: 2 NEW, 1 DUPLICATE, 1 INVALID -> 0 members written before Confirm.
	csvContent := "\xEF\xBB\xBFMSSV,Ho Ten,Email,SDT\n" +
		"CF001,Nguyen Van A,a.club@edu.vn,0901111111\n" +
		"CF002,Tran Thi B,b.club@edu.vn,0902222222\n" +
		"CF001,Nguyen Van A Dup,dup@edu.vn,0903333333\n" +
		",Missing Code User,invalid@edu.vn,0904444444\n"

	rec = doMultipartUpload(t, router, baseSyncPath+"/imports/preview", source.ID, "roster_t1.csv", []byte(csvContent), clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("preview csv status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var csvPreview clubsSync.SyncRunDetailView
	if err := json.Unmarshal(rec.Body.Bytes(), &csvPreview); err != nil {
		t.Fatalf("unmarshal csv preview: %v", err)
	}
	if csvPreview.Run.Status != "PENDING" {
		t.Fatalf("preview status = %q, want PENDING", csvPreview.Run.Status)
	}
	if csvPreview.Run.IdempotencyKey != nil {
		t.Fatalf("expected preview idempotency_key to be nil, got %q", *csvPreview.Run.IdempotencyKey)
	}
	if csvPreview.Run.TotalRead != 4 || csvPreview.Run.CreatedCount != 2 || csvPreview.Run.ErrorCount != 2 {
		t.Fatalf("unexpected preview counts: %+v", csvPreview.Run)
	}
	if csvPreview.ImportRecord == nil || len(csvPreview.ImportRecord.ChecksumSHA256) != 64 {
		t.Fatalf("expected SHA-256 import record, got %+v", csvPreview.ImportRecord)
	}

	// Verify 0 members exist in ClubHub prior to Confirm.
	rec = doJSONRequest(t, router, http.MethodGet, baseMemberPath, nil, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("list members before confirm status = %d, want 200", rec.Code)
	}
	var prePage member.MemberListPage
	if err := json.Unmarshal(rec.Body.Bytes(), &prePage); err != nil {
		t.Fatalf("unmarshal prePage: %v", err)
	}
	if prePage.Pagination.TotalItems != 0 {
		t.Fatalf("expected 0 members before confirm, got %d", prePage.Pagination.TotalItems)
	}

	// 4. Confirm without Idempotency-Key fails (400 BAD_REQUEST).
	rec = doJSONWithHeaders(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/confirm", baseSyncPath, csvPreview.Run.ID), nil, clubAdminToken, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("confirm without idempotency key status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}

	// 5. Confirm CSV run with Idempotency-Key -> COMPLETED_WITH_ERRORS and inserts 2 members.
	rec = doJSONWithHeaders(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/confirm", baseSyncPath, csvPreview.Run.ID), nil, clubAdminToken, map[string]string{
		"Idempotency-Key": "idem-csv-001",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm csv status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var csvConfirm clubsSync.SyncRunDetailView
	if err := json.Unmarshal(rec.Body.Bytes(), &csvConfirm); err != nil {
		t.Fatalf("unmarshal csv confirm: %v", err)
	}
	if csvConfirm.Run.Status != "COMPLETED_WITH_ERRORS" || csvConfirm.Run.CreatedCount != 2 || csvConfirm.Run.ErrorCount != 2 {
		t.Fatalf("unexpected confirm summary: %+v", csvConfirm.Run)
	}

	// 6. Retry Confirm with same Idempotency-Key replays cleanly without duplicating writes.
	rec = doJSONWithHeaders(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/confirm", baseSyncPath, csvPreview.Run.ID), nil, clubAdminToken, map[string]string{
		"Idempotency-Key": "idem-csv-001",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("replay confirm status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var csvReplay clubsSync.SyncRunDetailView
	if err := json.Unmarshal(rec.Body.Bytes(), &csvReplay); err != nil {
		t.Fatalf("unmarshal csv replay: %v", err)
	}
	if !csvReplay.Replayed {
		t.Fatalf("expected replayed=true on duplicate confirm with same Idempotency-Key")
	}

	// 7. Dynamic XLSX import: Member 1 email diverges (CONFLICT), Member 2 is omitted (missing_from_source).
	xlsxBytes := buildTestXLSX(t, [][]string{
		{"MSSV", "Ho Ten", "Email", "SDT"},
		{"CF001", "Nguyen Van A", "a.new@edu.vn", "0901111111"},
	})
	rec = doMultipartUpload(t, router, baseSyncPath+"/imports/preview", source.ID, "roster_t2.xlsx", xlsxBytes, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("preview xlsx status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var xlsxPreview clubsSync.SyncRunDetailView
	if err := json.Unmarshal(rec.Body.Bytes(), &xlsxPreview); err != nil {
		t.Fatalf("unmarshal xlsx preview: %v", err)
	}
	if xlsxPreview.Run.ConflictCount != 1 || len(xlsxPreview.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict in xlsx preview, got count=%d len=%d", xlsxPreview.Run.ConflictCount, len(xlsxPreview.Conflicts))
	}
	if xlsxPreview.Conflicts[0].FieldName != "email" || xlsxPreview.Conflicts[0].ResolutionStatus != "OPEN" {
		t.Fatalf("unexpected conflict details: %+v", xlsxPreview.Conflicts[0])
	}
	if xlsxPreview.Run.MissingCount != 1 {
		t.Fatalf("expected 1 missing candidate in preview, got %d", xlsxPreview.Run.MissingCount)
	}

	// Reusing an Idempotency-Key bound to CSV run on XLSX run returns 409 Conflict.
	rec = doJSONWithHeaders(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/confirm", baseSyncPath, xlsxPreview.Run.ID), nil, clubAdminToken, map[string]string{
		"Idempotency-Key": "idem-csv-001",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("reused idempotency key on different run status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// Confirming XLSX run while conflict is still OPEN fails with 409 Conflict.
	rec = doJSONWithHeaders(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/confirm", baseSyncPath, xlsxPreview.Run.ID), nil, clubAdminToken, map[string]string{
		"Idempotency-Key": "idem-xlsx-001",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("confirm with OPEN conflict status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// Resolve email conflict by keeping ClubHub's email ("a.club@edu.vn").
	conflictID := xlsxPreview.Conflicts[0].ID
	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/conflicts/%s/resolve", baseSyncPath, xlsxPreview.Run.ID, conflictID), map[string]any{
		"resolution_status": "KEEP_CLUBHUB",
	}, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve conflict status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var resolvedConflict clubsSync.SyncConflictView
	if err := json.Unmarshal(rec.Body.Bytes(), &resolvedConflict); err != nil {
		t.Fatalf("unmarshal resolved conflict: %v", err)
	}
	if resolvedConflict.ResolutionStatus != "KEEP_CLUBHUB" {
		t.Fatalf("resolution_status = %q, want KEEP_CLUBHUB", resolvedConflict.ResolutionStatus)
	}

	// Confirm XLSX run now that conflict is resolved -> COMPLETED, Member 2 flagged missing_from_source.
	rec = doJSONWithHeaders(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/confirm", baseSyncPath, xlsxPreview.Run.ID), nil, clubAdminToken, map[string]string{
		"Idempotency-Key": "idem-xlsx-001",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm xlsx status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var xlsxConfirm clubsSync.SyncRunDetailView
	if err := json.Unmarshal(rec.Body.Bytes(), &xlsxConfirm); err != nil {
		t.Fatalf("unmarshal xlsx confirm: %v", err)
	}
	if xlsxConfirm.Run.Status != "COMPLETED" || xlsxConfirm.Run.MissingCount != 1 {
		t.Fatalf("unexpected xlsx confirm summary: %+v", xlsxConfirm.Run)
	}

	// Verify Member 1 kept ClubHub email and is NOT missing; Member 2 is NOT deleted and missing_from_source=true.
	rec = doJSONRequest(t, router, http.MethodGet, baseMemberPath+"?missing_from_source=true", nil, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("list missing members status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var missingPage member.MemberListPage
	if err := json.Unmarshal(rec.Body.Bytes(), &missingPage); err != nil {
		t.Fatalf("unmarshal missingPage: %v", err)
	}
	if missingPage.Pagination.TotalItems != 1 || missingPage.Data[0].MemberCode != "CF002" || !missingPage.Data[0].MissingFromSource || missingPage.Data[0].Status != "ACTIVE" {
		t.Fatalf("unexpected missing_from_source member state: %+v", missingPage.Data)
	}

	rec = doJSONRequest(t, router, http.MethodGet, baseMemberPath+"?missing_from_source=false", nil, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("list active synced members status = %d, want 200", rec.Code)
	}
	var presentPage member.MemberListPage
	if err := json.Unmarshal(rec.Body.Bytes(), &presentPage); err != nil {
		t.Fatalf("unmarshal presentPage: %v", err)
	}
	if presentPage.Pagination.TotalItems != 1 || presentPage.Data[0].MemberCode != "CF001" || presentPage.Data[0].Email == nil || *presentPage.Data[0].Email != "a.club@edu.vn" {
		t.Fatalf("expected CF001 to keep a.club@edu.vn, got %+v", presentPage.Data)
	}

	// 8. Cancel PENDING sync run leaves members untouched.
	cancelCSV := "MSSV,Ho Ten,Email\nCF003,Le Van C,c@edu.vn\n"
	rec = doMultipartUpload(t, router, baseSyncPath+"/imports/preview", source.ID, "roster_cancel.csv", []byte(cancelCSV), clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("preview cancel csv status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var cancelPreview clubsSync.SyncRunDetailView
	if err := json.Unmarshal(rec.Body.Bytes(), &cancelPreview); err != nil {
		t.Fatalf("unmarshal cancel preview: %v", err)
	}

	rec = doJSONRequest(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/cancel", baseSyncPath, cancelPreview.Run.ID), nil, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel sync run status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var cancelledRun clubsSync.SyncRunView
	if err := json.Unmarshal(rec.Body.Bytes(), &cancelledRun); err != nil {
		t.Fatalf("unmarshal cancelled run: %v", err)
	}
	if cancelledRun.Status != "CANCELLED" {
		t.Fatalf("cancelled run status = %q, want CANCELLED", cancelledRun.Status)
	}

	// Confirming a CANCELLED run returns 409 Conflict.
	rec = doJSONWithHeaders(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/confirm", baseSyncPath, cancelPreview.Run.ID), nil, clubAdminToken, map[string]string{
		"Idempotency-Key": "idem-cancel-attempt",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("confirm cancelled run status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}

	// 9. Verify audit logs recorded SPREADSHEET_SYNC_CONFIRMED and SPREADSHEET_SYNC_CANCELLED.
	var confirmedAuditCount, cancelledAuditCount int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE club_id = $1 AND action = 'SPREADSHEET_SYNC_CONFIRMED'", clubID).Scan(&confirmedAuditCount); err != nil {
		t.Fatalf("query confirmed audit_logs: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_logs WHERE club_id = $1 AND action = 'SPREADSHEET_SYNC_CANCELLED'", clubID).Scan(&cancelledAuditCount); err != nil {
		t.Fatalf("query cancelled audit_logs: %v", err)
	}
	if confirmedAuditCount != 2 || cancelledAuditCount != 1 {
		t.Fatalf("unexpected audit counts: confirmed=%d (want 2), cancelled=%d (want 1)", confirmedAuditCount, cancelledAuditCount)
	}
}

func TestGoogleSheetsSyncEndToEndIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Google Sheets integration test")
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

	sheetsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v4/spreadsheets/1SheetDemoIDForCloudForge123/values/Sheet1!A1:Z1000" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"range": "Sheet1!A1:Z1000",
			"values": [][]string{
				{"MSSV", "Ho Ten", "Email", "SDT"},
				{"GS101", "Hoang Minh K", "k.hoang@club.edu", "0912345678"},
				{"GS102", "Le Thu M", "m.le@club.edu", "0987654321"},
			},
		})
	}))
	t.Cleanup(sheetsSrv.Close)

	fetcher := clubsSync.NewHTTPGoogleSheetsFetcher(sheetsSrv.URL, "", "test-token", sheetsSrv.Client())
	memberSvc := member.NewService(pool, testLogger())
	memberHandler := NewMemberHandler(memberSvc, testLogger())
	syncSvc := clubsSync.NewService(pool, testLogger()).WithSheetsFetcher(fetcher)
	syncHandler := NewSyncHandler(syncSvc, testLogger())
	router := NewRouter(testLogger(), pool, verifier, memberHandler, syncHandler)

	clubID := uuid.New()
	deptArtID := uuid.New()
	clubAdminToken := issueTestJWT(t, uuid.New(), "admin@gsheet.edu", []auth.RoleBinding{
		{RoleCode: "CLUB_ADMIN", ClubID: &clubID},
	})
	deptLeaderToken := issueTestJWT(t, uuid.New(), "leader@gsheet.edu", []auth.RoleBinding{
		{RoleCode: "DEPARTMENT_LEADER", ClubID: &clubID, DepartmentID: &deptArtID},
	})

	testStartedAt := time.Now().UTC().Add(-2 * time.Second)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE club_id = $1 AND created_at >= $2", clubID, testStartedAt)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM member_import_records WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM sync_conflicts WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM external_record_links WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM sync_run_items WHERE sync_run_id IN (SELECT id FROM sync_runs WHERE club_id = $1)", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM sync_runs WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM data_source_field_mappings WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM data_sources WHERE club_id = $1", clubID)
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM members WHERE club_id = $1", clubID)
	})

	baseSyncPath := fmt.Sprintf("/api/v1/clubs/%s/sync", clubID)
	rec := doJSONRequest(t, router, http.MethodPost, baseSyncPath+"/sources", map[string]any{
		"source_type":          "GOOGLE_SHEETS",
		"source_name":          "Live Member Google Form",
		"external_resource_id": "1SheetDemoIDForCloudForge123",
		"field_mappings": map[string]string{
			"MSSV":   "member_code",
			"Ho Ten": "full_name",
			"Email":  "email",
			"SDT":    "phone",
		},
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create GOOGLE_SHEETS source status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var source clubsSync.DataSourceView
	if err := json.Unmarshal(rec.Body.Bytes(), &source); err != nil {
		t.Fatalf("unmarshal source: %v", err)
	}

	// DEPARTMENT_LEADER cannot trigger Google Sheets preview (403 Forbidden).
	rec = doJSONRequest(t, router, http.MethodPost, baseSyncPath+"/google-sheets/preview", map[string]any{
		"data_source_id": source.ID,
	}, deptLeaderToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for DEPARTMENT_LEADER google-sheets preview, got %d", rec.Code)
	}

	// CLUB_ADMIN fetches live sheet grid -> PENDING preview run with 2 NEW items.
	rec = doJSONRequest(t, router, http.MethodPost, baseSyncPath+"/google-sheets/preview", map[string]any{
		"data_source_id": source.ID,
	}, clubAdminToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("google-sheets preview status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var preview clubsSync.SyncRunDetailView
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil {
		t.Fatalf("unmarshal preview: %v", err)
	}
	if preview.Run.Status != "PENDING" || preview.Run.TotalRead != 2 || preview.Run.CreatedCount != 2 {
		t.Fatalf("unexpected google sheet preview counts: %+v", preview.Run)
	}

	// Confirm run writes 2 members into member_db idempotently.
	rec = doJSONWithHeaders(t, router, http.MethodPost, fmt.Sprintf("%s/runs/%s/confirm", baseSyncPath, preview.Run.ID), nil, clubAdminToken, map[string]string{
		"Idempotency-Key": "idem-gsheet-001",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm google-sheets run status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, router, http.MethodGet, fmt.Sprintf("/api/v1/clubs/%s/members", clubID), nil, clubAdminToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("list members status = %d, want 200", rec.Code)
	}
	var listPage member.MemberListPage
	if err := json.Unmarshal(rec.Body.Bytes(), &listPage); err != nil {
		t.Fatalf("unmarshal members: %v", err)
	}
	if listPage.Pagination.TotalItems != 2 {
		t.Fatalf("expected 2 members inserted from Google Sheet, got %d", listPage.Pagination.TotalItems)
	}
}
