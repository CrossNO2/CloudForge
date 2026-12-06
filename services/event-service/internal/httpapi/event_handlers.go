package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/event-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/event-service/internal/event"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// EventHandler exposes HTTP endpoints for event categories, event lifecycle, and participants.
type EventHandler struct {
	service  *event.Service
	validate *validator.Validate
	logger   *slog.Logger
}

// NewEventHandler constructs an EventHandler.
func NewEventHandler(service *event.Service, logger *slog.Logger) *EventHandler {
	return &EventHandler{
		service:  service,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		logger:   logger,
	}
}

type createCategoryRequest struct {
	Code string `json:"code" validate:"required,min=1,max=50"`
	Name string `json:"name" validate:"required,min=2,max=100"`
}

type createEventRequest struct {
	DepartmentID *uuid.UUID `json:"department_id"`
	CategoryID   *uuid.UUID `json:"category_id"`
	Title        string     `json:"title" validate:"required,min=2,max=200"`
	Description  *string    `json:"description" validate:"omitempty,max=2000"`
	Location     *string    `json:"location" validate:"omitempty,max=255"`
	StartsAt     time.Time  `json:"starts_at" validate:"required"`
	EndsAt       time.Time  `json:"ends_at" validate:"required"`
	Capacity     int32      `json:"capacity" validate:"required,min=1"`
}

type optionalReasonRequest struct {
	Reason *string `json:"reason" validate:"omitempty,max=500"`
}

type cancelEventRequest struct {
	Reason string `json:"reason" validate:"required,min=2,max=500"`
}

type addParticipantRequest struct {
	MemberID uuid.UUID `json:"member_id" validate:"required"`
}

// CreateCategory handles POST /api/v1/clubs/{club_id}/event-categories.
func (h *EventHandler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req createCategoryRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	cat, err := h.service.CreateCategory(r.Context(), claims, clubID, req.Code, req.Name)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, cat)
}

// ListCategories handles GET /api/v1/clubs/{club_id}/event-categories.
func (h *EventHandler) ListCategories(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	cats, err := h.service.ListCategories(r.Context(), claims, clubID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": cats})
}

// CreateEvent handles POST /api/v1/clubs/{club_id}/events.
func (h *EventHandler) CreateEvent(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req createEventRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	ev, err := h.service.CreateEvent(r.Context(), claims, clubID, event.CreateEventInput{
		DepartmentID: req.DepartmentID,
		CategoryID:   req.CategoryID,
		Title:        req.Title,
		Description:  req.Description,
		Location:     req.Location,
		StartsAt:     req.StartsAt,
		EndsAt:       req.EndsAt,
		Capacity:     req.Capacity,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, ev)
}

// ListEvents handles GET /api/v1/clubs/{club_id}/events.
func (h *EventHandler) ListEvents(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	filter := event.ListEventsFilter{
		Page:     parseIntDefault(q.Get("page"), 1),
		PageSize: parseIntDefault(q.Get("page_size"), 20),
	}
	if s := strings.TrimSpace(q.Get("status")); s != "" {
		filter.Status = &s
	}
	if s := strings.TrimSpace(q.Get("category_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid category_id query parameter.")
			return
		}
		filter.CategoryID = &id
	}
	if s := strings.TrimSpace(q.Get("department_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid department_id query parameter.")
			return
		}
		filter.DepartmentID = &id
	}

	page, err := h.service.ListEvents(r.Context(), claims, clubID, filter)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

// GetEvent handles GET /api/v1/clubs/{club_id}/events/{event_id}.
func (h *EventHandler) GetEvent(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	eventID, err := uuid.Parse(chi.URLParam(r, "event_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid event_id path parameter.")
		return
	}
	ev, err := h.service.GetEvent(r.Context(), claims, clubID, eventID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, ev)
}

// PublishEvent handles POST /api/v1/clubs/{club_id}/events/{event_id}/publish.
func (h *EventHandler) PublishEvent(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	eventID, err := uuid.Parse(chi.URLParam(r, "event_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid event_id path parameter.")
		return
	}
	var req optionalReasonRequest
	if !decodeOptionalJSON(w, r, h.validate, &req) {
		return
	}
	ev, err := h.service.PublishEvent(r.Context(), claims, clubID, eventID, req.Reason)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, ev)
}

