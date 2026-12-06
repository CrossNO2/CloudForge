package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestHealthAndReadyProbes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		path           string
		pinger         Pinger
		incomingReqID  string
		wantStatus     int
		wantErrorCode  string
		wantBodyStatus string
	}{
		{
			name:           "healthz returns ok and generates request id",
			path:           "/healthz",
			pinger:         stubPinger{},
			wantStatus:     http.StatusOK,
			wantBodyStatus: "ok",
		},
		{
			name:           "healthz preserves incoming request id",
			path:           "/healthz",
			pinger:         stubPinger{},
			incomingReqID:  "req-member-123",
			wantStatus:     http.StatusOK,
			wantBodyStatus: "ok",
		},
		{
			name:           "readyz returns ready when db is healthy",
			path:           "/readyz",
			pinger:         stubPinger{},
			wantStatus:     http.StatusOK,
			wantBodyStatus: "ready",
		},
		{
			name:          "readyz returns 503 standard envelope when db ping fails",
			path:          "/readyz",
			pinger:        stubPinger{err: errors.New("connection refused")},
			incomingReqID: "req-member-db-down",
			wantStatus:    http.StatusServiceUnavailable,
			wantErrorCode: "SERVICE_UNAVAILABLE",
		},
		{
			name:          "readyz returns 503 when db pinger is nil",
			path:          "/readyz",
			pinger:        nil,
			wantStatus:    http.StatusServiceUnavailable,
			wantErrorCode: "SERVICE_UNAVAILABLE",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			router := NewRouter(testLogger(), tc.pinger, nil, nil, nil)
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.incomingReqID != "" {
				req.Header.Set(RequestIDHeader, tc.incomingReqID)
			}

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			gotReqID := rec.Header().Get(RequestIDHeader)
			if gotReqID == "" {
				t.Fatal("expected X-Request-ID response header to be set")
			}
			if tc.incomingReqID != "" && gotReqID != tc.incomingReqID {
				t.Fatalf("X-Request-ID = %q, want %q", gotReqID, tc.incomingReqID)
			}

			if tc.wantErrorCode != "" {
				var env ErrorEnvelope
				if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
					t.Fatalf("unmarshal error envelope: %v", err)
				}
				if env.Error.Code != tc.wantErrorCode {
					t.Fatalf("error.code = %q, want %q", env.Error.Code, tc.wantErrorCode)
				}
				if env.Error.RequestID != gotReqID {
					t.Fatalf("error.request_id = %q, want %q", env.Error.RequestID, gotReqID)
				}
				return
			}

			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}
			if body["status"] != tc.wantBodyStatus {
				t.Fatalf("status body = %q, want %q", body["status"], tc.wantBodyStatus)
			}
		})
	}
}
