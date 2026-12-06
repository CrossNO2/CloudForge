package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/dashboard"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// DashboardHandler exposes HTTP endpoints for club overview statistics and federated audit logs.
type DashboardHandler struct {
	service *dashboard.Service
	logger  *slog.Logger
}

// NewDashboardHandler constructs a DashboardHandler.
func NewDashboardHandler(service *dashboard.Service, logger *slog.Logger) *DashboardHandler {
	return &DashboardHandler{
		service: service,
		logger:  logger,
	}
}

// GetOverview handles GET /api/v1/clubs/{club_id}/dashboard/overview.
func (h *DashboardHandler) GetOverview(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	overview, err := h.service.GetOverview(r.Context(), claims, clubID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, overview)
}

// ListAuditLogs handles GET /api/v1/clubs/{club_id}/audit-logs.
func (h *DashboardHandler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	filter := dashboard.AuditLogFilter{
		Page:     parseIntDefault(q.Get("page"), 1),
		PageSize: parseIntDefault(q.Get("page_size"), 20),
	}

	if s := strings.TrimSpace(q.Get("actor_account_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid actor_account_id query parameter.")
			return
		}
		filter.ActorAccountID = &id
	}
	if s := strings.TrimSpace(q.Get("action")); s != "" {
		filter.Action = &s
	}
	if s := strings.TrimSpace(q.Get("entity_type")); s != "" {
		filter.EntityType = &s
	}
	if s := strings.TrimSpace(q.Get("from")); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid 'from' timestamp (expected RFC3339).")
			return
		}
		filter.From = &t
	}
	if s := strings.TrimSpace(q.Get("to")); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid 'to' timestamp (expected RFC3339).")
			return
		}
		filter.To = &t
	}

	page, err := h.service.ListAuditLogs(r.Context(), claims, clubID, filter)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

func (h *DashboardHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, dashboard.ErrForbidden) {
		WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have permission to access this resource.")
		return
	}
	h.logger.ErrorContext(r.Context(), "dashboard request failed",
		slog.String("request_id", RequestIDFromContext(r.Context())),
		slog.String("error", err.Error()),
	)
	WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected internal error occurred.")
}

func extractAuthAndClub(w http.ResponseWriter, r *http.Request) (*auth.AccessClaims, uuid.UUID, bool) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return nil, uuid.Nil, false
	}
	clubID, err := uuid.Parse(chi.URLParam(r, "club_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid club_id path parameter.")
		return nil, uuid.Nil, false
	}
	return claims, clubID, true
}

func parseIntDefault(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}
