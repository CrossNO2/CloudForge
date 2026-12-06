package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/attendance"
	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// AttendanceHandler exposes HTTP endpoints for attendance sessions, recording, and audited corrections.
type AttendanceHandler struct {
	service  *attendance.Service
	validate *validator.Validate
	logger   *slog.Logger
}

// NewAttendanceHandler constructs an AttendanceHandler.
func NewAttendanceHandler(service *attendance.Service, logger *slog.Logger) *AttendanceHandler {
	return &AttendanceHandler{
		service:  service,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		logger:   logger,
	}
}

type createSessionRequest struct {
	Name        string    `json:"name" validate:"required,min=2,max=150"`
	SessionType string    `json:"session_type" validate:"required,oneof=MORNING AFTERNOON WORKSHOP OUTDOOR GENERAL"`
	StartsAt    time.Time `json:"starts_at" validate:"required"`
	EndsAt      time.Time `json:"ends_at" validate:"required"`
}

type recordSingleRequest struct {
	MemberID uuid.UUID `json:"member_id" validate:"required"`
	Status   string    `json:"status" validate:"required,oneof=PRESENT ABSENT EXCUSED"`
	Note     *string   `json:"note" validate:"omitempty,max=500"`
}

type bulkRecordItemRequest struct {
	MemberID uuid.UUID `json:"member_id" validate:"required"`
	Status   string    `json:"status" validate:"omitempty,oneof=PRESENT ABSENT EXCUSED"`
	Note     *string   `json:"note" validate:"omitempty,max=500"`
}

type recordBulkRequest struct {
	Records                     []bulkRecordItemRequest `json:"records" validate:"dive"`
	ImportFromEventParticipants bool                    `json:"import_from_event_participants"`
	DefaultStatus               string                  `json:"default_status" validate:"omitempty,oneof=PRESENT ABSENT EXCUSED"`
}

type correctRecordRequest struct {
	Status string  `json:"status" validate:"required,oneof=PRESENT ABSENT EXCUSED"`
	Reason string  `json:"reason" validate:"required,min=2,max=500"`
	Note   *string `json:"note" validate:"omitempty,max=500"`
}

