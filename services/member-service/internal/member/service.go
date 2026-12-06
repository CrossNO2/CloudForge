package member

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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
	// ErrNotFound indicates the requested member or resource does not exist within club scope.
	ErrNotFound = errors.New("resource not found")
	// ErrForbidden indicates the actor lacks club or department scope for the action.
	ErrForbidden = errors.New("forbidden")
	// ErrConflict indicates duplicate member_code, account_id, or cohort code.
	ErrConflict = errors.New("resource conflict")
	// ErrInvalidTransition indicates a disallowed lifecycle status transition.
	ErrInvalidTransition = errors.New("invalid member status transition")
	// ErrInvalidReference indicates a referenced cohort ID does not exist.
	ErrInvalidReference = errors.New("invalid cohort reference")
)

var validTransitions = map[string]map[string]bool{
	"ACTIVE": {
		"SUSPENDED": true,
		"ON_LEAVE":  true,
		"ALUMNI":    true,
		"INACTIVE":  true,
	},
	"SUSPENDED": {
		"ACTIVE":   true,
		"INACTIVE": true,
	},
	"ON_LEAVE": {
		"ACTIVE":   true,
		"INACTIVE": true,
		"ALUMNI":   true,
	},
	"INACTIVE": {
		"REJOINED": true,
		"ALUMNI":   true,
	},
	"REJOINED": {
		"ACTIVE":    true,
		"SUSPENDED": true,
		"ON_LEAVE":  true,
		"ALUMNI":    true,
		"INACTIVE":  true,
	},
	"ALUMNI": {
		"REJOINED": true,
	},
}

// CohortView represents a university or club cohort.
type CohortView struct {
	ID        uuid.UUID `json:"id"`
	ClubID    uuid.UUID `json:"club_id"`
	Code      string    `json:"code"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
}

// MemberView is the clean API representation of a club member.
type MemberView struct {
	ID                  uuid.UUID  `json:"id"`
	ClubID              uuid.UUID  `json:"club_id"`
	AccountID           *uuid.UUID `json:"account_id,omitempty"`
	MemberCode          string     `json:"member_code"`
	FullName            string     `json:"full_name"`
	DateOfBirth         *string    `json:"date_of_birth,omitempty"`
	Email               *string    `json:"email,omitempty"`
	Phone               *string    `json:"phone,omitempty"`
	Gender              *string    `json:"gender,omitempty"`
	Hometown            *string    `json:"hometown,omitempty"`
	UniversityCohortID  *uuid.UUID `json:"university_cohort_id,omitempty"`
	ClubCohortID        *uuid.UUID `json:"club_cohort_id,omitempty"`
	CurrentDepartmentID *uuid.UUID `json:"current_department_id,omitempty"`
	Status              string     `json:"status"`
	JoinedAt            *string    `json:"joined_at,omitempty"`
	MissingFromSource   bool       `json:"missing_from_source"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// StatusHistoryView represents one chronological lifecycle status change.
type StatusHistoryView struct {
	ID                 uuid.UUID `json:"id"`
	ClubID             uuid.UUID `json:"club_id"`
	MemberID           uuid.UUID `json:"member_id"`
	FromStatus         *string   `json:"from_status,omitempty"`
	ToStatus           string    `json:"to_status"`
	Reason             string    `json:"reason"`
	ChangedByAccountID uuid.UUID `json:"changed_by_account_id"`
	ChangedAt          time.Time `json:"changed_at"`
}

// PaginationMeta provides standard pagination metadata.
type PaginationMeta struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalItems int64 `json:"total_items"`
	TotalPages int   `json:"total_pages"`
}

// MemberListPage wraps paginated member results.
type MemberListPage struct {
	Data       []MemberView   `json:"data"`
	Pagination PaginationMeta `json:"pagination"`
}

// CreateMemberInput holds validated parameters for creating a member.
type CreateMemberInput struct {
	MemberCode          string
	FullName            string
	DateOfBirth         *time.Time
	Email               *string
	Phone               *string
	Gender              *string
	Hometown            *string
	UniversityCohortID  *uuid.UUID
	ClubCohortID        *uuid.UUID
	CurrentDepartmentID *uuid.UUID
	JoinedAt            *time.Time
}

