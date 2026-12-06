package organization

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// DepartmentProjectionNotifier notifies member-service when a member's active department changes.
type DepartmentProjectionNotifier interface {
	NotifyDepartmentChanged(ctx context.Context, clubID, memberID, departmentID uuid.UUID) error
}

// NoopProjectionNotifier is used when MEMBER_SERVICE_URL is not configured.
type NoopProjectionNotifier struct{}

// NotifyDepartmentChanged satisfies DepartmentProjectionNotifier as a no-op.
func (NoopProjectionNotifier) NotifyDepartmentChanged(_ context.Context, _, _, _ uuid.UUID) error {
	return nil
}

// HTTPProjectionNotifier sends internal REST notifications to member-service with a strict timeout.
type HTTPProjectionNotifier struct {
	baseURL string
	client  *http.Client
}

// NewHTTPProjectionNotifier constructs an HTTPProjectionNotifier targeting baseURL.
func NewHTTPProjectionNotifier(baseURL string) *HTTPProjectionNotifier {
	return &HTTPProjectionNotifier{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client: &http.Client{
			Timeout: 2 * time.Second,
		},
	}
}

// NotifyDepartmentChanged sends PUT /internal/v1/clubs/{club_id}/members/{member_id}/department-projection.
func (n *HTTPProjectionNotifier) NotifyDepartmentChanged(ctx context.Context, clubID, memberID, departmentID uuid.UUID) error {
	if n == nil || n.baseURL == "" {
		return nil
	}

	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	body, err := json.Marshal(map[string]string{
		"department_id": departmentID.String(),
	})
	if err != nil {
		return fmt.Errorf("marshal department projection payload: %w", err)
	}

	url := fmt.Sprintf("%s/internal/v1/clubs/%s/members/%s/department-projection", n.baseURL, clubID, memberID)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build department projection request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("send department projection request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("department projection returned status %d", resp.StatusCode)
	}
	return nil
}
