package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/member-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/member-service/internal/member"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// MemberHandler exposes HTTP endpoints for cohorts, member profiles, search, and lifecycle history.
type MemberHandler struct {
	service  *member.Service
	validate *validator.Validate
	logger   *slog.Logger
}

// NewMemberHandler constructs a MemberHandler.
func NewMemberHandler(service *member.Service, logger *slog.Logger) *MemberHandler {
	return &MemberHandler{
		service:  service,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		logger:   logger,
	}
}

type createCohortRequest struct {
	Code  string `json:"code" validate:"required,min=1,max=32"`
	Label string `json:"label" validate:"required,min=1,max=100"`
}

type createMemberRequest struct {
	MemberCode          string     `json:"member_code" validate:"required,min=1,max=50"`
	FullName            string     `json:"full_name" validate:"required,min=2,max=150"`
	DateOfBirth         *string    `json:"date_of_birth" validate:"omitempty,datetime=2006-01-02"`
	Email               *string    `json:"email" validate:"omitempty,email,max=255"`
	Phone               *string    `json:"phone" validate:"omitempty,max=30"`
	Gender              *string    `json:"gender" validate:"omitempty,max=20"`
	Hometown            *string    `json:"hometown" validate:"omitempty,max=150"`
	UniversityCohortID  *uuid.UUID `json:"university_cohort_id"`
	ClubCohortID        *uuid.UUID `json:"club_cohort_id"`
	CurrentDepartmentID *uuid.UUID `json:"current_department_id"`
	JoinedAt            *string    `json:"joined_at" validate:"omitempty,datetime=2006-01-02"`
}

type updateMemberRequest struct {
	FullName           *string    `json:"full_name" validate:"omitempty,min=2,max=150"`
	DateOfBirth        *string    `json:"date_of_birth" validate:"omitempty,datetime=2006-01-02"`
	Email              *string    `json:"email" validate:"omitempty,email,max=255"`
	Phone              *string    `json:"phone" validate:"omitempty,max=30"`
	Gender             *string    `json:"gender" validate:"omitempty,max=20"`
	Hometown           *string    `json:"hometown" validate:"omitempty,max=150"`
	UniversityCohortID *uuid.UUID `json:"university_cohort_id"`
	ClubCohortID       *uuid.UUID `json:"club_cohort_id"`
	JoinedAt           *string    `json:"joined_at" validate:"omitempty,datetime=2006-01-02"`
}

type transitionStatusRequest struct {
	ToStatus string `json:"to_status" validate:"required,oneof=ACTIVE SUSPENDED ON_LEAVE ALUMNI INACTIVE REJOINED"`
	Reason   string `json:"reason" validate:"required,min=2,max=500"`
}

// CreateUniversityCohort handles POST /api/v1/clubs/{club_id}/university-cohorts.
func (h *MemberHandler) CreateUniversityCohort(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req createCohortRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	cohort, err := h.service.CreateUniversityCohort(r.Context(), claims, clubID, req.Code, req.Label)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, cohort)
}

// ListUniversityCohorts handles GET /api/v1/clubs/{club_id}/university-cohorts.
func (h *MemberHandler) ListUniversityCohorts(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	cohorts, err := h.service.ListUniversityCohorts(r.Context(), claims, clubID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": cohorts})
}

// CreateClubCohort handles POST /api/v1/clubs/{club_id}/club-cohorts.
func (h *MemberHandler) CreateClubCohort(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req createCohortRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	cohort, err := h.service.CreateClubCohort(r.Context(), claims, clubID, req.Code, req.Label)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, cohort)
}