// UpdateMemberInput holds partial mutable profile fields.
type UpdateMemberInput struct {
	FullName           *string
	DateOfBirth        *time.Time
	Email              *string
	Phone              *string
	Gender             *string
	Hometown           *string
	UniversityCohortID *uuid.UUID
	ClubCohortID       *uuid.UUID
	JoinedAt           *time.Time
}

// ListMembersFilter holds search, filter, and pagination parameters.
type ListMembersFilter struct {
	Query              *string
	Status             *string
	DepartmentID       *uuid.UUID
	MissingFromSource  *bool
	UniversityCohortID *uuid.UUID
	ClubCohortID       *uuid.UUID
	Page               int
	PageSize           int
}

// Service implements scoped member management, cohort management, lifecycle history, and audit logging.
type Service struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
	logger  *slog.Logger
}

// NewService constructs a member Service with explicit dependencies.
func NewService(pool *pgxpool.Pool, logger *slog.Logger) *Service {
	return &Service{
		pool:    pool,
		queries: sqlc.New(pool),
		logger:  logger,
	}
}

// CreateUniversityCohort creates a university cohort within clubID.
func (s *Service) CreateUniversityCohort(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, code, label string) (CohortView, error) {
	if !actor.HasClubWideAccess(clubID) {
		return CohortView{}, ErrForbidden
	}
	row, err := s.queries.CreateUniversityCohort(ctx, sqlc.CreateUniversityCohortParams{
		ID:     uuid.New(),
		ClubID: clubID,
		Code:   code,
		Label:  label,
	})
	if err != nil {
		return CohortView{}, mapDBError(err, "create university cohort")
	}
	return CohortView{ID: row.ID, ClubID: row.ClubID, Code: row.Code, Label: row.Label, CreatedAt: row.CreatedAt}, nil
}

