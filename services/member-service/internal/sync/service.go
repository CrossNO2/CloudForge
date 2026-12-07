package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/member-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/member-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrNotFound indicates the requested sync resource does not exist within club scope.
	ErrNotFound = errors.New("sync resource not found")
	// ErrForbidden indicates the actor lacks club-wide permissions to manage sync.
	ErrForbidden = errors.New("forbidden")
	// ErrConflict indicates a state conflict (already confirmed/cancelled, or reused idempotency key).
	ErrConflict = errors.New("sync conflict")
	// ErrBadRequest indicates invalid sync parameters or target field mappings.
	ErrBadRequest = errors.New("invalid sync request")
	// ErrIdempotencyRequired indicates ConfirmSyncRun was called without an Idempotency-Key header.
	ErrIdempotencyRequired = errors.New("Idempotency-Key header is required")
	// ErrUnresolvedConflicts indicates a sync run still has OPEN conflicts blocking confirmation.
	ErrUnresolvedConflicts = errors.New("sync run has unresolved conflicts")
	// ErrExternalSource indicates an upstream Google Sheets API failure or missing credentials.
	ErrExternalSource = errors.New("external Google Sheets source error")
)

var allowedTargetFields = map[string]bool{
	"member_code":   true,
	"full_name":     true,
	"email":         true,
	"phone":         true,
	"gender":        true,
	"date_of_birth": true,
	"hometown":      true,
	"joined_at":     true,
}

var defaultHeaderAliases = map[string]string{
	"member_code":   "member_code",
	"membercode":    "member_code",
	"code":          "member_code",
	"full_name":     "full_name",
	"fullname":      "full_name",
	"name":          "full_name",
	"email":         "email",
	"phone":         "phone",
	"phone_number":  "phone",
	"gender":        "gender",
	"date_of_birth": "date_of_birth",
	"dob":           "date_of_birth",
	"hometown":      "hometown",
	"joined_at":     "joined_at",
}

// FieldMappingView represents one source-column-to-target-field mapping rule.
type FieldMappingView struct {
	ID           uuid.UUID `json:"id"`
	SourceColumn string    `json:"source_column"`
	TargetField  string    `json:"target_field"`
}