// ListClubCohorts handles GET /api/v1/clubs/{club_id}/club-cohorts.
func (h *MemberHandler) ListClubCohorts(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	cohorts, err := h.service.ListClubCohorts(r.Context(), claims, clubID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": cohorts})
}

// CreateMember handles POST /api/v1/clubs/{club_id}/members.
func (h *MemberHandler) CreateMember(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req createMemberRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	dob := parseOptionalDate(req.DateOfBirth)
	joined := parseOptionalDate(req.JoinedAt)

	created, err := h.service.CreateMember(r.Context(), claims, clubID, member.CreateMemberInput{
		MemberCode:          req.MemberCode,
		FullName:            req.FullName,
		DateOfBirth:         dob,
		Email:               req.Email,
		Phone:               req.Phone,
		Gender:              req.Gender,
		Hometown:            req.Hometown,
		UniversityCohortID:  req.UniversityCohortID,
		ClubCohortID:        req.ClubCohortID,
		CurrentDepartmentID: req.CurrentDepartmentID,
		JoinedAt:            joined,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, created)
}

// ListMembers handles GET /api/v1/clubs/{club_id}/members.
func (h *MemberHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	filter := member.ListMembersFilter{
		Page:     parseIntDefault(q.Get("page"), 1),
		PageSize: parseIntDefault(q.Get("page_size"), 20),
	}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		filter.Query = &s
	}
	if s := strings.TrimSpace(q.Get("status")); s != "" {
		filter.Status = &s
	}
	if s := strings.TrimSpace(q.Get("department_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid department_id query parameter.")
			return
		}
		filter.DepartmentID = &id
	}
	if s := strings.TrimSpace(q.Get("university_cohort_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid university_cohort_id query parameter.")
			return
		}
		filter.UniversityCohortID = &id
	}
	if s := strings.TrimSpace(q.Get("club_cohort_id")); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid club_cohort_id query parameter.")
			return
		}
		filter.ClubCohortID = &id
	}
	if s := strings.TrimSpace(q.Get("missing_from_source")); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid missing_from_source query parameter.")
			return
		}
		filter.MissingFromSource = &b
	}

	page, err := h.service.ListMembers(r.Context(), claims, clubID, filter)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, page)
}

// GetMember handles GET /api/v1/clubs/{club_id}/members/{member_id}.
func (h *MemberHandler) GetMember(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "member_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid member_id path parameter.")
		return
	}
	m, err := h.service.GetMember(r.Context(), claims, clubID, memberID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, m)
}

// UpdateMember handles PATCH /api/v1/clubs/{club_id}/members/{member_id}.
func (h *MemberHandler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "member_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid member_id path parameter.")
		return
	}
	var req updateMemberRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	m, err := h.service.UpdateMember(r.Context(), claims, clubID, memberID, member.UpdateMemberInput{
		FullName:           req.FullName,
		DateOfBirth:        parseOptionalDate(req.DateOfBirth),
		Email:              req.Email,
		Phone:              req.Phone,
		Gender:             req.Gender,
		Hometown:           req.Hometown,
		UniversityCohortID: req.UniversityCohortID,
		ClubCohortID:       req.ClubCohortID,
		JoinedAt:           parseOptionalDate(req.JoinedAt),
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, m)
}

// TransitionStatus handles POST /api/v1/clubs/{club_id}/members/{member_id}/status.
func (h *MemberHandler) TransitionStatus(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "member_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid member_id path parameter.")
		return
	}
	var req transitionStatusRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	m, err := h.service.TransitionStatus(r.Context(), claims, clubID, memberID, req.ToStatus, req.Reason)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, m)
}

// ListStatusHistory handles GET /api/v1/clubs/{club_id}/members/{member_id}/status-history.
func (h *MemberHandler) ListStatusHistory(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "member_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid member_id path parameter.")
		return
	}
	history, err := h.service.ListStatusHistory(r.Context(), claims, clubID, memberID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": history})
}

func (h *MemberHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, member.ErrNotFound):
		WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Member resource not found.")
	case errors.Is(err, member.ErrForbidden):
		WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have permission for this club or department.")
	case errors.Is(err, member.ErrConflict), errors.Is(err, member.ErrInvalidTransition):
		WriteError(w, r, http.StatusConflict, "RESOURCE_CONFLICT", err.Error())
	case errors.Is(err, member.ErrInvalidReference):
		WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	default:
		h.logger.ErrorContext(r.Context(), "member request failed",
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

func parseOptionalDate(raw *string) *time.Time {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(*raw))
	if err != nil {
		return nil
	}
	return &parsed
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
