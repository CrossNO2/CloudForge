package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/CrossNO2/CloudForge/services/identity-service/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// AuthHandler exposes v3.0 admin authentication and scoped role-provisioning endpoints.
type AuthHandler struct {
	service  *auth.Service
	validate *validator.Validate
	logger   *slog.Logger
}

// NewAuthHandler constructs an AuthHandler with validator and structured logger.
func NewAuthHandler(service *auth.Service, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{
		service:  service,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		logger:   logger,
	}
}

type loginRequest struct {
	Email    string `json:"email" validate:"required,email,max=255"`
	Password string `json:"password" validate:"required,min=1,max=72"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type provisionGlobalAccountRequest struct {
	Email        string     `json:"email" validate:"required,email,max=255"`
	Password     string     `json:"password" validate:"required,min=8,max=72"`
	FullName     string     `json:"full_name" validate:"required,min=2,max=150"`
	RoleCode     string     `json:"role_code" validate:"required"`
	ClubID       *uuid.UUID `json:"club_id"`
	DepartmentID *uuid.UUID `json:"department_id"`
}

type provisionClubAdminRequest struct {
	Email        string     `json:"email" validate:"required,email,max=255"`
	Password     string     `json:"password" validate:"required,min=8,max=72"`
	FullName     string     `json:"full_name" validate:"required,min=2,max=150"`
	RoleCode     string     `json:"role_code" validate:"required"`
	DepartmentID *uuid.UUID `json:"department_id"`
}

type grantRoleRequest struct {
	RoleCode     string     `json:"role_code" validate:"required"`
	DepartmentID *uuid.UUID `json:"department_id"`
}

// Login handles POST /api/v1/auth/login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	res, err := h.service.Login(r.Context(), auth.LoginInput{
		Email:     req.Email,
		Password:  req.Password,
		UserAgent: r.UserAgent(),
		IPAddress: extractClientIP(r),
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	WriteJSON(w, http.StatusOK, res)
}

// Refresh handles POST /api/v1/auth/refresh.
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	pair, err := h.service.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	WriteJSON(w, http.StatusOK, pair)
}

// Logout handles POST /api/v1/auth/logout.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}

	var req logoutRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	if err := h.service.Logout(r.Context(), claims.AccountID, req.RefreshToken); err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// LogoutAll handles POST /api/v1/auth/logout-all, revoking all sessions for the caller.
func (h *AuthHandler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}

	if err := h.service.LogoutAll(r.Context(), claims.AccountID); err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func extractClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if ip := net.ParseIP(first); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && net.ParseIP(host) != nil {
		return host
	}
	return r.RemoteAddr
}

// Me handles GET /api/v1/auth/me.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}

	me, err := h.service.GetMe(r.Context(), claims.AccountID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	WriteJSON(w, http.StatusOK, me)
}

// ProvisionGlobalAccount handles POST /api/v1/accounts (SUPER_ADMIN only).
func (h *AuthHandler) ProvisionGlobalAccount(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}

	var req provisionGlobalAccountRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	res, err := h.service.ProvisionAccount(r.Context(), claims, auth.ProvisionAccountInput{
		Email:        req.Email,
		Password:     req.Password,
		FullName:     req.FullName,
		RoleCode:     req.RoleCode,
		ClubID:       req.ClubID,
		DepartmentID: req.DepartmentID,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	WriteJSON(w, http.StatusCreated, res)
}

// ProvisionClubAdminAccount handles POST /api/v1/clubs/{club_id}/admin-accounts (SUPER_ADMIN or CLUB_ADMIN).
func (h *AuthHandler) ProvisionClubAdminAccount(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}

	clubID, err := uuid.Parse(chi.URLParam(r, "club_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid club_id path parameter.")
		return
	}

	var req provisionClubAdminRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	res, err := h.service.ProvisionAccount(r.Context(), claims, auth.ProvisionAccountInput{
		Email:        req.Email,
		Password:     req.Password,
		FullName:     req.FullName,
		RoleCode:     req.RoleCode,
		ClubID:       &clubID,
		DepartmentID: req.DepartmentID,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	WriteJSON(w, http.StatusCreated, res)
}

// GrantClubRole handles POST /api/v1/clubs/{club_id}/accounts/{account_id}/roles.
func (h *AuthHandler) GrantClubRole(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}

	clubID, err := uuid.Parse(chi.URLParam(r, "club_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid club_id path parameter.")
		return
	}
	accountID, err := uuid.Parse(chi.URLParam(r, "account_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid account_id path parameter.")
		return
	}

	var req grantRoleRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	binding, err := h.service.GrantRole(r.Context(), claims, accountID, clubID, req.RoleCode, req.DepartmentID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	WriteJSON(w, http.StatusCreated, binding)
}

// RevokeClubRole handles DELETE /api/v1/clubs/{club_id}/accounts/{account_id}/roles/{assignment_id}.
func (h *AuthHandler) RevokeClubRole(w http.ResponseWriter, r *http.Request) {
	claims, ok := ClaimsFromContext(r.Context())
	if !ok {
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
		return
	}

	clubID, err := uuid.Parse(chi.URLParam(r, "club_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid club_id path parameter.")
		return
	}
	accountID, err := uuid.Parse(chi.URLParam(r, "account_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid account_id path parameter.")
		return
	}
	assignmentID, err := uuid.Parse(chi.URLParam(r, "assignment_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid assignment_id path parameter.")
		return
	}

	if err := h.service.RevokeRole(r.Context(), claims, accountID, clubID, assignmentID); err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrEmailAlreadyExists), errors.Is(err, auth.ErrRoleAlreadyAssigned):
		WriteError(w, r, http.StatusConflict, "RESOURCE_CONFLICT", err.Error())
	case errors.Is(err, auth.ErrInvalidCredentials):
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid email or password.")
	case errors.Is(err, auth.ErrTokenReused), errors.Is(err, auth.ErrInvalidToken):
		WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Refresh token is invalid, expired, or revoked.")
	case errors.Is(err, auth.ErrAccountLocked):
		WriteError(w, r, http.StatusTooManyRequests, "TOO_MANY_REQUESTS", "Account is temporarily locked due to repeated failed login attempts.")
	case errors.Is(err, auth.ErrAccountDisabled), errors.Is(err, auth.ErrForbidden):
		WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action.")
	case errors.Is(err, auth.ErrRoleNotLoginAllowed), errors.Is(err, auth.ErrInvalidRoleScope):
		WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, auth.ErrNotFound):
		WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Requested resource was not found.")
	default:
		h.logger.ErrorContext(r.Context(), "auth request failed",
			slog.String("request_id", RequestIDFromContext(r.Context())),
			slog.String("error", err.Error()),
		)
		WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected internal error occurred.")
	}
}

func decodeAndValidate(w http.ResponseWriter, r *http.Request, validate *validator.Validate, dst any) bool {
	// Cap JSON request body size to 64 KiB to prevent memory abuse.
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
