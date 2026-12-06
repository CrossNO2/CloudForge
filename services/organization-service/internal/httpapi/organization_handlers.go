package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/CrossNO2/CloudForge/services/organization-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/organization-service/internal/organization"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// OrganizationHandler exposes HTTP endpoints for clubs, departments, positions, and assignments.
type OrganizationHandler struct {
	service  *organization.Service
	validate *validator.Validate
	logger   *slog.Logger
}

// NewOrganizationHandler constructs an OrganizationHandler.
func NewOrganizationHandler(service *organization.Service, logger *slog.Logger) *OrganizationHandler {
	return &OrganizationHandler{
		service:  service,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		logger:   logger,
	}
}

type createClubRequest struct {
	Code        string  `json:"code" validate:"required,min=1,max=50"`
	Name        string  `json:"name" validate:"required,min=2,max=150"`
	Description *string `json:"description" validate:"omitempty,max=1000"`
}

type createDepartmentRequest struct {
	Code        string  `json:"code" validate:"required,min=1,max=50"`
	Name        string  `json:"name" validate:"required,min=2,max=150"`
	Description *string `json:"description" validate:"omitempty,max=1000"`
}

type createPositionRequest struct {
	Code  string `json:"code" validate:"required,min=1,max=50"`
	Name  string `json:"name" validate:"required,min=2,max=150"`
	Scope string `json:"scope" validate:"required,oneof=CLUB DEPARTMENT"`
}

type assignDepartmentRequest struct {
	DepartmentID uuid.UUID `json:"department_id" validate:"required"`
	Note         *string   `json:"note" validate:"omitempty,max=500"`
}

type appointPositionRequest struct {
	PositionID   uuid.UUID  `json:"position_id" validate:"required"`
	DepartmentID *uuid.UUID `json:"department_id"`
	Note         *string    `json:"note" validate:"omitempty,max=500"`
}

type revokeAppointmentRequest struct {
	Note *string `json:"note" validate:"omitempty,max=500"`
}

// CreateClub handles POST /api/v1/clubs (SUPER_ADMIN only).
func (h *OrganizationHandler) CreateClub(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}
	var req createClubRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	club, err := h.service.CreateClub(r.Context(), claims, organization.CreateClubInput{
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, club)
}

// ListClubs handles GET /api/v1/clubs (SUPER_ADMIN only).
func (h *OrganizationHandler) ListClubs(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}
	clubs, err := h.service.ListClubs(r.Context(), claims)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": clubs})
}

// CreateDepartment handles POST /api/v1/clubs/{club_id}/departments.
func (h *OrganizationHandler) CreateDepartment(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req createDepartmentRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	dept, err := h.service.CreateDepartment(r.Context(), claims, clubID, organization.CreateDepartmentInput{
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, dept)
}

// ListDepartments handles GET /api/v1/clubs/{club_id}/departments.
func (h *OrganizationHandler) ListDepartments(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	depts, err := h.service.ListDepartments(r.Context(), claims, clubID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": depts})
}

// CreatePosition handles POST /api/v1/clubs/{club_id}/positions.
func (h *OrganizationHandler) CreatePosition(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req createPositionRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	pos, err := h.service.CreatePosition(r.Context(), claims, clubID, organization.CreatePositionInput{
		Code:  req.Code,
		Name:  req.Name,
		Scope: req.Scope,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, pos)
}

// ListPositions handles GET /api/v1/clubs/{club_id}/positions.
func (h *OrganizationHandler) ListPositions(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	positions, err := h.service.ListPositions(r.Context(), claims, clubID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": positions})
}

// AssignDepartment handles POST /api/v1/clubs/{club_id}/members/{member_id}/department-assignment.
func (h *OrganizationHandler) AssignDepartment(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "member_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid member_id path parameter.")
		return
	}
	var req assignDepartmentRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	view, err := h.service.AssignOrTransferDepartment(r.Context(), claims, clubID, memberID, req.DepartmentID, req.Note)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, view)
}

// AppointPosition handles POST /api/v1/clubs/{club_id}/members/{member_id}/position-appointments.
func (h *OrganizationHandler) AppointPosition(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "member_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid member_id path parameter.")
		return
	}
	var req appointPositionRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	view, err := h.service.AppointPosition(r.Context(), claims, clubID, memberID, req.PositionID, req.DepartmentID, req.Note)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, view)
}

// RevokeAppointment handles POST /api/v1/clubs/{club_id}/position-appointments/{appointment_id}/revoke.
func (h *OrganizationHandler) RevokeAppointment(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	appointmentID, err := uuid.Parse(chi.URLParam(r, "appointment_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid appointment_id path parameter.")
		return
	}
	var req revokeAppointmentRequest
	if !decodeOptionalJSON(w, r, h.validate, &req) {
		return
	}
	view, err := h.service.RevokePositionAppointment(r.Context(), claims, clubID, appointmentID, req.Note)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, view)
}

// GetMemberOrganizationHistory handles GET /api/v1/clubs/{club_id}/members/{member_id}/organization-history.
func (h *OrganizationHandler) GetMemberOrganizationHistory(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "member_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid member_id path parameter.")
		return
	}
	history, err := h.service.GetMemberOrganizationHistory(r.Context(), claims, clubID, memberID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, history)
}

func (h *OrganizationHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, organization.ErrNotFound):
		WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Organization resource not found.")
	case errors.Is(err, organization.ErrForbidden):
		WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have permission for this organization action.")
	case errors.Is(err, organization.ErrConflict):
		WriteError(w, r, http.StatusConflict, "RESOURCE_CONFLICT", err.Error())
	case errors.Is(err, organization.ErrValidation), errors.Is(err, organization.ErrInvalidReference):
		WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	default:
		h.logger.ErrorContext(r.Context(), "organization request failed",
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
