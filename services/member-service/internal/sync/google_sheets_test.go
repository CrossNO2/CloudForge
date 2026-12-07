package sync

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHTTPGoogleSheetsFetcher_SuccessAndRetries(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if r.URL.Path != "/v4/spreadsheets/1BxiMVs0XRA5nFMdKvBdBZjgmUUqptlbs74OgvE2upms/values/Sheet1!A1:D50" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-bearer-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(sheetsValuesResponse{
			Range: "Sheet1!A1:D50",
			Values: [][]string{
				{"MSSV", "Ho Ten", "Email"},
				{"GS001", "Pham Thi D", "d@club.edu"},
			},
		})
	}))
	defer srv.Close()

	fetcher := NewHTTPGoogleSheetsFetcher(srv.URL, "", "test-bearer-token", srv.Client())
	fetcher.retryDelay = 5 * time.Millisecond

	values, err := fetcher.FetchSheetValues(context.Background(), "1BxiMVs0XRA5nFMdKvBdBZjgmUUqptlbs74OgvE2upms", "Sheet1!A1:D50")
	if err != nil {
		t.Fatalf("FetchSheetValues returned unexpected error: %v", err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts (1 transient 429 retry), got %d", attempts.Load())
	}
	if len(values) != 2 || values[1][0] != "GS001" {
		t.Fatalf("unexpected sheet values: %+v", values)
	}

	parsed, err := BuildParsedFileFromSheetValues("1BxiMVs0XRA5nFMdKvBdBZjgmUUqptlbs74OgvE2upms", "Sheet1!A1:D50", values)
	if err != nil {
		t.Fatalf("BuildParsedFileFromSheetValues failed: %v", err)
	}
	if parsed.SourceType != "GOOGLE_SHEETS" || len(parsed.Rows) != 1 || len(parsed.ChecksumSHA256) != 64 {
		t.Fatalf("unexpected parsed file: %+v", parsed)
	}
}

func TestHTTPGoogleSheetsFetcher_RejectsInvalidIDAnd403WithoutRetry(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	fetcher := NewHTTPGoogleSheetsFetcher(srv.URL, "dummy-api-key", "", srv.Client())
	fetcher.retryDelay = 5 * time.Millisecond

	_, err := fetcher.FetchSheetValues(context.Background(), "../../evil/path", "")
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for traversal spreadsheet ID, got %v", err)
	}
	if attempts.Load() != 0 {
		t.Fatalf("expected 0 HTTP calls for invalid ID, got %d", attempts.Load())
	}

	_, err = fetcher.FetchSheetValues(context.Background(), "1BxiMVs0XRA5nFMdKvBdBZjgmUUqptlbs74OgvE2upms", "")
	if !errors.Is(err, ErrExternalSource) {
		t.Fatalf("expected ErrExternalSource for HTTP 403, got %v", err)
	}
	if attempts.Load() != 1 {
		t.Fatalf("expected 1 attempt without retrying 403, got %d", attempts.Load())
	}
}
