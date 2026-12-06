package event

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// MemberVerifier checks member-service over internal/service REST APIs before event registration.
type MemberVerifier interface {
	VerifyActiveMember(ctx context.Context, clubID, memberID uuid.UUID, bearerToken string) error
}

// NoopMemberVerifier skips external HTTP checks when MEMBER_SERVICE_URL is not configured.
type NoopMemberVerifier struct{}

// VerifyActiveMember satisfies MemberVerifier as a no-op.
func (NoopMemberVerifier) VerifyActiveMember(_ context.Context, _, _ uuid.UUID, _ string) error {
	return nil
}

// HTTPMemberVerifier queries member-service to confirm membership and ACTIVE status.
type HTTPMemberVerifier struct {
	baseURL string
	client  *http.Client
}

// NewHTTPMemberVerifier constructs an HTTPMemberVerifier targeting baseURL with a 2-second timeout.
func NewHTTPMemberVerifier(baseURL string) *HTTPMemberVerifier {
	return &HTTPMemberVerifier{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client: &http.Client{
			Timeout: 2 * time.Second,
		},
	}
}

// VerifyActiveMember verifies that memberID belongs to clubID and has ACTIVE lifecycle status.
func (v *HTTPMemberVerifier) VerifyActiveMember(ctx context.Context, clubID, memberID uuid.UUID, bearerToken string) error {
	if v == nil || v.baseURL == "" {
		return nil
	}

	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s/api/v1/clubs/%s/members/%s", v.baseURL, clubID, memberID)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build member verify request: %w", err)
	}
	if tok := strings.TrimSpace(bearerToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := v.client.Do(req)
	if err != nil {
		return fmt.Errorf("verify member with member-service: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	switch resp.StatusCode {
	case http.StatusOK:
		var payload struct {
			Status string `json:"status"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return fmt.Errorf("decode member status response: %w", err)
		}
		if !strings.EqualFold(strings.TrimSpace(payload.Status), "ACTIVE") {
			return fmt.Errorf("%w: member status is %s (must be ACTIVE)", ErrMemberInactive, payload.Status)
		}
		return nil
	case http.StatusNotFound:
		return fmt.Errorf("%w: member %s not found in club", ErrInvalidReference, memberID)
	case http.StatusForbidden:
		return ErrForbidden
	default:
		return fmt.Errorf("member-service returned status %d", resp.StatusCode)
	}
}
