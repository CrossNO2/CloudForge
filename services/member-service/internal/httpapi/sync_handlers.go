package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	clubsSync "github.com/CrossNO2/CloudForge/services/member-service/internal/sync"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// SyncHandler exposes HTTP endpoints for spreadsheet sources, preview/confirm imports, and conflict resolution.
type SyncHandler struct {
	service  *clubsSync.Service
	validate *validator.Validate
	logger   *slog.Logger
}

// NewSyncHandler constructs a SyncHandler.
func NewSyncHandler(service *clubsSync.Service, logger *slog.Logger) *SyncHandler {
	return &SyncHandler{
		service:  service,
		validate: validator.New(validator.WithRequiredStructEnabled()),
		logger:   logger,
	}
}

type createDataSourceRequest struct {
	SourceType         string            `json:"source_type" validate:"required,oneof=CSV EXCEL GOOGLE_SHEETS"`
	SourceName         string            `json:"source_name" validate:"required,min=1,max=150"`
	ExternalResourceID *string           `json:"external_resource_id" validate:"omitempty,max=255"`
	FieldMappings      map[string]string `json:"field_mappings"`
}

type inlineConflictResolutionRequest struct {
	ConflictID       uuid.UUID `json:"conflict_id" validate:"required"`
	ResolutionStatus string    `json:"resolution_status" validate:"required,oneof=KEEP_CLUBHUB USE_SOURCE IGNORED"`
}

type confirmSyncRunRequest struct {
	Resolutions []inlineConflictResolutionRequest `json:"resolutions" validate:"dive"`
}

type resolveConflictRequest struct {
	ResolutionStatus string `json:"resolution_status" validate:"required,oneof=KEEP_CLUBHUB USE_SOURCE IGNORED"`
}

type previewGoogleSheetRequest struct {
	DataSourceID  uuid.UUID `json:"data_source_id" validate:"required"`
	SpreadsheetID *string   `json:"spreadsheet_id" validate:"omitempty,max=128"`
	SheetRange    string    `json:"sheet_range" validate:"omitempty,max=100"`
}

// CreateSource handles POST /api/v1/clubs/{club_id}/sync/sources.
func (h *SyncHandler) CreateSource(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req createDataSourceRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	view, err := h.service.CreateSource(r.Context(), claims, clubID, clubsSync.CreateSourceInput{
		SourceType:         req.SourceType,
		SourceName:         req.SourceName,
		ExternalResourceID: req.ExternalResourceID,
		FieldMappings:      req.FieldMappings,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, view)
}

// ListSources handles GET /api/v1/clubs/{club_id}/sync/sources.
func (h *SyncHandler) ListSources(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	views, err := h.service.ListSources(r.Context(), claims, clubID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": views})
}

// PreviewImport handles POST /api/v1/clubs/{club_id}/sync/imports/preview.
func (h *SyncHandler) PreviewImport(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	if !claims.HasClubWideAccess(clubID) {
		h.handleServiceError(w, r, clubsSync.ErrForbidden)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, clubsSync.MaxUploadSizeBytes+1024*1024)
	if err := r.ParseMultipartForm(clubsSync.MaxUploadSizeBytes); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			WriteError(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Uploaded spreadsheet exceeds maximum allowed size.")
			return
		}
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid multipart form-data request.")
		return
	}
	if r.MultipartForm != nil {
		defer func() {
			_ = r.MultipartForm.RemoveAll()
		}()
	}

	rawSourceID := r.FormValue("data_source_id")
	if rawSourceID == "" {
		rawSourceID = r.URL.Query().Get("data_source_id")
	}
	dataSourceID, err := uuid.Parse(rawSourceID)
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Valid data_source_id is required.")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Spreadsheet file field 'file' is required.")
		return
	}
	defer func() {
		_ = file.Close()
	}()

	parsed, err := clubsSync.ParseSpreadsheet(header.Filename, file)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}

	detail, err := h.service.PreviewImport(r.Context(), claims, clubID, dataSourceID, parsed)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, detail)
}

// PreviewGoogleSheet handles POST /api/v1/clubs/{club_id}/sync/google-sheets/preview.
func (h *SyncHandler) PreviewGoogleSheet(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	var req previewGoogleSheetRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}
	detail, err := h.service.PreviewGoogleSheet(r.Context(), claims, clubID, clubsSync.PreviewGoogleSheetInput{
		DataSourceID:  req.DataSourceID,
		SpreadsheetID: req.SpreadsheetID,
		SheetRange:    req.SheetRange,
	})
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, detail)
}

