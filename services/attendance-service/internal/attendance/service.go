package attendance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrNotFound indicates the requested session or attendance record does not exist in scope.
	ErrNotFound = errors.New("attendance resource not found")
	// ErrForbidden indicates the actor lacks role permission for the requested action.
	ErrForbidden = errors.New("forbidden")
	// ErrConflict indicates an invalid session state transition or conflict.
	ErrConflict = errors.New("attendance resource conflict")
	// ErrValidation indicates invalid session type, time range, status, or missing correction reason.
	ErrValidation = errors.New("validation error")
	// ErrAlreadyRecorded indicates an attendance record already exists for (session_id, member_id).
	ErrAlreadyRecorded = errors.New("attendance already recorded for this member in session")
	// ErrSessionNotOpen indicates recording was attempted while session is not in OPEN status.
	ErrSessionNotOpen = errors.New("attendance session is not OPEN")
	// ErrEventServiceNotConfigured indicates bulk import from event participants requires EVENT_SERVICE_URL.
	ErrEventServiceNotConfigured = errors.New("event-service URL is not configured")
)

// SessionView represents an attendance session within an event.
type SessionView struct {
	ID                 uuid.UUID `json:"id"`
	ClubID             uuid.UUID `json:"club_id"`
	EventID            uuid.UUID `json:"event_id"`
	Name               string    `json:"name"`
	SessionType        string    `json:"session_type"`
	StartsAt           time.Time `json:"starts_at"`
	EndsAt             time.Time `json:"ends_at"`
	Status             string    `json:"status"`
	CreatedByAccountID uuid.UUID `json:"created_by_account_id"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// RecordView represents one member's attendance outcome in a session.
type RecordView struct {
	ID                  uuid.UUID  `json:"id"`
	ClubID              uuid.UUID  `json:"club_id"`
	SessionID           uuid.UUID  `json:"session_id"`
	EventID             uuid.UUID  `json:"event_id"`
	MemberID            uuid.UUID  `json:"member_id"`
	Status              string     `json:"status"`
	RecordedByAccountID uuid.UUID  `json:"recorded_by_account_id"`
	RecordedAt          time.Time  `json:"recorded_at"`
	UpdatedByAccountID  *uuid.UUID `json:"updated_by_account_id,omitempty"`
	UpdatedAt           *time.Time `json:"updated_at,omitempty"`
	Note                *string    `json:"note,omitempty"`
}

// ChangeHistoryView represents one audited attendance status correction.
type ChangeHistoryView struct {
	ID                 uuid.UUID `json:"id"`
	ClubID             uuid.UUID `json:"club_id"`
	AttendanceRecordID uuid.UUID `json:"attendance_record_id"`
	FromStatus         *string   `json:"from_status,omitempty"`
	ToStatus           string    `json:"to_status"`
	Reason             string    `json:"reason"`
	ChangedByAccountID uuid.UUID `json:"changed_by_account_id"`
	ChangedAt          time.Time `json:"changed_at"`
}

// SessionAttendanceView bundles a session with its records and correction history.
type SessionAttendanceView struct {
	Session       SessionView         `json:"session"`
	Records       []RecordView        `json:"records"`
	ChangeHistory []ChangeHistoryView `json:"change_history"`
}

// BulkRecordItem specifies one member attendance item in a bulk request.
type BulkRecordItem struct {
	MemberID uuid.UUID
	Status   string
	Note     *string
}

// BulkRecordInput specifies explicit records and/or event-service participant import.
type BulkRecordInput struct {
	Records                     []BulkRecordItem
	ImportFromEventParticipants bool
	DefaultStatus               string
}

// BulkRecordResult summarizes how many records were created vs skipped as already present.
type BulkRecordResult struct {
	CreatedCount int          `json:"created_count"`
	SkippedCount int          `json:"skipped_count"`
	Records      []RecordView `json:"records"`
}

// CreateSessionInput holds validated parameters for creating an attendance session.
type CreateSessionInput struct {
	Name        string
	SessionType string
	StartsAt    time.Time
	EndsAt      time.Time
}

// Service implements multi-session attendance tracking, bulk recording, and audited corrections.
type Service struct {
	pool        *pgxpool.Pool
	eventClient EventParticipantsClient
	logger      *slog.Logger
}

// NewService constructs an attendance Service.
func NewService(pool *pgxpool.Pool, eventClient EventParticipantsClient, logger *slog.Logger) *Service {
	if eventClient == nil {
		eventClient = NoopEventParticipantsClient{}
	}
	return &Service{
		pool:        pool,
		eventClient: eventClient,
		logger:      logger,
	}
}

// CreateSession creates a new SCHEDULED attendance session for an event.
func (s *Service) CreateSession(ctx context.Context, actor *auth.AccessClaims, clubID, eventID uuid.UUID, input CreateSessionInput) (SessionView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return SessionView{}, ErrForbidden
	}

	sessionType := strings.ToUpper(strings.TrimSpace(input.SessionType))
	if !isValidSessionType(sessionType) {
		return SessionView{}, fmt.Errorf("%w: invalid session_type %q", ErrValidation, input.SessionType)
	}
	if !input.EndsAt.After(input.StartsAt) {
		return SessionView{}, fmt.Errorf("%w: ends_at must be after starts_at", ErrValidation)
	}

	var view SessionView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.CreateAttendanceSession(ctx, sqlc.CreateAttendanceSessionParams{
			ID:                 uuid.New(),
			ClubID:             clubID,
			EventID:            eventID,
			Name:               input.Name,
			SessionType:        sessionType,
			StartsAt:           input.StartsAt.UTC(),
			EndsAt:             input.EndsAt.UTC(),
			Status:             "SCHEDULED",
			CreatedByAccountID: actor.AccountID,
		})
		if err != nil {
			return mapDBError(err, "create attendance session")
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "ATTENDANCE_SESSION_CREATED", "attendance_session", row.ID, map[string]any{
			"event_id":     eventID.String(),
			"session_type": row.SessionType,
		}); err != nil {
			return err
		}

		view = toSessionView(row)
		return nil
	})
	return view, err
}

// ListSessionsByEvent lists chronological attendance sessions for eventID within clubID.
func (s *Service) ListSessionsByEvent(ctx context.Context, actor *auth.AccessClaims, clubID, eventID uuid.UUID) ([]SessionView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return nil, ErrForbidden
	}

	q := sqlc.New(s.pool)
	rows, err := q.ListAttendanceSessionsByEvent(ctx, sqlc.ListAttendanceSessionsByEventParams{
		ClubID:  clubID,
		EventID: eventID,
	})
	if err != nil {
		return nil, fmt.Errorf("list attendance sessions: %w", err)
	}
	out := make([]SessionView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSessionView(r))
	}
	return out, nil
}

// OpenSession transitions a SCHEDULED session to OPEN for recording.
func (s *Service) OpenSession(ctx context.Context, actor *auth.AccessClaims, clubID, eventID, sessionID uuid.UUID) (SessionView, error) {
	return s.transitionSession(ctx, actor, clubID, eventID, sessionID, "SCHEDULED", "OPEN", "ATTENDANCE_SESSION_OPENED")
}

// CloseSession transitions an OPEN session to CLOSED.
func (s *Service) CloseSession(ctx context.Context, actor *auth.AccessClaims, clubID, eventID, sessionID uuid.UUID) (SessionView, error) {
	return s.transitionSession(ctx, actor, clubID, eventID, sessionID, "OPEN", "CLOSED", "ATTENDANCE_SESSION_CLOSED")
}

func (s *Service) transitionSession(
	ctx context.Context,
	actor *auth.AccessClaims,
	clubID, eventID, sessionID uuid.UUID,
	expectedStatus, targetStatus, auditAction string,
) (SessionView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return SessionView{}, ErrForbidden
	}

	var view SessionView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		sess, err := q.GetAttendanceSessionByID(ctx, sqlc.GetAttendanceSessionByIDParams{
			ClubID: clubID,
			ID:     sessionID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get attendance session: %w", err)
		}
		if sess.EventID != eventID {
			return ErrNotFound
		}
		if sess.Status != expectedStatus {
			return fmt.Errorf("%w: session %s is %s (expected %s)", ErrConflict, sessionID, sess.Status, expectedStatus)
		}

		updated, err := q.UpdateAttendanceSessionStatus(ctx, sqlc.UpdateAttendanceSessionStatusParams{
			ClubID: clubID,
			ID:     sessionID,
			Status: targetStatus,
		})
		if err != nil {
			return fmt.Errorf("update attendance session status: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, auditAction, "attendance_session", sessionID, map[string]any{
			"event_id":    eventID.String(),
			"from_status": sess.Status,
			"to_status":   targetStatus,
		}); err != nil {
			return err
		}

		view = toSessionView(updated)
		return nil
	})
	return view, err
}

// RecordSingle records a single member's attendance inside an OPEN session.
func (s *Service) RecordSingle(
	ctx context.Context,
	actor *auth.AccessClaims,
	clubID, eventID, sessionID, memberID uuid.UUID,
	status string,
	note *string,
) (RecordView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return RecordView{}, ErrForbidden
	}

	normStatus := strings.ToUpper(strings.TrimSpace(status))
	if !isValidAttendanceStatus(normStatus) {
		return RecordView{}, fmt.Errorf("%w: invalid attendance status %q", ErrValidation, status)
	}

	var view RecordView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		sess, err := q.GetAttendanceSessionByID(ctx, sqlc.GetAttendanceSessionByIDParams{
			ClubID: clubID,
			ID:     sessionID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get attendance session: %w", err)
		}
		if sess.EventID != eventID {
			return ErrNotFound
		}
		if sess.Status != "OPEN" {
			return ErrSessionNotOpen
		}

		rec, err := q.InsertAttendanceRecord(ctx, sqlc.InsertAttendanceRecordParams{
			ID:                  uuid.New(),
			ClubID:              clubID,
			SessionID:           sessionID,
			EventID:             eventID,
			MemberID:            memberID,
			Status:              normStatus,
			RecordedByAccountID: actor.AccountID,
			Note:                toPgText(note),
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrAlreadyRecorded
			}
			return mapDBError(err, "insert attendance record")
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "ATTENDANCE_RECORDED", "attendance_record", rec.ID, map[string]any{
			"event_id":   eventID.String(),
			"session_id": sessionID.String(),
			"member_id":  memberID.String(),
			"status":     normStatus,
		}); err != nil {
			return err
		}

		view = toRecordView(rec)
		return nil
	})
	return view, err
}

// RecordBulk records multiple attendance items (or imports REGISTERED participants from event-service), skipping existing members.
func (s *Service) RecordBulk(
	ctx context.Context,
	actor *auth.AccessClaims,
	bearerToken string,
	clubID, eventID, sessionID uuid.UUID,
	input BulkRecordInput,
) (BulkRecordResult, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return BulkRecordResult{}, ErrForbidden
	}

	if !input.ImportFromEventParticipants && len(input.Records) == 0 {
		return BulkRecordResult{}, fmt.Errorf("%w: records or import_from_event_participants is required", ErrValidation)
	}

	defaultStatus := strings.ToUpper(strings.TrimSpace(input.DefaultStatus))
	if defaultStatus == "" {
		defaultStatus = "PRESENT"
	}
	if !isValidAttendanceStatus(defaultStatus) {
		return BulkRecordResult{}, fmt.Errorf("%w: invalid default_status %q", ErrValidation, input.DefaultStatus)
	}

	items := make([]BulkRecordItem, 0, len(input.Records))
	for _, r := range input.Records {
		st := strings.ToUpper(strings.TrimSpace(r.Status))
		if st == "" {
			st = defaultStatus
		}
		if !isValidAttendanceStatus(st) {
			return BulkRecordResult{}, fmt.Errorf("%w: invalid status %q for member %s", ErrValidation, r.Status, r.MemberID)
		}
		items = append(items, BulkRecordItem{
			MemberID: r.MemberID,
			Status:   st,
			Note:     r.Note,
		})
	}

	// Verify session exists and is OPEN before calling event-service over HTTP.
	qRead := sqlc.New(s.pool)
	sessRead, err := qRead.GetAttendanceSessionByID(ctx, sqlc.GetAttendanceSessionByIDParams{
		ClubID: clubID,
		ID:     sessionID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BulkRecordResult{}, ErrNotFound
		}
		return BulkRecordResult{}, fmt.Errorf("get attendance session: %w", err)
	}
	if sessRead.EventID != eventID {
		return BulkRecordResult{}, ErrNotFound
	}
	if sessRead.Status != "OPEN" {
		return BulkRecordResult{}, ErrSessionNotOpen
	}

	if input.ImportFromEventParticipants {
		memberIDs, err := s.eventClient.ListRegisteredParticipants(ctx, clubID, eventID, bearerToken)
		if err != nil {
			return BulkRecordResult{}, err
		}
		for _, mid := range memberIDs {
			items = append(items, BulkRecordItem{
				MemberID: mid,
				Status:   defaultStatus,
			})
		}
	}

	var result BulkRecordResult
	err = s.withTx(ctx, func(q *sqlc.Queries) error {
		sess, err := q.GetAttendanceSessionByID(ctx, sqlc.GetAttendanceSessionByIDParams{
			ClubID: clubID,
			ID:     sessionID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get attendance session: %w", err)
		}
		if sess.EventID != eventID {
			return ErrNotFound
		}
		if sess.Status != "OPEN" {
			return ErrSessionNotOpen
		}

		existingRows, err := q.ListAttendanceRecordsBySession(ctx, sqlc.ListAttendanceRecordsBySessionParams{
			ClubID:    clubID,
			SessionID: sessionID,
		})
		if err != nil {
			return fmt.Errorf("list existing attendance records: %w", err)
		}
		seen := make(map[uuid.UUID]bool, len(existingRows)+len(items))
		for _, er := range existingRows {
			seen[er.MemberID] = true
		}

		created := make([]RecordView, 0, len(items))
		skippedCount := 0
		for _, item := range items {
			if seen[item.MemberID] {
				skippedCount++
				continue
			}
			rec, err := q.InsertAttendanceRecord(ctx, sqlc.InsertAttendanceRecordParams{
				ID:                  uuid.New(),
				ClubID:              clubID,
				SessionID:           sessionID,
				EventID:             eventID,
				MemberID:            item.MemberID,
				Status:              item.Status,
				RecordedByAccountID: actor.AccountID,
				Note:                toPgText(item.Note),
			})
			if err != nil {
				return mapDBError(err, "insert bulk attendance record")
			}
			seen[item.MemberID] = true
			created = append(created, toRecordView(rec))
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "ATTENDANCE_BULK_RECORDED", "attendance_session", sessionID, map[string]any{
			"event_id":      eventID.String(),
			"created_count": len(created),
			"skipped_count": skippedCount,
		}); err != nil {
			return err
		}

		result = BulkRecordResult{
			CreatedCount: len(created),
			SkippedCount: skippedCount,
			Records:      created,
		}
		return nil
	})
	return result, err
}

// CorrectRecord updates an existing attendance status (CLUB_ADMIN / BOARD_MEMBER / SUPER_ADMIN only) and appends change history.
func (s *Service) CorrectRecord(
	ctx context.Context,
	actor *auth.AccessClaims,
	clubID, recordID uuid.UUID,
	toStatus, reason string,
	note *string,
) (RecordView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return RecordView{}, ErrForbidden
	}

	normStatus := strings.ToUpper(strings.TrimSpace(toStatus))
	if !isValidAttendanceStatus(normStatus) {
		return RecordView{}, fmt.Errorf("%w: invalid attendance status %q", ErrValidation, toStatus)
	}
	cleanReason := strings.TrimSpace(reason)
	if len(cleanReason) < 2 {
		return RecordView{}, fmt.Errorf("%w: correction reason is required", ErrValidation)
	}

	var view RecordView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		cur, err := q.GetAttendanceRecordByID(ctx, sqlc.GetAttendanceRecordByIDParams{
			ClubID: clubID,
			ID:     recordID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get attendance record: %w", err)
		}

		updated, err := q.UpdateAttendanceRecordStatus(ctx, sqlc.UpdateAttendanceRecordStatusParams{
			Status:             normStatus,
			UpdatedByAccountID: pgtype.UUID{Bytes: actor.AccountID, Valid: true},
			Note:               toPgText(note),
			ClubID:             clubID,
			ID:                 recordID,
		})
		if err != nil {
			return fmt.Errorf("update attendance record status: %w", err)
		}

		if _, err := q.InsertAttendanceChangeHistory(ctx, sqlc.InsertAttendanceChangeHistoryParams{
			ID:                 uuid.New(),
			ClubID:             clubID,
			AttendanceRecordID: recordID,
			FromStatus:         pgtype.Text{String: cur.Status, Valid: true},
			ToStatus:           normStatus,
			ChangedByAccountID: actor.AccountID,
			Reason:             cleanReason,
		}); err != nil {
			return fmt.Errorf("insert attendance change history: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "ATTENDANCE_RECORD_CORRECTED", "attendance_record", recordID, map[string]any{
			"session_id":  cur.SessionID.String(),
			"member_id":   cur.MemberID.String(),
			"from_status": cur.Status,
			"to_status":   normStatus,
		}); err != nil {
			return err
		}

		view = toRecordView(updated)
		return nil
	})
	return view, err
}

// ListSessionRecords returns a session along with all attendance records and change history entries.
func (s *Service) ListSessionRecords(ctx context.Context, actor *auth.AccessClaims, clubID, eventID, sessionID uuid.UUID) (SessionAttendanceView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return SessionAttendanceView{}, ErrForbidden
	}

	q := sqlc.New(s.pool)
	sess, err := q.GetAttendanceSessionByID(ctx, sqlc.GetAttendanceSessionByIDParams{
		ClubID: clubID,
		ID:     sessionID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SessionAttendanceView{}, ErrNotFound
		}
		return SessionAttendanceView{}, fmt.Errorf("get attendance session: %w", err)
	}
	if sess.EventID != eventID {
		return SessionAttendanceView{}, ErrNotFound
	}

	recRows, err := q.ListAttendanceRecordsBySession(ctx, sqlc.ListAttendanceRecordsBySessionParams{
		ClubID:    clubID,
		SessionID: sessionID,
	})
	if err != nil {
		return SessionAttendanceView{}, fmt.Errorf("list attendance records: %w", err)
	}

	histRows, err := q.ListAttendanceChangeHistoryBySession(ctx, sqlc.ListAttendanceChangeHistoryBySessionParams{
		ClubID:    clubID,
		SessionID: sessionID,
	})
	if err != nil {
		return SessionAttendanceView{}, fmt.Errorf("list attendance change history: %w", err)
	}

	records := make([]RecordView, 0, len(recRows))
	for _, r := range recRows {
		records = append(records, toRecordView(r))
	}

	history := make([]ChangeHistoryView, 0, len(histRows))
	for _, h := range histRows {
		history = append(history, ChangeHistoryView{
			ID:                 h.ID,
			ClubID:             h.ClubID,
			AttendanceRecordID: h.AttendanceRecordID,
			FromStatus:         fromPgText(h.FromStatus),
			ToStatus:           h.ToStatus,
			Reason:             h.Reason,
			ChangedByAccountID: h.ChangedByAccountID,
			ChangedAt:          h.ChangedAt,
		})
	}

	return SessionAttendanceView{
		Session:       toSessionView(sess),
		Records:       records,
		ChangeHistory: history,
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

func isValidSessionType(t string) bool {
	switch t {
	case "MORNING", "AFTERNOON", "WORKSHOP", "OUTDOOR", "GENERAL":
		return true
	default:
		return false
	}
}

func isValidAttendanceStatus(s string) bool {
	switch s {
	case "PRESENT", "ABSENT", "EXCUSED":
		return true
	default:
		return false
	}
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

func mapDBError(err error, op string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrConflict
		case "23514":
			return ErrValidation
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}

func toSessionView(s sqlc.AttendanceSession) SessionView {
	return SessionView{
		ID:                 s.ID,
		ClubID:             s.ClubID,
		EventID:            s.EventID,
		Name:               s.Name,
		SessionType:        s.SessionType,
		StartsAt:           s.StartsAt,
		EndsAt:             s.EndsAt,
		Status:             s.Status,
		CreatedByAccountID: s.CreatedByAccountID,
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
	}
}

func toRecordView(r sqlc.AttendanceRecord) RecordView {
	return RecordView{
		ID:                  r.ID,
		ClubID:              r.ClubID,
		SessionID:           r.SessionID,
		EventID:             r.EventID,
		MemberID:            r.MemberID,
		Status:              r.Status,
		RecordedByAccountID: r.RecordedByAccountID,
		RecordedAt:          r.RecordedAt,
		UpdatedByAccountID:  fromPgUUID(r.UpdatedByAccountID),
		UpdatedAt:           fromPgTimestamptz(r.UpdatedAt),
		Note:                fromPgText(r.Note),
	}
}

func toPgText(s *string) pgtype.Text {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}

func fromPgText(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}

func fromPgUUID(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	v := uuid.UUID(id.Bytes)
	return &v
}

func fromPgTimestamptz(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	v := ts.Time
	return &v
}