// ListUniversityCohorts lists university cohorts scoped to clubID.
func (s *Service) ListUniversityCohorts(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID) ([]CohortView, error) {
	if !actor.CanAccessClub(clubID) {
		return nil, ErrForbidden
	}
	rows, err := s.queries.ListUniversityCohorts(ctx, clubID)
	if err != nil {
		return nil, fmt.Errorf("list university cohorts: %w", err)
	}
	out := make([]CohortView, 0, len(rows))
	for _, r := range rows {
		out = append(out, CohortView{ID: r.ID, ClubID: r.ClubID, Code: r.Code, Label: r.Label, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

// CreateClubCohort creates a club cohort within clubID.
func (s *Service) CreateClubCohort(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, code, label string) (CohortView, error) {
	if !actor.HasClubWideAccess(clubID) {
		return CohortView{}, ErrForbidden
	}
	row, err := s.queries.CreateClubCohort(ctx, sqlc.CreateClubCohortParams{
		ID:     uuid.New(),
		ClubID: clubID,
		Code:   code,
		Label:  label,
	})
	if err != nil {
		return CohortView{}, mapDBError(err, "create club cohort")
	}
	return CohortView{ID: row.ID, ClubID: row.ClubID, Code: row.Code, Label: row.Label, CreatedAt: row.CreatedAt}, nil
}

// ListClubCohorts lists club cohorts scoped to clubID.
func (s *Service) ListClubCohorts(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID) ([]CohortView, error) {
	if !actor.CanAccessClub(clubID) {
		return nil, ErrForbidden
	}
	rows, err := s.queries.ListClubCohorts(ctx, clubID)
	if err != nil {
		return nil, fmt.Errorf("list club cohorts: %w", err)
	}
	out := make([]CohortView, 0, len(rows))
	for _, r := range rows {
		out = append(out, CohortView{ID: r.ID, ClubID: r.ClubID, Code: r.Code, Label: r.Label, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

// CreateMember creates a new ACTIVE member, initial status history, and audit log atomically.
func (s *Service) CreateMember(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, input CreateMemberInput) (MemberView, error) {
	deptID := input.CurrentDepartmentID
	if !actor.HasClubWideAccess(clubID) {
		actorDept, ok := actor.DepartmentLeaderScope(clubID)
		if !ok {
			return MemberView{}, ErrForbidden
		}
		if deptID != nil && *deptID != *actorDept {
			return MemberView{}, ErrForbidden
		}
		deptID = actorDept
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MemberView{}, fmt.Errorf("begin create member tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	created, err := qtx.CreateMember(ctx, sqlc.CreateMemberParams{
		ID:                  uuid.New(),
		ClubID:              clubID,
		MemberCode:          input.MemberCode,
		FullName:            input.FullName,
		DateOfBirth:         toPgDate(input.DateOfBirth),
		Email:               toPgText(input.Email),
		Phone:               toPgText(input.Phone),
		Gender:              toPgText(input.Gender),
		Hometown:            toPgText(input.Hometown),
		UniversityCohortID:  toPgUUID(input.UniversityCohortID),
		ClubCohortID:        toPgUUID(input.ClubCohortID),
		CurrentDepartmentID: toPgUUID(deptID),
		Status:              "ACTIVE",
		JoinedAt:            toPgDate(input.JoinedAt),
	})
	if err != nil {
		return MemberView{}, mapDBError(err, "create member")
	}

	if _, err := qtx.InsertMemberStatusHistory(ctx, sqlc.InsertMemberStatusHistoryParams{
		ID:                 uuid.New(),
		ClubID:             clubID,
		MemberID:           created.ID,
		FromStatus:         pgtype.Text{},
		ToStatus:           "ACTIVE",
		Reason:             "Member created",
		ChangedByAccountID: actor.AccountID,
	}); err != nil {
		return MemberView{}, fmt.Errorf("insert initial status history: %w", err)
	}

	if err := s.writeAudit(ctx, qtx, clubID, actor.AccountID, "MEMBER_CREATED", "MEMBER", created.ID, map[string]any{
		"member_code": created.MemberCode,
	}); err != nil {
		return MemberView{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return MemberView{}, fmt.Errorf("commit create member tx: %w", err)
	}

	return toMemberView(created), nil
}

// GetMember returns a single member if the actor's club and department scope permits it.
func (s *Service) GetMember(ctx context.Context, actor *auth.AccessClaims, clubID, memberID uuid.UUID) (MemberView, error) {
	m, err := s.queries.GetMemberByID(ctx, sqlc.GetMemberByIDParams{ClubID: clubID, ID: memberID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MemberView{}, ErrNotFound
		}
		return MemberView{}, fmt.Errorf("get member: %w", err)
	}
	if err := checkMemberAccess(actor, clubID, m.CurrentDepartmentID); err != nil {
		return MemberView{}, err
	}
	return toMemberView(m), nil
}

// UpdateMember updates mutable profile fields within authorized club/department scope and writes an audit log.
func (s *Service) UpdateMember(ctx context.Context, actor *auth.AccessClaims, clubID, memberID uuid.UUID, input UpdateMemberInput) (MemberView, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MemberView{}, fmt.Errorf("begin update member tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	existing, err := qtx.GetMemberByID(ctx, sqlc.GetMemberByIDParams{ClubID: clubID, ID: memberID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MemberView{}, ErrNotFound
		}
		return MemberView{}, fmt.Errorf("lookup member: %w", err)
	}
	if err := checkMemberAccess(actor, clubID, existing.CurrentDepartmentID); err != nil {
		return MemberView{}, err
	}

	updated, err := qtx.UpdateMemberProfile(ctx, sqlc.UpdateMemberProfileParams{
		FullName:           toPgText(input.FullName),
		DateOfBirth:        toPgDate(input.DateOfBirth),
		Email:              toPgText(input.Email),
		Phone:              toPgText(input.Phone),
		Gender:             toPgText(input.Gender),
		Hometown:           toPgText(input.Hometown),
		UniversityCohortID: toPgUUID(input.UniversityCohortID),
		ClubCohortID:       toPgUUID(input.ClubCohortID),
		JoinedAt:           toPgDate(input.JoinedAt),
		ClubID:             clubID,
		ID:                 memberID,
	})
	if err != nil {
		return MemberView{}, mapDBError(err, "update member")
	}

	if err := s.writeAudit(ctx, qtx, clubID, actor.AccountID, "MEMBER_UPDATED", "MEMBER", updated.ID, map[string]any{
		"member_code": updated.MemberCode,
	}); err != nil {
		return MemberView{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return MemberView{}, fmt.Errorf("commit update member tx: %w", err)
	}
	return toMemberView(updated), nil
}

// ListMembers searches and filters members within clubID, enforcing department scope for DEPARTMENT_LEADER.
func (s *Service) ListMembers(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, filter ListMembersFilter) (MemberListPage, error) {
	deptID := filter.DepartmentID
	if !actor.HasClubWideAccess(clubID) {
		actorDept, ok := actor.DepartmentLeaderScope(clubID)
		if !ok {
			return MemberListPage{}, ErrForbidden
		}
		// Backend enforces department leader scope regardless of client query parameters.
		deptID = actorDept
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize

	var missing pgtype.Bool
	if filter.MissingFromSource != nil {
		missing = pgtype.Bool{Bool: *filter.MissingFromSource, Valid: true}
	}

	var statusText pgtype.Text
	if filter.Status != nil && strings.TrimSpace(*filter.Status) != "" {
		statusText = pgtype.Text{String: strings.ToUpper(strings.TrimSpace(*filter.Status)), Valid: true}
	}

	var queryText pgtype.Text
	if filter.Query != nil && strings.TrimSpace(*filter.Query) != "" {
		queryText = pgtype.Text{String: strings.TrimSpace(*filter.Query), Valid: true}
	}

	total, err := s.queries.CountMembers(ctx, sqlc.CountMembersParams{
		ClubID:             clubID,
		Status:             statusText,
		DepartmentID:       toPgUUID(deptID),
		MissingFromSource:  missing,
		UniversityCohortID: toPgUUID(filter.UniversityCohortID),
		ClubCohortID:       toPgUUID(filter.ClubCohortID),
		QueryText:          queryText,
	})
	if err != nil {
		return MemberListPage{}, fmt.Errorf("count members: %w", err)
	}

	rows, err := s.queries.ListMembers(ctx, sqlc.ListMembersParams{
		ClubID:             clubID,
		Status:             statusText,
		DepartmentID:       toPgUUID(deptID),
		MissingFromSource:  missing,
		UniversityCohortID: toPgUUID(filter.UniversityCohortID),
		ClubCohortID:       toPgUUID(filter.ClubCohortID),
		QueryText:          queryText,
		PageOffset:         int32(offset),
		PageLimit:          int32(pageSize),
	})
	if err != nil {
		return MemberListPage{}, fmt.Errorf("list members: %w", err)
	}

	views := make([]MemberView, 0, len(rows))
	for _, r := range rows {
		views = append(views, toMemberView(r))
	}

	totalPages := int((total + int64(pageSize) - 1) / int64(pageSize))
	return MemberListPage{
		Data: views,
		Pagination: PaginationMeta{
			Page:       page,
			PageSize:   pageSize,
			TotalItems: total,
			TotalPages: totalPages,
		},
	}, nil
}

// TransitionStatus changes a member's lifecycle status, appends history, and writes an audit log atomically.
func (s *Service) TransitionStatus(ctx context.Context, actor *auth.AccessClaims, clubID, memberID uuid.UUID, toStatus, reason string) (MemberView, error) {
	if !actor.HasClubWideAccess(clubID) {
		return MemberView{}, ErrForbidden
	}

	normalizedTo := strings.ToUpper(strings.TrimSpace(toStatus))

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MemberView{}, fmt.Errorf("begin transition tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	existing, err := qtx.GetMemberByID(ctx, sqlc.GetMemberByIDParams{ClubID: clubID, ID: memberID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MemberView{}, ErrNotFound
		}
		return MemberView{}, fmt.Errorf("get member for transition: %w", err)
	}

	if existing.Status == normalizedTo || !validTransitions[existing.Status][normalizedTo] {
		return MemberView{}, ErrInvalidTransition
	}

	updated, err := qtx.UpdateMemberStatus(ctx, sqlc.UpdateMemberStatusParams{
		ClubID: clubID,
		ID:     memberID,
		Status: normalizedTo,
	})
	if err != nil {
		return MemberView{}, fmt.Errorf("update member status: %w", err)
	}

	if _, err := qtx.InsertMemberStatusHistory(ctx, sqlc.InsertMemberStatusHistoryParams{
		ID:                 uuid.New(),
		ClubID:             clubID,
		MemberID:           memberID,
		FromStatus:         pgtype.Text{String: existing.Status, Valid: true},
		ToStatus:           normalizedTo,
		Reason:             strings.TrimSpace(reason),
		ChangedByAccountID: actor.AccountID,
	}); err != nil {
		return MemberView{}, fmt.Errorf("insert status history: %w", err)
	}

	if err := s.writeAudit(ctx, qtx, clubID, actor.AccountID, "MEMBER_STATUS_CHANGED", "MEMBER", memberID, map[string]any{
		"from_status": existing.Status,
		"to_status":   normalizedTo,
	}); err != nil {
		return MemberView{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return MemberView{}, fmt.Errorf("commit status transition tx: %w", err)
	}
	return toMemberView(updated), nil
}

// ListStatusHistory returns chronological lifecycle status changes for a member within authorized scope.
func (s *Service) ListStatusHistory(ctx context.Context, actor *auth.AccessClaims, clubID, memberID uuid.UUID) ([]StatusHistoryView, error) {
	if _, err := s.GetMember(ctx, actor, clubID, memberID); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListMemberStatusHistory(ctx, sqlc.ListMemberStatusHistoryParams{
		ClubID:   clubID,
		MemberID: memberID,
	})
	if err != nil {
		return nil, fmt.Errorf("list status history: %w", err)
	}
	out := make([]StatusHistoryView, 0, len(rows))
	for _, r := range rows {
		var from *string
		if r.FromStatus.Valid {
			v := r.FromStatus.String
			from = &v
		}
		out = append(out, StatusHistoryView{
			ID:                 r.ID,
			ClubID:             r.ClubID,
			MemberID:           r.MemberID,
			FromStatus:         from,
			ToStatus:           r.ToStatus,
			Reason:             r.Reason,
			ChangedByAccountID: r.ChangedByAccountID,
			ChangedAt:          r.ChangedAt,
		})
	}
	return out, nil
}

func checkMemberAccess(actor *auth.AccessClaims, clubID uuid.UUID, memberDept pgtype.UUID) error {
	if actor.HasClubWideAccess(clubID) {
		return nil
	}
	actorDept, ok := actor.DepartmentLeaderScope(clubID)
	if !ok {
		return ErrForbidden
	}
	if !memberDept.Valid || uuid.UUID(memberDept.Bytes) != *actorDept {
		return ErrForbidden
	}
	return nil
}

func (s *Service) writeAudit(ctx context.Context, q *sqlc.Queries, clubID, actorID uuid.UUID, action, entityType string, entityID uuid.UUID, metadata map[string]any) error {
	payload := []byte("{}")
	if metadata != nil {
		encoded, err := json.Marshal(metadata)
		if err != nil {
			return fmt.Errorf("marshal audit metadata: %w", err)
		}
		payload = encoded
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
		case "23503":
			return ErrInvalidReference
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}

func toMemberView(m sqlc.Member) MemberView {
	return MemberView{
		ID:                  m.ID,
		ClubID:              m.ClubID,
		AccountID:           fromPgUUID(m.AccountID),
		MemberCode:          m.MemberCode,
		FullName:            m.FullName,
		DateOfBirth:         fromPgDate(m.DateOfBirth),
		Email:               fromPgText(m.Email),
		Phone:               fromPgText(m.Phone),
		Gender:              fromPgText(m.Gender),
		Hometown:            fromPgText(m.Hometown),
		UniversityCohortID:  fromPgUUID(m.UniversityCohortID),
		ClubCohortID:        fromPgUUID(m.ClubCohortID),
		CurrentDepartmentID: fromPgUUID(m.CurrentDepartmentID),
		Status:              m.Status,
		JoinedAt:            fromPgDate(m.JoinedAt),
		MissingFromSource:   m.MissingFromSource,
		CreatedAt:           m.CreatedAt,
		UpdatedAt:           m.UpdatedAt,
	}
}

func toPgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func fromPgUUID(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	v := uuid.UUID(id.Bytes)
	return &v
}

func toPgText(s *string) pgtype.Text {
	if s == nil {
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

func toPgDate(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

func fromPgDate(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := d.Time.Format("2006-01-02")
	return &s
}
