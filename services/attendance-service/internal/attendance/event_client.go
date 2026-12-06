package attendance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// EventParticipantsClient retrieves registered participant IDs from event-service for bulk import.
type EventParticipantsClient interface {
	ListRegisteredParticipants(ctx context.Context, clubID, eventID uuid.UUID, bearerToken string) ([]uuid.UUID, error)
}

// NoopEventParticipantsClient returns ErrEventServiceNotConfigured when EVENT_SERVICE_URL is unset.
type NoopEventParticipantsClient struct{}

// ListRegisteredParticipants reports that event-service integration is not configured.
func (NoopEventParticipantsClient) ListRegisteredParticipants(_ context.Context, _, _ uuid.UUID, _ string) ([]uuid.UUID, error) {
	return nil, ErrEventServiceNotConfigured
}

// HTTPEventParticipantsClient queries event-service over HTTP with a 2-second timeout.
type HTTPEventParticipantsClient struct {
	baseURL string
	client  *http.Client
}

// NewHTTPEventParticipantsClient constructs an HTTPEventParticipantsClient targeting baseURL.
func NewHTTPEventParticipantsClient(baseURL string) *HTTPEventParticipantsClient {
	return &HTTPEventParticipantsClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client: &http.Client{
			Timeout: 2 * time.Second,
		},
	}
}

// ListRegisteredParticipants calls GET /api/v1/clubs/{club_id}/events/{event_id}/participants and filters REGISTERED members.
func (c *HTTPEventParticipantsClient) ListRegisteredParticipants(
	ctx context.Context,
	clubID, eventID uuid.UUID,
	bearerToken string,
) ([]uuid.UUID, error) {
	if c == nil || c.baseURL == "" {
		return nil, ErrEventServiceNotConfigured
	}

	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s/api/v1/clubs/%s/events/%s/participants", c.baseURL, clubID, eventID)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build event participants request: %w", err)
	}
	if tok := strings.TrimSpace(bearerToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch event participants: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	switch resp.StatusCode {
	case http.StatusOK:
		var payload struct {
			Data []struct {
				MemberID uuid.UUID `json:"member_id"`
				Status   string    `json:"status"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			return nil, fmt.Errorf("decode event participants response: %w", err)
		}
		ids := make([]uuid.UUID, 0, len(payload.Data))
		for _, item := range payload.Data {
			if strings.EqualFold(strings.TrimSpace(item.Status), "REGISTERED") {
				ids = append(ids, item.MemberID)
			}
		}
		return ids, nil
	case http.StatusNotFound:
		return nil, ErrNotFound
	case http.StatusForbidden:
		return nil, ErrForbidden
	default:
		return nil, fmt.Errorf("event-service returned status %d", resp.StatusCode)
	}
}
