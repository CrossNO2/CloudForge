package sync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// DefaultGoogleSheetRange is used when no A1 sheet range is provided.
	DefaultGoogleSheetRange = "Sheet1!A1:Z1000"
	maxGoogleSheetsRetries  = 2
)

var validSpreadsheetIDRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{10,128}$`)

// GoogleSheetsFetcher fetches tabular cell values from a remote Google Sheets API endpoint.
type GoogleSheetsFetcher interface {
	FetchSheetValues(ctx context.Context, spreadsheetID, sheetRange string) ([][]string, error)
}

// HTTPGoogleSheetsFetcher queries Google Sheets API v4 values endpoints with SSRF guards and bounded retries.
type HTTPGoogleSheetsFetcher struct {
	baseURL     string
	apiKey      string
	bearerToken string
	client      *http.Client
	retryDelay  time.Duration
}

// NewHTTPGoogleSheetsFetcher constructs a Google Sheets v4 HTTP client.
func NewHTTPGoogleSheetsFetcher(baseURL, apiKey, bearerToken string, httpClient *http.Client) *HTTPGoogleSheetsFetcher {
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmedBase == "" {
		trimmedBase = "https://sheets.googleapis.com"
	}
	client := httpClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &HTTPGoogleSheetsFetcher{
		baseURL:     trimmedBase,
		apiKey:      strings.TrimSpace(apiKey),
		bearerToken: strings.TrimSpace(bearerToken),
		client:      client,
		retryDelay:  150 * time.Millisecond,
	}
}

type sheetsValuesResponse struct {
	Range  string     `json:"range"`
	Values [][]string `json:"values"`
}

// ValidateSpreadsheetID enforces safe Google Spreadsheet ID characters to prevent SSRF/path traversal.
func ValidateSpreadsheetID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if !validSpreadsheetIDRe.MatchString(id) {
		return "", fmt.Errorf("%w: invalid Google spreadsheet_id format", ErrBadRequest)
	}
	return id, nil
}

func normalizeSheetRange(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultGoogleSheetRange, nil
	}
	if len(trimmed) > 100 || strings.Contains(trimmed, "..") || strings.ContainsAny(trimmed, "\r\n\x00") {
		return "", fmt.Errorf("%w: invalid sheet_range", ErrBadRequest)
	}
	return trimmed, nil
}

// FetchSheetValues retrieves a 2D cell grid from /v4/spreadsheets/{id}/values/{range}.
func (f *HTTPGoogleSheetsFetcher) FetchSheetValues(ctx context.Context, spreadsheetID, sheetRange string) ([][]string, error) {
	id, err := ValidateSpreadsheetID(spreadsheetID)
	if err != nil {
		return nil, err
	}
	rng, err := normalizeSheetRange(sheetRange)
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/v4/spreadsheets/%s/values/%s", f.baseURL, id, url.PathEscape(rng))
	if f.bearerToken == "" && f.apiKey != "" {
		endpoint += "?key=" + url.QueryEscape(f.apiKey)
	}

	var lastErr error
	for attempt := 0; attempt <= maxGoogleSheetsRetries; attempt++ {
		if attempt > 0 {
			wait := f.retryDelay * time.Duration(1<<(attempt-1))
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, fmt.Errorf("%w: %v", ErrExternalSource, ctx.Err())
			case <-timer.C:
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("%w: build Google Sheets request", ErrExternalSource)
		}
		if f.bearerToken != "" {
			req.Header.Set("Authorization", "Bearer "+f.bearerToken)
		}
		req.Header.Set("Accept", "application/json")

		resp, err := f.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("%w: upstream request failed", ErrExternalSource)
			continue
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, MaxUploadSizeBytes+1))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("%w: failed reading response", ErrExternalSource)
			continue
		}
		if int64(len(body)) > MaxUploadSizeBytes {
			return nil, ErrFileTooLarge
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError {
			lastErr = fmt.Errorf("%w: Google Sheets temporary error (%d)", ErrExternalSource, resp.StatusCode)
			continue
		}
		if resp.StatusCode >= http.StatusBadRequest {
			return nil, fmt.Errorf("%w: Google Sheets rejected request (%d)", ErrExternalSource, resp.StatusCode)
		}

		var payload sheetsValuesResponse
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, fmt.Errorf("%w: malformed Google Sheets JSON response", ErrInvalidSpreadsheet)
		}
		return payload.Values, nil
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("%w: Google Sheets fetch failed", ErrExternalSource)
}

// BuildParsedFileFromSheetValues converts Google Sheets grid rows into a validated ParsedFile.
func BuildParsedFileFromSheetValues(spreadsheetID, sheetRange string, values [][]string) (*ParsedFile, error) {
	id, err := ValidateSpreadsheetID(spreadsheetID)
	if err != nil {
		return nil, err
	}
	rng, err := normalizeSheetRange(sheetRange)
	if err != nil {
		return nil, err
	}
	if len(values) < 2 {
		return nil, fmt.Errorf("%w: Google Sheet must include header and at least one data row", ErrInvalidSpreadsheet)
	}

	canonical, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("marshal sheet values: %w", err)
	}
	sum := sha256.Sum256(canonical)
	checksum := hex.EncodeToString(sum[:])

	fileName := fmt.Sprintf("google-sheet:%s:%s", id, rng)
	return buildParsedFile(fileName, "GOOGLE_SHEETS", checksum, values)
}