// ConfirmSyncRun handles POST /api/v1/clubs/{club_id}/sync/runs/{sync_run_id}/confirm.
func (h *SyncHandler) ConfirmSyncRun(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	syncRunID, err := uuid.Parse(chi.URLParam(r, "sync_run_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid sync_run_id path parameter.")
		return
	}

	var req confirmSyncRunRequest
	if !decodeOptionalJSON(w, r, h.validate, &req) {
		return
	}

	resolutions := make([]clubsSync.InlineConflictResolution, 0, len(req.Resolutions))
	for _, item := range req.Resolutions {
		resolutions = append(resolutions, clubsSync.InlineConflictResolution{
			ConflictID:       item.ConflictID,
			ResolutionStatus: item.ResolutionStatus,
		})
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")
	detail, err := h.service.ConfirmSyncRun(r.Context(), claims, clubID, syncRunID, idempotencyKey, resolutions)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, detail)
}

// CancelSyncRun handles POST /api/v1/clubs/{club_id}/sync/runs/{sync_run_id}/cancel.
func (h *SyncHandler) CancelSyncRun(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	syncRunID, err := uuid.Parse(chi.URLParam(r, "sync_run_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid sync_run_id path parameter.")
		return
	}
	view, err := h.service.CancelSyncRun(r.Context(), claims, clubID, syncRunID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, view)
}

// ResolveConflict handles POST /api/v1/clubs/{club_id}/sync/runs/{sync_run_id}/conflicts/{conflict_id}/resolve.
func (h *SyncHandler) ResolveConflict(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	syncRunID, err := uuid.Parse(chi.URLParam(r, "sync_run_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid sync_run_id path parameter.")
		return
	}
	conflictID, err := uuid.Parse(chi.URLParam(r, "conflict_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid conflict_id path parameter.")
		return
	}
	var req resolveConflictRequest
	if !decodeAndValidate(w, r, h.validate, &req) {
		return
	}

	view, err := h.service.ResolveConflict(r.Context(), claims, clubID, syncRunID, conflictID, req.ResolutionStatus)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, view)
}

// ListSyncRuns handles GET /api/v1/clubs/{club_id}/sync/runs.
func (h *SyncHandler) ListSyncRuns(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	limit := parseIntDefault(r.URL.Query().Get("limit"), 20)
	offset := parseIntDefault(r.URL.Query().Get("offset"), 0)
	views, err := h.service.ListSyncRuns(r.Context(), claims, clubID, limit, offset)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": views})
}

// ListSyncConflicts handles GET /api/v1/clubs/{club_id}/sync/runs/{sync_run_id}/conflicts.
func (h *SyncHandler) ListSyncConflicts(w http.ResponseWriter, r *http.Request) {
	claims, clubID, ok := extractAuthAndClub(w, r)
	if !ok {
		return
	}
	syncRunID, err := uuid.Parse(chi.URLParam(r, "sync_run_id"))
	if err != nil {
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid sync_run_id path parameter.")
		return
	}
	views, err := h.service.ListSyncConflicts(r.Context(), claims, clubID, syncRunID)
	if err != nil {
		h.handleServiceError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"data": views})
}

func (h *SyncHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, clubsSync.ErrNotFound):
		WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Sync resource not found.")
	case errors.Is(err, clubsSync.ErrForbidden):
		WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have club-wide permission to manage spreadsheet sync.")
	case errors.Is(err, clubsSync.ErrFileTooLarge):
		WriteError(w, r, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", err.Error())
	case errors.Is(err, clubsSync.ErrInvalidSpreadsheet):
		WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, clubsSync.ErrIdempotencyRequired), errors.Is(err, clubsSync.ErrBadRequest):
		WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
	case errors.Is(err, clubsSync.ErrConflict), errors.Is(err, clubsSync.ErrUnresolvedConflicts):
		WriteError(w, r, http.StatusConflict, "RESOURCE_CONFLICT", err.Error())
	case errors.Is(err, clubsSync.ErrExternalSource):
		WriteError(w, r, http.StatusBadGateway, "EXTERNAL_SOURCE_ERROR", err.Error())
	default:
		h.logger.ErrorContext(r.Context(), "sync request failed",
			slog.String("request_id", RequestIDFromContext(r.Context())),
			slog.String("error", err.Error()),
		)
		WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected internal error occurred.")
	}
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
	if err := validate.Struct(dst); err != nil {
		WriteError(w, r, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Request validation failed.")
		return false
	}
	return true
}