// CancelEvent handles POST /api/v1/clubs/{club_id}/events/{event_id}/cancel.
func (h *EventHandler) CancelEvent(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	eventID, err := uuid.Parse(chi.URLParam(r, "event_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid event_id path parameter.")
		return
	}
	var req cancelEventRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	ev, err := h.service.CancelEvent(r.Context(), claims, clubID, eventID, req.Reason)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, ev)
}

// CompleteEvent handles POST /api/v1/clubs/{club_id}/events/{event_id}/complete.
func (h *EventHandler) CompleteEvent(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	eventID, err := uuid.Parse(chi.URLParam(r, "event_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid event_id path parameter.")
		return
	}
	var req optionalReasonRequest
	if !decodeOptionalJSON(w, r, h.validate, &req) {
		return
	}
	ev, err := h.service.CompleteEvent(r.Context(), claims, clubID, eventID, req.Reason)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, ev)
}

// AddParticipant handles POST /api/v1/clubs/{club_id}/events/{event_id}/participants.
func (h *EventHandler) AddParticipant(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	eventID, err := uuid.Parse(chi.URLParam(r, "event_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid event_id path parameter.")
		return
	}
	var req addParticipantRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")
	view, err := h.service.AddParticipant(
		r.Context(),
		claims,
		BearerTokenFromContext(r.Context()),
		clubID,
		eventID,
		req.MemberID,
		idempotencyKey,
	)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, view)
}

// RemoveParticipant handles DELETE /api/v1/clubs/{club_id}/events/{event_id}/participants/{member_id}.
func (h *EventHandler) RemoveParticipant(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	eventID, err := uuid.Parse(chi.URLParam(r, "event_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid event_id path parameter.")
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "member_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid member_id path parameter.")
		return
	}
	view, err := h.service.RemoveParticipant(r.Context(), claims, clubID, eventID, memberID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, view)
}

// ListParticipants handles GET /api/v1/clubs/{club_id}/events/{event_id}/participants.
func (h *EventHandler) ListParticipants(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	eventID, err := uuid.Parse(chi.URLParam(r, "event_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid event_id path parameter.")
		return
	}
	items, err := h.service.ListParticipants(r.Context(), claims, clubID, eventID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *EventHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, event.ErrNotFound):
		WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Event resource not found.")
	case errors.Is(err, event.ErrForbidden):
		WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have permission for this event action.")
	case errors.Is(err, event.ErrCapacityExhausted):
		WriteError(w, r, http.StatusConflict, "CAPACITY_EXHAUSTED", err.Error())
	case errors.Is(err, event.ErrAlreadyRegistered):
		WriteError(w, r, http.StatusConflict, "ALREADY_REGISTERED", err.Error())
	case errors.Is(err, event.ErrIdempotencyConflict):
		WriteError(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", err.Error())
	case errors.Is(err, event.ErrConflict):
		WriteError(w, r, http.StatusConflict, "RESOURCE_CONFLICT", err.Error())
	case errors.Is(err, event.ErrIdempotencyRequired):
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
	case errors.Is(err, event.ErrValidation), errors.Is(err, event.ErrInvalidReference), errors.Is(err, event.ErrMemberInactive):
		WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	default:
		h.logger.ErrorContext(r.Context(), "event request failed",
			slog.String("request_id", RequestIDFromContext(r.Context())),
			slog.String("error", err.Error()),
		)
		WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected internal error occurred.")
	}
}

func decodeAndValidate(w http.ResponseWriter, r *http.Request, validate *validator.Validate, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Malformed JSON request body.")
		return false
	}
	return validateStruct(w, r, validate, dst)
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, validate *validator.Validate, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Malformed JSON request body.")
		return false
	}
	return validateStruct(w, r, validate, dst)
}

func validateStruct(w http.ResponseWriter, r *http.Request, validate *validator.Validate, dst any) bool {
	if err := validate.Struct(dst); err != nil {
		var valErrs validator.ValidationErrors
		if errors.As(err, &valErrs) {
			details := make([]ErrorDetail, 0, len(valErrs))
			for _, fe := range valErrs {
				details = append(details, ErrorDetail{
					Field:  strings.ToLower(fe.Field()),
					Reason: fe.Tag(),
				})
			}
			WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Request validation failed.", details...)
			return false
		}
		WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Request validation failed.")
		return false
	}
	return true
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