// DataSourceView represents a configured club spreadsheet/data source.
type DataSourceView struct {
	ID                 uuid.UUID          `json:"id"`
	ClubID             uuid.UUID          `json:"club_id"`
	SourceType         string             `json:"source_type"`
	SourceName         string             `json:"source_name"`
	ExternalResourceID *string            `json:"external_resource_id,omitempty"`
	Status             string             `json:"status"`
	Mappings           []FieldMappingView `json:"field_mappings,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
}

// ImportRecordView captures file metadata and checksum for a spreadsheet upload.
type ImportRecordView struct {
	ID             uuid.UUID `json:"id"`
	FileName       string    `json:"file_name"`
	ChecksumSHA256 string    `json:"checksum_sha256"`
	CreatedAt      time.Time `json:"created_at"`
}

// SyncRunItemView represents one analyzed or applied spreadsheet row.
type SyncRunItemView struct {
	ID             uuid.UUID       `json:"id"`
	RowNumber      int32           `json:"row_number"`
	MemberID       *uuid.UUID      `json:"member_id,omitempty"`
	Classification string          `json:"classification"`
	RawPayload     json.RawMessage `json:"raw_payload"`
	ErrorMessage   *string         `json:"error_message,omitempty"`
}

// SyncConflictView represents one field-level discrepancy requiring human choice.
type SyncConflictView struct {
	ID                  uuid.UUID  `json:"id"`
	SyncRunID           uuid.UUID  `json:"sync_run_id"`
	MemberID            uuid.UUID  `json:"member_id"`
	FieldName           string     `json:"field_name"`
	ClubHubValue        *string    `json:"clubhub_value,omitempty"`
	SourceValue         *string    `json:"source_value,omitempty"`
	ResolutionStatus    string     `json:"resolution_status"`
	ResolvedByAccountID *uuid.UUID `json:"resolved_by_account_id,omitempty"`
	ResolvedAt          *time.Time `json:"resolved_at,omitempty"`
}

// SyncRunView summarizes a spreadsheet sync execution lifecycle.
type SyncRunView struct {
	ID                   uuid.UUID  `json:"id"`
	ClubID               uuid.UUID  `json:"club_id"`
	DataSourceID         uuid.UUID  `json:"data_source_id"`
	TriggeredByAccountID uuid.UUID  `json:"triggered_by_account_id"`
	IdempotencyKey       *string    `json:"idempotency_key,omitempty"`
	Status               string     `json:"status"`
	TotalRead            int32      `json:"total_read"`
	CreatedCount         int32      `json:"created_count"`
	UpdatedCount         int32      `json:"updated_count"`
	UnchangedCount       int32      `json:"unchanged_count"`
	ErrorCount           int32      `json:"error_count"`
	ConflictCount        int32      `json:"conflict_count"`
	MissingCount         int        `json:"missing_from_source_count,omitempty"`
	StartedAt            time.Time  `json:"started_at"`
	FinishedAt           *time.Time `json:"finished_at,omitempty"`
}

// SyncRunDetailView bundles a sync run with its items, conflicts, and optional import metadata.
type SyncRunDetailView struct {
	Run              SyncRunView        `json:"sync_run"`
	ImportRecord     *ImportRecordView  `json:"import_record,omitempty"`
	Items            []SyncRunItemView  `json:"items,omitempty"`
	Conflicts        []SyncConflictView `json:"conflicts,omitempty"`
	MissingMemberIDs []uuid.UUID        `json:"missing_member_ids,omitempty"`
	Replayed         bool               `json:"replayed,omitempty"`
}

// CreateSourceInput holds parameters to register a spreadsheet data source and optional column mappings.
type CreateSourceInput struct {
	SourceType         string
	SourceName         string
	ExternalResourceID *string
	FieldMappings      map[string]string
}

// InlineConflictResolution allows resolving conflicts atomically within ConfirmSyncRun.
type InlineConflictResolution struct {
	ConflictID       uuid.UUID
	ResolutionStatus string
}

type normalizedRowPayload struct {
	ExternalRowKey string            `json:"external_row_key,omitempty"`
	MemberCode     string            `json:"member_code,omitempty"`
	FullName       string            `json:"full_name,omitempty"`
	Email          string            `json:"email,omitempty"`
	Phone          string            `json:"phone,omitempty"`
	Gender         string            `json:"gender,omitempty"`
	DateOfBirth    string            `json:"date_of_birth,omitempty"`
	Hometown       string            `json:"hometown,omitempty"`
	JoinedAt       string            `json:"joined_at,omitempty"`
	RawColumns     map[string]string `json:"raw_columns,omitempty"`
}

type detectedFieldConflict struct {
	FieldName    string
	ClubHubValue string
	SourceValue  string
}

// Service implements spreadsheet data sources, preview/confirm imports, conflicts, and audit logging.
type Service struct {
	pool          *pgxpool.Pool
	logger        *slog.Logger
	sheetsFetcher GoogleSheetsFetcher
}

// NewService constructs a spreadsheet sync Service.
func NewService(pool *pgxpool.Pool, logger *slog.Logger) *Service {
	return &Service{
		pool:   pool,
		logger: logger,
	}
}

// WithSheetsFetcher attaches a GoogleSheetsFetcher for live or mocked M5 sheet previews.
func (s *Service) WithSheetsFetcher(fetcher GoogleSheetsFetcher) *Service {
	s.sheetsFetcher = fetcher
	return s
}

// PreviewGoogleSheetInput identifies a configured GOOGLE_SHEETS source and optional overrides.
type PreviewGoogleSheetInput struct {
	DataSourceID  uuid.UUID
	SpreadsheetID *string
	SheetRange    string
}

// PreviewGoogleSheet fetches rows from Google Sheets API and runs the existing Stage A/B preview classifier.
func (s *Service) PreviewGoogleSheet(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, input PreviewGoogleSheetInput) (SyncRunDetailView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return SyncRunDetailView{}, ErrForbidden
	}
	if s.sheetsFetcher == nil {
		return SyncRunDetailView{}, fmt.Errorf("%w: Google Sheets fetcher is not configured", ErrExternalSource)
	}

	q := sqlc.New(s.pool)
	source, err := q.GetDataSourceByID(ctx, sqlc.GetDataSourceByIDParams{
		ClubID: clubID,
		ID:     input.DataSourceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SyncRunDetailView{}, ErrNotFound
		}
		return SyncRunDetailView{}, fmt.Errorf("get data source: %w", err)
	}
	if source.SourceType != "GOOGLE_SHEETS" {
		return SyncRunDetailView{}, fmt.Errorf("%w: data source must have source_type GOOGLE_SHEETS", ErrBadRequest)
	}
	if source.Status != "ACTIVE" {
		return SyncRunDetailView{}, fmt.Errorf("%w: data source is not active", ErrConflict)
	}

	spreadsheetID := ""
	if input.SpreadsheetID != nil && strings.TrimSpace(*input.SpreadsheetID) != "" {
		spreadsheetID = strings.TrimSpace(*input.SpreadsheetID)
	} else if source.ExternalResourceID.Valid {
		spreadsheetID = strings.TrimSpace(source.ExternalResourceID.String)
	}

	sheetRange, err := normalizeSheetRange(input.SheetRange)
	if err != nil {
		return SyncRunDetailView{}, err
	}

	values, err := s.sheetsFetcher.FetchSheetValues(ctx, spreadsheetID, sheetRange)
	if err != nil {
		return SyncRunDetailView{}, err
	}

	parsed, err := BuildParsedFileFromSheetValues(spreadsheetID, sheetRange, values)
	if err != nil {
		return SyncRunDetailView{}, err
	}
	return s.PreviewImport(ctx, actor, clubID, input.DataSourceID, parsed)
}

// CreateSource registers a data source and optional column mappings for a club.
func (s *Service) CreateSource(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, input CreateSourceInput) (DataSourceView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return DataSourceView{}, ErrForbidden
	}

	sourceType := strings.ToUpper(strings.TrimSpace(input.SourceType))
	if sourceType != "CSV" && sourceType != "EXCEL" && sourceType != "GOOGLE_SHEETS" {
		return DataSourceView{}, fmt.Errorf("%w: invalid source_type %q", ErrBadRequest, input.SourceType)
	}
	sourceName := strings.TrimSpace(input.SourceName)
	if sourceName == "" {
		return DataSourceView{}, fmt.Errorf("%w: source_name is required", ErrBadRequest)
	}

	for srcCol, targetField := range input.FieldMappings {
		if strings.TrimSpace(srcCol) == "" {
			return DataSourceView{}, fmt.Errorf("%w: mapping source column cannot be empty", ErrBadRequest)
		}
		normTarget := strings.ToLower(strings.TrimSpace(targetField))
		if !allowedTargetFields[normTarget] {
			return DataSourceView{}, fmt.Errorf("%w: unsupported target_field %q", ErrBadRequest, targetField)
		}
	}

	var result DataSourceView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.CreateDataSource(ctx, sqlc.CreateDataSourceParams{
			ID:                 uuid.New(),
			ClubID:             clubID,
			SourceType:         sourceType,
			ExternalResourceID: toPgText(input.ExternalResourceID),
			Status:             "ACTIVE",
			SourceName:         sourceName,
		})
		if err != nil {
			return fmt.Errorf("create data source: %w", err)
		}

		mappings := make([]FieldMappingView, 0, len(input.FieldMappings))
		for srcCol, targetField := range input.FieldMappings {
			fm, err := q.UpsertFieldMapping(ctx, sqlc.UpsertFieldMappingParams{
				ID:           uuid.New(),
				ClubID:       clubID,
				DataSourceID: row.ID,
				SourceColumn: strings.TrimSpace(srcCol),
				TargetField:  strings.ToLower(strings.TrimSpace(targetField)),
			})
			if err != nil {
				return fmt.Errorf("upsert field mapping: %w", err)
			}
			mappings = append(mappings, FieldMappingView{
				ID:           fm.ID,
				SourceColumn: fm.SourceColumn,
				TargetField:  fm.TargetField,
			})
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "DATA_SOURCE_CREATED", "data_source", row.ID, map[string]any{
			"source_type": row.SourceType,
			"source_name": row.SourceName,
		}); err != nil {
			return err
		}

		result = toDataSourceView(row, mappings)
		return nil
	})
	return result, err
}

// ListSources lists all configured spreadsheet data sources for a club.
func (s *Service) ListSources(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID) ([]DataSourceView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return nil, ErrForbidden
	}
	q := sqlc.New(s.pool)
	sources, err := q.ListDataSources(ctx, clubID)
	if err != nil {
		return nil, fmt.Errorf("list data sources: %w", err)
	}

	views := make([]DataSourceView, 0, len(sources))
	for _, src := range sources {
		rawMappings, err := q.ListFieldMappings(ctx, sqlc.ListFieldMappingsParams{
			ClubID:       clubID,
			DataSourceID: src.ID,
		})
		if err != nil {
			return nil, fmt.Errorf("list field mappings: %w", err)
		}
		mappings := make([]FieldMappingView, 0, len(rawMappings))
		for _, fm := range rawMappings {
			mappings = append(mappings, FieldMappingView{
				ID:           fm.ID,
				SourceColumn: fm.SourceColumn,
				TargetField:  fm.TargetField,
			})
		}
		views = append(views, toDataSourceView(src, mappings))
	}
	return views, nil
}

// PreviewImport parses and classifies spreadsheet rows into a PENDING sync run without mutating members.
func (s *Service) PreviewImport(ctx context.Context, actor *auth.AccessClaims, clubID, dataSourceID uuid.UUID, parsed *ParsedFile) (SyncRunDetailView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return SyncRunDetailView{}, ErrForbidden
	}
	if parsed == nil {
		return SyncRunDetailView{}, fmt.Errorf("%w: parsed spreadsheet is required", ErrBadRequest)
	}

	var detail SyncRunDetailView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		source, err := q.GetDataSourceByID(ctx, sqlc.GetDataSourceByIDParams{
			ClubID: clubID,
			ID:     dataSourceID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get data source: %w", err)
		}
		if source.Status != "ACTIVE" {
			return fmt.Errorf("%w: data source is not active", ErrConflict)
		}

		rawMappings, err := q.ListFieldMappings(ctx, sqlc.ListFieldMappingsParams{
			ClubID:       clubID,
			DataSourceID: dataSourceID,
		})
		if err != nil {
			return fmt.Errorf("list field mappings: %w", err)
		}
		columnToTarget := buildColumnResolver(rawMappings)

		// Preview runs intentionally leave idempotency_key as NULL; idempotency applies at Confirm.
		run, err := q.CreateSyncRun(ctx, sqlc.CreateSyncRunParams{
			ID:                   uuid.New(),
			ClubID:               clubID,
			DataSourceID:         dataSourceID,
			TriggeredByAccountID: actor.AccountID,
			IdempotencyKey:       pgtype.Text{},
			Status:               "PENDING",
		})
		if err != nil {
			return fmt.Errorf("create sync run: %w", err)
		}

		importRec, err := q.InsertMemberImportRecord(ctx, sqlc.InsertMemberImportRecordParams{
			ID:             uuid.New(),
			ClubID:         clubID,
			SyncRunID:      run.ID,
			FileName:       parsed.FileName,
			ChecksumSha256: parsed.ChecksumSHA256,
		})
		if err != nil {
			return fmt.Errorf("insert member import record: %w", err)
		}

		seenKeys := make(map[string]struct{}, len(parsed.Rows))
		itemViews := make([]SyncRunItemView, 0, len(parsed.Rows))
		conflictViews := make([]SyncConflictView, 0)

		var totalRead, createdCount, updatedCount, unchangedCount, errorCount, conflictCount int32

		for _, row := range parsed.Rows {
			totalRead++
			payload := mapRowPayload(row, columnToTarget)
			rawJSON, err := json.Marshal(payload)
			if err != nil {
				return fmt.Errorf("marshal row payload: %w", err)
			}

			var (
				memberID       pgtype.UUID
				classification string
				errMsg         pgtype.Text
			)

			if valErr := validateRowPayload(payload); valErr != "" {
				classification = "INVALID"
				errMsg = pgtype.Text{String: valErr, Valid: true}
				errorCount++
			} else if _, dup := seenKeys[strings.ToLower(payload.MemberCode)]; dup {
				classification = "DUPLICATE"
				errMsg = pgtype.Text{String: fmt.Sprintf("duplicate member_code %q in file", payload.MemberCode), Valid: true}
				errorCount++
			} else {
				seenKeys[strings.ToLower(payload.MemberCode)] = struct{}{}

				existing, found, err := matchMemberForRow(ctx, q, clubID, dataSourceID, payload.ExternalRowKey, payload.MemberCode)
				if err != nil {
					return err
				}
				if !found {
					classification = "NEW"
					createdCount++
				} else {
					memberID = pgtype.UUID{Bytes: existing.ID, Valid: true}
					conflicts, hasFill := compareMemberWithRow(existing, payload)
					if len(conflicts) > 0 {
						classification = "CONFLICT"
						conflictCount++
						for _, cf := range conflicts {
							insertedConflict, err := q.InsertSyncConflict(ctx, sqlc.InsertSyncConflictParams{
								ID:               uuid.New(),
								ClubID:           clubID,
								SyncRunID:        run.ID,
								MemberID:         existing.ID,
								FieldName:        cf.FieldName,
								ClubhubValue:     pgtype.Text{String: cf.ClubHubValue, Valid: true},
								SourceValue:      pgtype.Text{String: cf.SourceValue, Valid: true},
								ResolutionStatus: "OPEN",
							})
							if err != nil {
								return fmt.Errorf("insert sync conflict: %w", err)
							}
							conflictViews = append(conflictViews, toSyncConflictView(insertedConflict))
						}
					} else if hasFill || existing.MissingFromSource {
						classification = "UPDATED"
						updatedCount++
					} else {
						classification = "UNCHANGED"
						unchangedCount++
					}
				}
			}

			item, err := q.InsertSyncRunItem(ctx, sqlc.InsertSyncRunItemParams{
				ID:             uuid.New(),
				SyncRunID:      run.ID,
				RowNumber:      int32(row.RowNumber),
				MemberID:       memberID,
				Classification: classification,
				RawPayload:     rawJSON,
				ErrorMessage:   errMsg,
			})
			if err != nil {
				return fmt.Errorf("insert sync run item: %w", err)
			}
			itemViews = append(itemViews, toSyncRunItemView(item))
		}

		// Estimate how many previously linked members were omitted from this file without mutating DB state.
		links, err := q.ListExternalRecordLinksBySource(ctx, sqlc.ListExternalRecordLinksBySourceParams{
			ClubID:       clubID,
			DataSourceID: dataSourceID,
		})
		if err != nil {
			return fmt.Errorf("list external record links: %w", err)
		}
		var missingCandidates []uuid.UUID
		for _, link := range links {
			if !link.MissingFromSource {
				if _, ok := seenKeys[strings.ToLower(strings.TrimSpace(link.ExternalRowKey))]; !ok {
					missingCandidates = append(missingCandidates, link.MemberID)
				}
			}
		}

		updatedRun, err := q.UpdateSyncRunResult(ctx, sqlc.UpdateSyncRunResultParams{
			ClubID:         clubID,
			ID:             run.ID,
			Status:         "PENDING",
			IdempotencyKey: pgtype.Text{},
			TotalRead:      totalRead,
			CreatedCount:   createdCount,
			UpdatedCount:   updatedCount,
			UnchangedCount: unchangedCount,
			ErrorCount:     errorCount,
			ConflictCount:  conflictCount,
			FinishedAt:     pgtype.Timestamptz{},
		})
		if err != nil {
			return fmt.Errorf("update preview sync run counts: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "SPREADSHEET_SYNC_PREVIEWED", "sync_run", updatedRun.ID, map[string]any{
			"data_source_id": dataSourceID.String(),
			"total_read":     totalRead,
			"created_count":  createdCount,
			"updated_count":  updatedCount,
			"conflict_count": conflictCount,
			"error_count":    errorCount,
		}); err != nil {
			return err
		}

		runView := toSyncRunView(updatedRun)
		runView.MissingCount = len(missingCandidates)
		detail = SyncRunDetailView{
			Run: runView,
			ImportRecord: &ImportRecordView{
				ID:             importRec.ID,
				FileName:       importRec.FileName,
				ChecksumSHA256: importRec.ChecksumSha256,
				CreatedAt:      importRec.CreatedAt,
			},
			Items:            itemViews,
			Conflicts:        conflictViews,
			MissingMemberIDs: missingCandidates,
		}
		return nil
	})
	return detail, err
}

// ConfirmSyncRun commits a PENDING sync run once per Idempotency-Key and marks omitted members non-destructively.
func (s *Service) ConfirmSyncRun(ctx context.Context, actor *auth.AccessClaims, clubID, syncRunID uuid.UUID, idempotencyKey string, resolutions []InlineConflictResolution) (SyncRunDetailView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return SyncRunDetailView{}, ErrForbidden
	}
	cleanKey := strings.TrimSpace(idempotencyKey)
	if cleanKey == "" {
		return SyncRunDetailView{}, ErrIdempotencyRequired
	}

	if existingRun, found, err := s.lookupByIdempotencyKey(ctx, clubID, cleanKey); err != nil {
		return SyncRunDetailView{}, err
	} else if found {
		if existingRun.ID != syncRunID {
			return SyncRunDetailView{}, fmt.Errorf("%w: idempotency key already bound to another sync run", ErrConflict)
		}
		return s.loadSyncRunDetail(ctx, clubID, existingRun, true)
	}

	var detail SyncRunDetailView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		run, err := q.GetSyncRunByID(ctx, sqlc.GetSyncRunByIDParams{
			ClubID: clubID,
			ID:     syncRunID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get sync run: %w", err)
		}
		if run.Status != "PENDING" {
			return fmt.Errorf("%w: sync run %s is in status %s", ErrConflict, run.ID, run.Status)
		}

		for _, res := range resolutions {
			status := strings.ToUpper(strings.TrimSpace(res.ResolutionStatus))
			if status != "KEEP_CLUBHUB" && status != "USE_SOURCE" && status != "IGNORED" {
				return fmt.Errorf("%w: invalid conflict resolution %q", ErrBadRequest, res.ResolutionStatus)
			}
			if _, err := resolveConflictInTx(ctx, q, clubID, syncRunID, res.ConflictID, status, actor.AccountID); err != nil {
				return err
			}
		}

		conflicts, err := q.ListSyncConflictsByRun(ctx, sqlc.ListSyncConflictsByRunParams{
			ClubID:    clubID,
			SyncRunID: syncRunID,
		})
		if err != nil {
			return fmt.Errorf("list sync conflicts: %w", err)
		}

		resolvedByMember := make(map[uuid.UUID]map[string]sqlc.SyncConflict)
		for _, cf := range conflicts {
			if cf.ResolutionStatus == "OPEN" {
				return ErrUnresolvedConflicts
			}
			if _, ok := resolvedByMember[cf.MemberID]; !ok {
				resolvedByMember[cf.MemberID] = make(map[string]sqlc.SyncConflict)
			}
			resolvedByMember[cf.MemberID][cf.FieldName] = cf
		}

		items, err := q.ListSyncRunItems(ctx, syncRunID)
		if err != nil {
			return fmt.Errorf("list sync run items: %w", err)
		}

		seenExternalKeys := make(map[string]struct{}, len(items))
		itemViews := make([]SyncRunItemView, 0, len(items))
		var totalRead, createdCount, updatedCount, unchangedCount, errorCount int32

		for _, item := range items {
			totalRead++
			var payload normalizedRowPayload
			if err := json.Unmarshal(item.RawPayload, &payload); err != nil {
				return fmt.Errorf("unmarshal sync item payload: %w", err)
			}

			switch item.Classification {
			case "NEW":
				created, err := createMemberFromRow(ctx, q, clubID, actor.AccountID, payload)
				if err != nil {
					return err
				}
				if _, err := q.UpsertExternalRecordLink(ctx, sqlc.UpsertExternalRecordLinkParams{
					ID:             uuid.New(),
					ClubID:         clubID,
					DataSourceID:   run.DataSourceID,
					MemberID:       created.ID,
					LastSeenRunID:  pgtype.UUID{Bytes: syncRunID, Valid: true},
					ExternalRowKey: payload.ExternalRowKey,
				}); err != nil {
					return fmt.Errorf("upsert external record link: %w", err)
				}
				seenExternalKeys[strings.ToLower(strings.TrimSpace(payload.ExternalRowKey))] = struct{}{}
				createdCount++
				item.MemberID = pgtype.UUID{Bytes: created.ID, Valid: true}

			case "UPDATED", "UNCHANGED", "CONFLICT":
				if !item.MemberID.Valid {
					return fmt.Errorf("%w: missing matched member_id on row %d", ErrConflict, item.RowNumber)
				}
				targetID := uuid.UUID(item.MemberID.Bytes)
				existing, err := q.GetMemberByID(ctx, sqlc.GetMemberByIDParams{
					ClubID: clubID,
					ID:     targetID,
				})
				if err != nil {
					return fmt.Errorf("get matched member: %w", err)
				}

				memberUpdated, err := applyRowUpdate(ctx, q, clubID, existing, payload, resolvedByMember[targetID])
				if err != nil {
					return err
				}
				if existing.MissingFromSource {
					if _, err := q.SetMemberMissingFromSource(ctx, sqlc.SetMemberMissingFromSourceParams{
						ClubID:            clubID,
						ID:                existing.ID,
						MissingFromSource: false,
					}); err != nil {
						return fmt.Errorf("clear missing_from_source: %w", err)
					}
					memberUpdated = true
				}

				if _, err := q.UpsertExternalRecordLink(ctx, sqlc.UpsertExternalRecordLinkParams{
					ID:             uuid.New(),
					ClubID:         clubID,
					DataSourceID:   run.DataSourceID,
					MemberID:       existing.ID,
					LastSeenRunID:  pgtype.UUID{Bytes: syncRunID, Valid: true},
					ExternalRowKey: payload.ExternalRowKey,
				}); err != nil {
					return fmt.Errorf("upsert external record link: %w", err)
				}
				seenExternalKeys[strings.ToLower(strings.TrimSpace(payload.ExternalRowKey))] = struct{}{}

				if memberUpdated {
					updatedCount++
				} else {
					unchangedCount++
				}

			case "INVALID", "DUPLICATE":
				errorCount++
			}

			itemViews = append(itemViews, toSyncRunItemView(item))
		}

		// Non-destructive removal detection: flag members previously linked to this source who are omitted now.
		links, err := q.ListExternalRecordLinksBySource(ctx, sqlc.ListExternalRecordLinksBySourceParams{
			ClubID:       clubID,
			DataSourceID: run.DataSourceID,
		})
		if err != nil {
			return fmt.Errorf("list external record links: %w", err)
		}

		missingMemberIDs := make([]uuid.UUID, 0)
		for _, link := range links {
			if _, seen := seenExternalKeys[strings.ToLower(strings.TrimSpace(link.ExternalRowKey))]; !seen {
				if _, err := q.MarkExternalLinkMissing(ctx, sqlc.MarkExternalLinkMissingParams{
					ClubID: clubID,
					ID:     link.ID,
				}); err != nil {
					return fmt.Errorf("mark external link missing: %w", err)
				}
				if _, err := q.SetMemberMissingFromSource(ctx, sqlc.SetMemberMissingFromSourceParams{
					ClubID:            clubID,
					ID:                link.MemberID,
					MissingFromSource: true,
				}); err != nil {
					return fmt.Errorf("mark member missing_from_source: %w", err)
				}
				missingMemberIDs = append(missingMemberIDs, link.MemberID)
			}
		}

		finalStatus := "COMPLETED"
		if errorCount > 0 {
			finalStatus = "COMPLETED_WITH_ERRORS"
		}

		confirmedRun, err := q.UpdateSyncRunResult(ctx, sqlc.UpdateSyncRunResultParams{
			ClubID:         clubID,
			ID:             syncRunID,
			Status:         finalStatus,
			IdempotencyKey: pgtype.Text{String: cleanKey, Valid: true},
			TotalRead:      totalRead,
			CreatedCount:   createdCount,
			UpdatedCount:   updatedCount,
			UnchangedCount: unchangedCount,
			ErrorCount:     errorCount,
			ConflictCount:  int32(len(conflicts)),
			FinishedAt:     pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		})
		if err != nil {
			return mapSyncDBError(err, "confirm sync run")
		}

		missingIDStrings := make([]string, 0, len(missingMemberIDs))
		for _, id := range missingMemberIDs {
			missingIDStrings = append(missingIDStrings, id.String())
		}
		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "SPREADSHEET_SYNC_CONFIRMED", "sync_run", confirmedRun.ID, map[string]any{
			"data_source_id":            run.DataSourceID.String(),
			"status":                    finalStatus,
			"created_count":             createdCount,
			"updated_count":             updatedCount,
			"unchanged_count":           unchangedCount,
			"error_count":               errorCount,
			"conflict_count":            len(conflicts),
			"missing_from_source_count": len(missingMemberIDs),
			"missing_member_ids":        missingIDStrings,
		}); err != nil {
			return err
		}

		conflictViews := make([]SyncConflictView, 0, len(conflicts))
		for _, cf := range conflicts {
			conflictViews = append(conflictViews, toSyncConflictView(cf))
		}
		runView := toSyncRunView(confirmedRun)
		runView.MissingCount = len(missingMemberIDs)
		detail = SyncRunDetailView{
			Run:              runView,
			Items:            itemViews,
			Conflicts:        conflictViews,
			MissingMemberIDs: missingMemberIDs,
		}
		return nil
	})
	return detail, err
}

// CancelSyncRun transitions a PENDING preview sync run to CANCELLED without altering members.
func (s *Service) CancelSyncRun(ctx context.Context, actor *auth.AccessClaims, clubID, syncRunID uuid.UUID) (SyncRunView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return SyncRunView{}, ErrForbidden
	}

	var view SyncRunView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		run, err := q.GetSyncRunByID(ctx, sqlc.GetSyncRunByIDParams{
			ClubID: clubID,
			ID:     syncRunID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get sync run: %w", err)
		}
		if run.Status != "PENDING" {
			return fmt.Errorf("%w: only PENDING sync runs can be cancelled (current status %s)", ErrConflict, run.Status)
		}

		cancelled, err := q.UpdateSyncRunResult(ctx, sqlc.UpdateSyncRunResultParams{
			ClubID:         clubID,
			ID:             syncRunID,
			Status:         "CANCELLED",
			IdempotencyKey: pgtype.Text{},
			TotalRead:      run.TotalRead,
			CreatedCount:   run.CreatedCount,
			UpdatedCount:   run.UpdatedCount,
			UnchangedCount: run.UnchangedCount,
			ErrorCount:     run.ErrorCount,
			ConflictCount:  run.ConflictCount,
			FinishedAt:     pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		})
		if err != nil {
			return fmt.Errorf("cancel sync run: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "SPREADSHEET_SYNC_CANCELLED", "sync_run", cancelled.ID, map[string]any{
			"data_source_id": run.DataSourceID.String(),
		}); err != nil {
			return err
		}

		view = toSyncRunView(cancelled)
		return nil
	})
	return view, err
}

// ResolveConflict records a human resolution decision on an OPEN sync conflict within a PENDING run.
func (s *Service) ResolveConflict(ctx context.Context, actor *auth.AccessClaims, clubID, syncRunID, conflictID uuid.UUID, resolutionStatus string) (SyncConflictView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return SyncConflictView{}, ErrForbidden
	}

	status := strings.ToUpper(strings.TrimSpace(resolutionStatus))
	if status != "KEEP_CLUBHUB" && status != "USE_SOURCE" && status != "IGNORED" {
		return SyncConflictView{}, fmt.Errorf("%w: invalid resolution_status %q", ErrBadRequest, resolutionStatus)
	}

	var view SyncConflictView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		run, err := q.GetSyncRunByID(ctx, sqlc.GetSyncRunByIDParams{
			ClubID: clubID,
			ID:     syncRunID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get sync run: %w", err)
		}
		if run.Status != "PENDING" {
			return fmt.Errorf("%w: cannot resolve conflict when sync run is %s", ErrConflict, run.Status)
		}

		resolved, err := resolveConflictInTx(ctx, q, clubID, syncRunID, conflictID, status, actor.AccountID)
		if err != nil {
			return err
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "SYNC_CONFLICT_RESOLVED", "sync_conflict", resolved.ID, map[string]any{
			"sync_run_id":       syncRunID.String(),
			"member_id":         resolved.MemberID.String(),
			"field_name":        resolved.FieldName,
			"resolution_status": resolved.ResolutionStatus,
		}); err != nil {
			return err
		}

		view = toSyncConflictView(resolved)
		return nil
	})
	return view, err
}

// ListSyncRuns lists historical sync runs for a club with pagination.
func (s *Service) ListSyncRuns(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, limit, offset int) ([]SyncRunView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return nil, ErrForbidden
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	q := sqlc.New(s.pool)
	rows, err := q.ListSyncRuns(ctx, sqlc.ListSyncRunsParams{
		ClubID: clubID,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("list sync runs: %w", err)
	}

	views := make([]SyncRunView, 0, len(rows))
	for _, r := range rows {
		views = append(views, toSyncRunView(r))
	}
	return views, nil
}

// ListSyncConflicts lists all detected conflicts for a given club sync run.
func (s *Service) ListSyncConflicts(ctx context.Context, actor *auth.AccessClaims, clubID, syncRunID uuid.UUID) ([]SyncConflictView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return nil, ErrForbidden
	}

	q := sqlc.New(s.pool)
	if _, err := q.GetSyncRunByID(ctx, sqlc.GetSyncRunByIDParams{
		ClubID: clubID,
		ID:     syncRunID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get sync run: %w", err)
	}

	rows, err := q.ListSyncConflictsByRun(ctx, sqlc.ListSyncConflictsByRunParams{
		ClubID:    clubID,
		SyncRunID: syncRunID,
	})
	if err != nil {
		return nil, fmt.Errorf("list sync conflicts: %w", err)
	}

	views := make([]SyncConflictView, 0, len(rows))
	for _, cf := range rows {
		views = append(views, toSyncConflictView(cf))
	}
	return views, nil
}

func (s *Service) lookupByIdempotencyKey(ctx context.Context, clubID uuid.UUID, key string) (sqlc.SyncRun, bool, error) {
	q := sqlc.New(s.pool)
	run, err := q.GetSyncRunByIdempotencyKey(ctx, sqlc.GetSyncRunByIdempotencyKeyParams{
		ClubID:         clubID,
		IdempotencyKey: pgtype.Text{String: key, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.SyncRun{}, false, nil
		}
		return sqlc.SyncRun{}, false, fmt.Errorf("lookup sync run by idempotency key: %w", err)
	}
	return run, true, nil
}

func (s *Service) loadSyncRunDetail(ctx context.Context, clubID uuid.UUID, run sqlc.SyncRun, replayed bool) (SyncRunDetailView, error) {
	q := sqlc.New(s.pool)
	items, err := q.ListSyncRunItems(ctx, run.ID)
	if err != nil {
		return SyncRunDetailView{}, fmt.Errorf("list sync run items: %w", err)
	}
	conflicts, err := q.ListSyncConflictsByRun(ctx, sqlc.ListSyncConflictsByRunParams{
		ClubID:    clubID,
		SyncRunID: run.ID,
	})
	if err != nil {
		return SyncRunDetailView{}, fmt.Errorf("list sync conflicts: %w", err)
	}

	itemViews := make([]SyncRunItemView, 0, len(items))
	for _, it := range items {
		itemViews = append(itemViews, toSyncRunItemView(it))
	}
	conflictViews := make([]SyncConflictView, 0, len(conflicts))
	for _, cf := range conflicts {
		conflictViews = append(conflictViews, toSyncConflictView(cf))
	}
	return SyncRunDetailView{
		Run:       toSyncRunView(run),
		Items:     itemViews,
		Conflicts: conflictViews,
		Replayed:  replayed,
	}, nil
}

func (s *Service) withTx(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := fn(sqlc.New(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func resolveConflictInTx(ctx context.Context, q *sqlc.Queries, clubID, syncRunID, conflictID uuid.UUID, status string, actorID uuid.UUID) (sqlc.SyncConflict, error) {
	conflicts, err := q.ListSyncConflictsByRun(ctx, sqlc.ListSyncConflictsByRunParams{
		ClubID:    clubID,
		SyncRunID: syncRunID,
	})
	if err != nil {
		return sqlc.SyncConflict{}, fmt.Errorf("list sync conflicts: %w", err)
	}

	var target *sqlc.SyncConflict
	for i := range conflicts {
		if conflicts[i].ID == conflictID {
			target = &conflicts[i]
			break
		}
	}
	if target == nil {
		return sqlc.SyncConflict{}, ErrNotFound
	}
	if target.ResolutionStatus != "OPEN" {
		return sqlc.SyncConflict{}, fmt.Errorf("%w: conflict %s already resolved as %s", ErrConflict, conflictID, target.ResolutionStatus)
	}

	resolved, err := q.ResolveSyncConflict(ctx, sqlc.ResolveSyncConflictParams{
		ClubID:              clubID,
		ID:                  conflictID,
		ResolutionStatus:    status,
		ResolvedByAccountID: pgtype.UUID{Bytes: actorID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.SyncConflict{}, fmt.Errorf("%w: conflict %s is no longer OPEN", ErrConflict, conflictID)
		}
		return sqlc.SyncConflict{}, fmt.Errorf("resolve sync conflict: %w", err)
	}
	return resolved, nil
}

func buildColumnResolver(mappings []sqlc.FieldMapping) map[string]string {
	resolver := make(map[string]string, len(mappings))
	for _, fm := range mappings {
		resolver[strings.ToLower(strings.TrimSpace(fm.SourceColumn))] = strings.ToLower(strings.TrimSpace(fm.TargetField))
	}
	return resolver
}

func mapRowPayload(row ParsedRow, columnToTarget map[string]string) normalizedRowPayload {
	payload := normalizedRowPayload{
		RawColumns: row.Values,
	}

	for col, val := range row.Values {
		trimmedVal := strings.TrimSpace(val)
		if trimmedVal == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(col))
		target, ok := columnToTarget[key]
		if !ok {
			target = defaultHeaderAliases[key]
		}
		switch target {
		case "member_code":
			payload.MemberCode = trimmedVal
			payload.ExternalRowKey = trimmedVal
		case "full_name":
			payload.FullName = trimmedVal
		case "email":
			payload.Email = trimmedVal
		case "phone":
			payload.Phone = trimmedVal
		case "gender":
			payload.Gender = trimmedVal
		case "date_of_birth":
			payload.DateOfBirth = strings.ReplaceAll(trimmedVal, "/", "-")
		case "hometown":
			payload.Hometown = trimmedVal
		case "joined_at":
			payload.JoinedAt = strings.ReplaceAll(trimmedVal, "/", "-")
		}
	}

	return payload
}

func validateRowPayload(payload normalizedRowPayload) string {
	if payload.MemberCode == "" {
		return "member_code is required"
	}
	if len(payload.MemberCode) > 50 {
		return "member_code exceeds 50 characters"
	}
	if len(payload.FullName) < 2 || len(payload.FullName) > 150 {
		return "full_name must be between 2 and 150 characters"
	}
	if payload.Email != "" {
		if _, err := mail.ParseAddress(payload.Email); err != nil || !strings.Contains(payload.Email, ".") {
			return fmt.Sprintf("invalid email %q", payload.Email)
		}
	}
	if payload.DateOfBirth != "" {
		if _, err := time.Parse("2006-01-02", payload.DateOfBirth); err != nil {
			return fmt.Sprintf("invalid date_of_birth %q (expected YYYY-MM-DD)", payload.DateOfBirth)
		}
	}
	if payload.JoinedAt != "" {
		if _, err := time.Parse("2006-01-02", payload.JoinedAt); err != nil {
			return fmt.Sprintf("invalid joined_at %q (expected YYYY-MM-DD)", payload.JoinedAt)
		}
	}
	return ""
}

func matchMemberForRow(ctx context.Context, q *sqlc.Queries, clubID, dataSourceID uuid.UUID, externalRowKey, memberCode string) (sqlc.Member, bool, error) {
	link, err := q.GetExternalRecordLink(ctx, sqlc.GetExternalRecordLinkParams{
		ClubID:         clubID,
		DataSourceID:   dataSourceID,
		ExternalRowKey: externalRowKey,
	})
	if err == nil {
		m, err := q.GetMemberByID(ctx, sqlc.GetMemberByIDParams{
			ClubID: clubID,
			ID:     link.MemberID,
		})
		if err == nil {
			return m, true, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Member{}, false, fmt.Errorf("get linked member: %w", err)
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Member{}, false, fmt.Errorf("get external record link: %w", err)
	}

	// Fallback matching is strictly by club-scoped member_code (never full_name or email alone).
	m, err := q.GetMemberByCode(ctx, sqlc.GetMemberByCodeParams{
		ClubID:     clubID,
		MemberCode: memberCode,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Member{}, false, nil
		}
		return sqlc.Member{}, false, fmt.Errorf("get member by code: %w", err)
	}
	return m, true, nil
}

func compareMemberWithRow(m sqlc.Member, row normalizedRowPayload) ([]detectedFieldConflict, bool) {
	type pair struct {
		field     string
		clubVal   string
		sourceVal string
		fold      bool
	}
	pairs := []pair{
		{field: "full_name", clubVal: m.FullName, sourceVal: row.FullName},
		{field: "email", clubVal: textOrEmpty(m.Email), sourceVal: row.Email, fold: true},
		{field: "phone", clubVal: textOrEmpty(m.Phone), sourceVal: row.Phone},
		{field: "gender", clubVal: textOrEmpty(m.Gender), sourceVal: row.Gender, fold: true},
		{field: "date_of_birth", clubVal: dateOrEmpty(m.DateOfBirth), sourceVal: row.DateOfBirth},
		{field: "hometown", clubVal: textOrEmpty(m.Hometown), sourceVal: row.Hometown},
		{field: "joined_at", clubVal: dateOrEmpty(m.JoinedAt), sourceVal: row.JoinedAt},
	}

	var conflicts []detectedFieldConflict
	hasFill := false
	for _, p := range pairs {
		src := strings.TrimSpace(p.sourceVal)
		if src == "" {
			continue
		}
		club := strings.TrimSpace(p.clubVal)
		if club == "" {
			hasFill = true
			continue
		}
		equal := club == src
		if p.fold {
			equal = strings.EqualFold(club, src)
		}
		if !equal {
			conflicts = append(conflicts, detectedFieldConflict{
				FieldName:    p.field,
				ClubHubValue: club,
				SourceValue:  src,
			})
		}
	}
	return conflicts, hasFill
}

func createMemberFromRow(ctx context.Context, q *sqlc.Queries, clubID, actorID uuid.UUID, payload normalizedRowPayload) (sqlc.Member, error) {
	memberID := uuid.New()
	m, err := q.CreateMember(ctx, sqlc.CreateMemberParams{
		ID:          memberID,
		ClubID:      clubID,
		MemberCode:  payload.MemberCode,
		FullName:    payload.FullName,
		Email:       nonEmptyPgText(payload.Email),
		Phone:       nonEmptyPgText(payload.Phone),
		Gender:      nonEmptyPgText(payload.Gender),
		Hometown:    nonEmptyPgText(payload.Hometown),
		DateOfBirth: parsePgDate(payload.DateOfBirth),
		JoinedAt:    parsePgDate(payload.JoinedAt),
		Status:      "ACTIVE",
	})
	if err != nil {
		return sqlc.Member{}, mapSyncDBError(err, "create member from sync")
	}

	if _, err := q.InsertMemberStatusHistory(ctx, sqlc.InsertMemberStatusHistoryParams{
		ID:                 uuid.New(),
		ClubID:             clubID,
		MemberID:           m.ID,
		FromStatus:         pgtype.Text{},
		ToStatus:           "ACTIVE",
		Reason:             "Created via spreadsheet sync",
		ChangedByAccountID: actorID,
	}); err != nil {
		return sqlc.Member{}, fmt.Errorf("insert member status history: %w", err)
	}
	return m, nil
}

func applyRowUpdate(
	ctx context.Context,
	q *sqlc.Queries,
	clubID uuid.UUID,
	existing sqlc.Member,
	payload normalizedRowPayload,
	conflicts map[string]sqlc.SyncConflict,
) (bool, error) {
	params := sqlc.UpdateMemberProfileParams{
		ClubID: clubID,
		ID:     existing.ID,
	}
	changed := false

	resolveField := func(field, clubVal, srcVal string, apply func(string)) {
		src := strings.TrimSpace(srcVal)
		if src == "" {
			return
		}
		if strings.TrimSpace(clubVal) == "" {
			apply(src)
			changed = true
			return
		}
		if cf, ok := conflicts[field]; ok && cf.ResolutionStatus == "USE_SOURCE" {
			apply(src)
			changed = true
		}
	}

	resolveField("full_name", existing.FullName, payload.FullName, func(v string) {
		params.FullName = pgtype.Text{String: v, Valid: true}
	})
	resolveField("email", textOrEmpty(existing.Email), payload.Email, func(v string) {
		params.Email = pgtype.Text{String: v, Valid: true}
	})
	resolveField("phone", textOrEmpty(existing.Phone), payload.Phone, func(v string) {
		params.Phone = pgtype.Text{String: v, Valid: true}
	})
	resolveField("gender", textOrEmpty(existing.Gender), payload.Gender, func(v string) {
		params.Gender = pgtype.Text{String: v, Valid: true}
	})
	resolveField("hometown", textOrEmpty(existing.Hometown), payload.Hometown, func(v string) {
		params.Hometown = pgtype.Text{String: v, Valid: true}
	})
	resolveField("date_of_birth", dateOrEmpty(existing.DateOfBirth), payload.DateOfBirth, func(v string) {
		params.DateOfBirth = parsePgDate(v)
	})
	resolveField("joined_at", dateOrEmpty(existing.JoinedAt), payload.JoinedAt, func(v string) {
		params.JoinedAt = parsePgDate(v)
	})

	if !changed {
		return false, nil
	}
	if _, err := q.UpdateMemberProfile(ctx, params); err != nil {
		return false, mapSyncDBError(err, "update member from sync")
	}
	return true, nil
}

func insertAuditLog(ctx context.Context, q *sqlc.Queries, clubID, actorID uuid.UUID, action, entityType string, entityID uuid.UUID, metadata map[string]any) error {
	payload, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("marshal audit log metadata: %w", err)
	}
	if _, err := q.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		ID:             uuid.New(),
		ClubID:         pgtype.UUID{Bytes: clubID, Valid: true},
		ActorAccountID: pgtype.UUID{Bytes: actorID, Valid: true},
		Action:         action,
		EntityType:     entityType,
		EntityID:       pgtype.UUID{Bytes: entityID, Valid: true},
		Metadata:       payload,
	}); err != nil {
		return fmt.Errorf("insert audit log %s: %w", action, err)
	}
	return nil
}

func mapSyncDBError(err error, op string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("%w: %s", ErrConflict, op)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func toDataSourceView(src sqlc.DataSource, mappings []FieldMappingView) DataSourceView {
	return DataSourceView{
		ID:                 src.ID,
		ClubID:             src.ClubID,
		SourceType:         src.SourceType,
		SourceName:         src.SourceName,
		ExternalResourceID: fromPgText(src.ExternalResourceID),
		Status:             src.Status,
		Mappings:           mappings,
		CreatedAt:          src.CreatedAt,
	}
}

func toSyncRunView(r sqlc.SyncRun) SyncRunView {
	var finishedAt *time.Time
	if r.FinishedAt.Valid {
		t := r.FinishedAt.Time
		finishedAt = &t
	}
	return SyncRunView{
		ID:                   r.ID,
		ClubID:               r.ClubID,
		DataSourceID:         r.DataSourceID,
		TriggeredByAccountID: r.TriggeredByAccountID,
		IdempotencyKey:       fromPgText(r.IdempotencyKey),
		Status:               r.Status,
		TotalRead:            r.TotalRead,
		CreatedCount:         r.CreatedCount,
		UpdatedCount:         r.UpdatedCount,
		UnchangedCount:       r.UnchangedCount,
		ErrorCount:           r.ErrorCount,
		ConflictCount:        r.ConflictCount,
		StartedAt:            r.StartedAt,
		FinishedAt:           finishedAt,
	}
}

func toSyncRunItemView(it sqlc.SyncRunItem) SyncRunItemView {
	return SyncRunItemView{
		ID:             it.ID,
		RowNumber:      it.RowNumber,
		MemberID:       fromPgUUID(it.MemberID),
		Classification: it.Classification,
		RawPayload:     json.RawMessage(it.RawPayload),
		ErrorMessage:   fromPgText(it.ErrorMessage),
	}
}

func toSyncConflictView(cf sqlc.SyncConflict) SyncConflictView {
	var resolvedAt *time.Time
	if cf.ResolvedAt.Valid {
		t := cf.ResolvedAt.Time
		resolvedAt = &t
	}
	return SyncConflictView{
		ID:                  cf.ID,
		SyncRunID:           cf.SyncRunID,
		MemberID:            cf.MemberID,
		FieldName:           cf.FieldName,
		ClubHubValue:        fromPgText(cf.ClubhubValue),
		SourceValue:         fromPgText(cf.SourceValue),
		ResolutionStatus:    cf.ResolutionStatus,
		ResolvedByAccountID: fromPgUUID(cf.ResolvedByAccountID),
		ResolvedAt:          resolvedAt,
	}
}

func toPgText(s *string) pgtype.Text {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}

func nonEmptyPgText(s string) pgtype.Text {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: trimmed, Valid: true}
}

func fromPgText(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}

func textOrEmpty(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

func fromPgUUID(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	v := uuid.UUID(id.Bytes)
	return &v
}

func parsePgDate(raw string) pgtype.Date {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return pgtype.Date{}
	}
	parsed, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: parsed, Valid: true}
}

func dateOrEmpty(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}