// CreateSession handles POST /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions.
func (h *AttendanceHandler) CreateSession(w http.ResponseWriter, r *http.Request) {
	claims, clubID, eventID, ok := extractAuthClubEvent(w, r)
	if !ok {
		return
	}
	var req createSessionRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	sess, err := h.service.CreateSession(r.Context(), claims, clubID, eventID, attendance.CreateSessionInput{
		Name:        req.Name,
		SessionType: req.SessionType,
		StartsAt:    req.StartsAt,
		EndsAt:      req.EndsAt,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, sess)
}

// ListSessions handles GET /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions.
func (h *AttendanceHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	claims, clubID, eventID, ok := extractAuthClubEvent(w, r)
	if !ok {
		return
	}
	sessions, err := h.service.ListSessionsByEvent(r.Context(), claims, clubID, eventID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": sessions})
}

// OpenSession handles POST /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions/{session_id}/open.
func (h *AttendanceHandler) OpenSession(w http.ResponseWriter, r *http.Request) {
	claims, clubID, eventID, sessionID, ok := extractAuthClubEventSession(w, r)
	if !ok {
		return
	}
	sess, err := h.service.OpenSession(r.Context(), claims, clubID, eventID, sessionID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, sess)
}

// CloseSession handles POST /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions/{session_id}/close.
func (h *AttendanceHandler) CloseSession(w http.ResponseWriter, r *http.Request) {
	claims, clubID, eventID, sessionID, ok := extractAuthClubEventSession(w, r)
	if !ok {
		return
	}
	sess, err := h.service.CloseSession(r.Context(), claims, clubID, eventID, sessionID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, sess)
}

// RecordSingle handles POST /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions/{session_id}/records.
func (h *AttendanceHandler) RecordSingle(w http.ResponseWriter, r *http.Request) {
	claims, clubID, eventID, sessionID, ok := extractAuthClubEventSession(w, r)
	if !ok {
		return
	}
	var req recordSingleRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	rec, err := h.service.RecordSingle(r.Context(), claims, clubID, eventID, sessionID, req.MemberID, req.Status, req.Note)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, rec)
}

// RecordBulk handles POST /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions/{session_id}/records/bulk.
func (h *AttendanceHandler) RecordBulk(w http.ResponseWriter, r *http.Request) {
	claims, clubID, eventID, sessionID, ok := extractAuthClubEventSession(w, r)
	if !ok {
		return
	}
	var req recordBulkRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	items := make([]attendance.BulkRecordItem, 0, len(req.Records))
	for _, it := range req.Records {
		items = append(items, attendance.BulkRecordItem{
			MemberID: it.MemberID,
			Status:   it.Status,
			Note:     it.Note,
		})
	}
	res, err := h.service.RecordBulk(r.Context(), claims, BearerTokenFromContext(r.Context()), clubID, eventID, sessionID, attendance.BulkRecordInput{
		Records:                     items,
		ImportFromEventParticipants: req.ImportFromEventParticipants,
		DefaultStatus:               req.DefaultStatus,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// ListSessionRecords handles GET /api/v1/clubs/{club_id}/events/{event_id}/attendance-sessions/{session_id}/records.
func (h *AttendanceHandler) ListSessionRecords(w http.ResponseWriter, r *http.Request) {
	claims, clubID, eventID, sessionID, ok := extractAuthClubEventSession(w, r)
	if !ok {
		return
	}
	view, err := h.service.ListSessionRecords(r.Context(), claims, clubID, eventID, sessionID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, view)
}

// CorrectRecord handles PATCH /api/v1/clubs/{club_id}/attendance-records/{record_id}.
func (h *AttendanceHandler) CorrectRecord(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	recordID, err := uuid.Parse(chi.URLParam(r, "record_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid record_id path parameter.")
		return
	}
	var req correctRecordRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	rec, err := h.service.CorrectRecord(r.Context(), claims, clubID, recordID, req.Status, req.Reason, req.Note)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, rec)
}

func (h *AttendanceHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, attendance.ErrNotFound):
		WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Attendance resource not found.")
	case errors.Is(err, attendance.ErrForbidden):
		WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have permission for this attendance action.")
	case errors.Is(err, attendance.ErrAlreadyRecorded):
		WriteError(w, r, http.StatusConflict, "ALREADY_RECORDED", err.Error())
	case errors.Is(err, attendance.ErrSessionNotOpen), errors.Is(err, attendance.ErrConflict):
		WriteError(w, r, http.StatusConflict, "RESOURCE_CONFLICT", err.Error())
	case errors.Is(err, attendance.ErrValidation):
		WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, attendance.ErrEventServiceNotConfigured):
		WriteError(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", err.Error())
	default:
		h.logger.ErrorContext(r.Context(), "attendance request failed",
			slog.String("request_id", RequestIDFromContext(r.Context())),
			slog.String("error", err.Error()),
		)
		WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected internal error occurred.")
	}
}

func decodeAndValidate(w http.ResponseWriter, r *http.Request, validate *validator.Validate, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Malformed JSON request body.")
		return false
	}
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

func extractAuthClubEvent(w http.ResponseWriter, r *http.Request) (*auth.AccessClaims, uuid.UUID, uuid.UUID, bool) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return nil, uuid.Nil, uuid.Nil, false
	}
	eventID, err := uuid.Parse(chi.URLParam(r, "event_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid event_id path parameter.")
		return nil, uuid.Nil, uuid.Nil, false
	}
	return claims, clubID, eventID, true
}

func extractAuthClubEventSession(w http.ResponseWriter, r *http.Request) (*auth.AccessClaims, uuid.UUID, uuid.UUID, uuid.UUID, bool) {
	claims, clubID, eventID, ok := extractAuthClubEvent(w, r)
	if !ok {
		return nil, uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "session_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid session_id path parameter.")
		return nil, uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return claims, clubID, eventID, sessionID, true
}
