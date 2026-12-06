package organization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/organization-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/organization-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrNotFound indicates the requested organization resource does not exist in scope.
	ErrNotFound = errors.New("organization resource not found")
	// ErrForbidden indicates the actor lacks role or department scope for the action.
	ErrForbidden = errors.New("forbidden")
	// ErrConflict indicates duplicate code, already-active department, or already-revoked appointment.
	ErrConflict = errors.New("organization resource conflict")
	// ErrValidation indicates an invalid scope or business rule violation on inputs.
	ErrValidation = errors.New("validation error")
	// ErrInvalidReference indicates a referenced club, department, or position does not exist.
	ErrInvalidReference = errors.New("invalid organization reference")
)

// ClubView represents a club in organization_db.
type ClubView struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// DepartmentView represents a department inside a club.
type DepartmentView struct {
	ID          uuid.UUID `json:"id"`
	ClubID      uuid.UUID `json:"club_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PositionView represents a position catalog entry scoped to CLUB or DEPARTMENT.
type PositionView struct {
	ID        uuid.UUID `json:"id"`
	ClubID    uuid.UUID `json:"club_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Scope     string    `json:"scope"`
	CreatedAt time.Time `json:"created_at"`
}

// DepartmentAssignmentView represents one chronological department membership period.
type DepartmentAssignmentView struct {
	ID                  uuid.UUID  `json:"id"`
	ClubID              uuid.UUID  `json:"club_id"`
	MemberID            uuid.UUID  `json:"member_id"`
	DepartmentID        uuid.UUID  `json:"department_id"`
	StartDate           time.Time  `json:"start_date"`
	EndDate             *time.Time `json:"end_date,omitempty"`
	AssignedByAccountID uuid.UUID  `json:"assigned_by_account_id"`
	Note                *string    `json:"note,omitempty"`
}

// PositionAppointmentView represents one leadership/executive position appointment.
type PositionAppointmentView struct {
	ID                   uuid.UUID  `json:"id"`
	ClubID               uuid.UUID  `json:"club_id"`
	MemberID             uuid.UUID  `json:"member_id"`
	PositionID           uuid.UUID  `json:"position_id"`
	Scope                string     `json:"scope"`
	DepartmentID         *uuid.UUID `json:"department_id,omitempty"`
	StartDate            time.Time  `json:"start_date"`
	EndDate              *time.Time `json:"end_date,omitempty"`
	AppointedByAccountID uuid.UUID  `json:"appointed_by_account_id"`
	Note                 *string    `json:"note,omitempty"`
}

// MemberOrganizationHistoryView bundles active department and complete org history for one member.
type MemberOrganizationHistoryView struct {
	ClubID                uuid.UUID                  `json:"club_id"`
	MemberID              uuid.UUID                  `json:"member_id"`
	CurrentDepartment     *DepartmentAssignmentView  `json:"current_department,omitempty"`
	DepartmentAssignments []DepartmentAssignmentView `json:"department_assignments"`
	PositionAppointments  []PositionAppointmentView  `json:"position_appointments"`
}

// CreateClubInput holds validated fields for creating a club.
type CreateClubInput struct {
	Code        string
	Name        string
	Description *string
}

// CreateDepartmentInput holds validated fields for creating a club department.
type CreateDepartmentInput struct {
	Code        string
	Name        string
	Description *string
}

// CreatePositionInput holds validated fields for creating a position catalog entry.
type CreatePositionInput struct {
	Code  string
	Name  string
	Scope string
}

// Service implements clubs, departments, positions, atomic assignments, appointments, and audit logging.
type Service struct {
	pool     *pgxpool.Pool
	notifier DepartmentProjectionNotifier
	logger   *slog.Logger
}

// NewService constructs an organization Service.
func NewService(pool *pgxpool.Pool, notifier DepartmentProjectionNotifier, logger *slog.Logger) *Service {
	if notifier == nil {
		notifier = NoopProjectionNotifier{}
	}
	return &Service{
		pool:     pool,
		notifier: notifier,
		logger:   logger,
	}
}

// CreateClub registers a new club (SUPER_ADMIN only).
func (s *Service) CreateClub(ctx context.Context, actor *auth.AccessClaims, input CreateClubInput) (ClubView, error) {
	if actor == nil || !actor.IsSuperAdmin() {
		return ClubView{}, ErrForbidden
	}

	var view ClubView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.CreateClub(ctx, sqlc.CreateClubParams{
			ID:          uuid.New(),
			Code:        input.Code,
			Name:        input.Name,
			Description: toPgText(input.Description),
			Status:      "ACTIVE",
		})
		if err != nil {
			return mapDBError(err, "create club")
		}

		if err := insertAuditLog(ctx, q, row.ID, actor.AccountID, "CLUB_CREATED", "club", row.ID, map[string]any{
			"code": row.Code,
			"name": row.Name,
		}); err != nil {
			return err
		}

		view = toClubView(row)
		return nil
	})
	return view, err
}

// ListClubs returns all clubs (SUPER_ADMIN only).
func (s *Service) ListClubs(ctx context.Context, actor *auth.AccessClaims) ([]ClubView, error) {
	if actor == nil || !actor.IsSuperAdmin() {
		return nil, ErrForbidden
	}

	q := sqlc.New(s.pool)
	rows, err := q.ListClubs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list clubs: %w", err)
	}

	views := make([]ClubView, 0, len(rows))
	for _, r := range rows {
		views = append(views, toClubView(r))
	}
	return views, nil
}

// CreateDepartment creates a department inside clubID (CLUB_ADMIN / BOARD_MEMBER / SUPER_ADMIN).
func (s *Service) CreateDepartment(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, input CreateDepartmentInput) (DepartmentView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return DepartmentView{}, ErrForbidden
	}

	var view DepartmentView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.GetClubByID(ctx, clubID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvalidReference
			}
			return fmt.Errorf("get club: %w", err)
		}

		row, err := q.CreateDepartment(ctx, sqlc.CreateDepartmentParams{
			ID:          uuid.New(),
			ClubID:      clubID,
			Code:        input.Code,
			Name:        input.Name,
			Description: toPgText(input.Description),
			Status:      "ACTIVE",
		})
		if err != nil {
			return mapDBError(err, "create department")
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "DEPARTMENT_CREATED", "department", row.ID, map[string]any{
			"code": row.Code,
			"name": row.Name,
		}); err != nil {
			return err
		}

		view = toDepartmentView(row)
		return nil
	})
	return view, err
}

// ListDepartments lists departments scoped to clubID.
func (s *Service) ListDepartments(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID) ([]DepartmentView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return nil, ErrForbidden
	}

	q := sqlc.New(s.pool)
	rows, err := q.ListDepartments(ctx, clubID)
	if err != nil {
		return nil, fmt.Errorf("list departments: %w", err)
	}

	views := make([]DepartmentView, 0, len(rows))
	for _, r := range rows {
		views = append(views, toDepartmentView(r))
	}
	return views, nil
}

// CreatePosition creates a position definition scoped to CLUB or DEPARTMENT inside clubID.
func (s *Service) CreatePosition(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, input CreatePositionInput) (PositionView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return PositionView{}, ErrForbidden
	}

	scope := strings.ToUpper(strings.TrimSpace(input.Scope))
	if scope != "CLUB" && scope != "DEPARTMENT" {
		return PositionView{}, fmt.Errorf("%w: invalid position scope %q", ErrValidation, input.Scope)
	}

	var view PositionView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.GetClubByID(ctx, clubID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvalidReference
			}
			return fmt.Errorf("get club: %w", err)
		}

		row, err := q.CreatePosition(ctx, sqlc.CreatePositionParams{
			ID:     uuid.New(),
			ClubID: clubID,
			Code:   input.Code,
			Name:   input.Name,
			Scope:  scope,
		})
		if err != nil {
			return mapDBError(err, "create position")
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "POSITION_CREATED", "position", row.ID, map[string]any{
			"code":  row.Code,
			"name":  row.Name,
			"scope": row.Scope,
		}); err != nil {
			return err
		}

		view = toPositionView(row)
		return nil
	})
	return view, err
}

// ListPositions lists positions configured for clubID.
func (s *Service) ListPositions(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID) ([]PositionView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return nil, ErrForbidden
	}

	q := sqlc.New(s.pool)
	rows, err := q.ListPositions(ctx, clubID)
	if err != nil {
		return nil, fmt.Errorf("list positions: %w", err)
	}

	views := make([]PositionView, 0, len(rows))
	for _, r := range rows {
		views = append(views, toPositionView(r))
	}
	return views, nil
}

// AssignOrTransferDepartment atomically assigns a member to departmentID, closing any prior active assignment.
func (s *Service) AssignOrTransferDepartment(
	ctx context.Context,
	actor *auth.AccessClaims,
	clubID, memberID, departmentID uuid.UUID,
	note *string,
) (DepartmentAssignmentView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return DepartmentAssignmentView{}, ErrForbidden
	}

	var view DepartmentAssignmentView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		dept, err := q.GetDepartmentByID(ctx, sqlc.GetDepartmentByIDParams{
			ClubID: clubID,
			ID:     departmentID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvalidReference
			}
			return fmt.Errorf("get department: %w", err)
		}
		if dept.Status != "ACTIVE" {
			return fmt.Errorf("%w: target department is archived", ErrConflict)
		}

		now := time.Now().UTC()
		auditAction := "DEPARTMENT_ASSIGNED"
		var fromDeptID *uuid.UUID

		active, err := q.GetActiveDepartmentAssignment(ctx, sqlc.GetActiveDepartmentAssignmentParams{
			ClubID:   clubID,
			MemberID: memberID,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("get active department assignment: %w", err)
		}
		if err == nil {
			if active.DepartmentID == departmentID {
				return fmt.Errorf("%w: member is already active in department %s", ErrConflict, departmentID)
			}
			if _, err := q.CloseActiveDepartmentAssignment(ctx, sqlc.CloseActiveDepartmentAssignmentParams{
				EndDate:  pgtype.Timestamptz{Time: now, Valid: true},
				Note:     toPgText(note),
				ClubID:   clubID,
				MemberID: memberID,
			}); err != nil {
				return fmt.Errorf("close active department assignment: %w", err)
			}
			prev := active.DepartmentID
			fromDeptID = &prev
			auditAction = "DEPARTMENT_TRANSFERRED"
		}

		inserted, err := q.InsertDepartmentAssignment(ctx, sqlc.InsertDepartmentAssignmentParams{
			ID:                  uuid.New(),
			ClubID:              clubID,
			MemberID:            memberID,
			DepartmentID:        departmentID,
			StartDate:           now,
			AssignedByAccountID: actor.AccountID,
			Note:                toPgText(note),
		})
		if err != nil {
			return mapDBError(err, "insert department assignment")
		}

		meta := map[string]any{
			"member_id":     memberID.String(),
			"department_id": departmentID.String(),
		}
		if fromDeptID != nil {
			meta["from_department_id"] = fromDeptID.String()
		}
		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, auditAction, "department_assignment", inserted.ID, meta); err != nil {
			return err
		}

		view = toDepartmentAssignmentView(inserted)
		return nil
	})
	if err != nil {
		return DepartmentAssignmentView{}, err
	}

	// Notify member-service read projection best-effort after source-of-truth commit.
	if err := s.notifier.NotifyDepartmentChanged(ctx, clubID, memberID, departmentID); err != nil {
		s.logger.WarnContext(ctx, "failed to sync member department read-projection",
			slog.String("club_id", clubID.String()),
			slog.String("member_id", memberID.String()),
			slog.String("department_id", departmentID.String()),
			slog.String("error", err.Error()),
		)
	}

	return view, nil
}

// AppointPosition creates a CLUB or DEPARTMENT position appointment respecting role and scope boundaries.
func (s *Service) AppointPosition(
	ctx context.Context,
	actor *auth.AccessClaims,
	clubID, memberID, positionID uuid.UUID,
	departmentID *uuid.UUID,
	note *string,
) (PositionAppointmentView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return PositionAppointmentView{}, ErrForbidden
	}

	var view PositionAppointmentView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		pos, err := q.GetPositionByID(ctx, sqlc.GetPositionByIDParams{
			ClubID: clubID,
			ID:     positionID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvalidReference
			}
			return fmt.Errorf("get position: %w", err)
		}

		switch pos.Scope {
		case "CLUB":
			if !actor.HasClubWideAccess(clubID) {
				return ErrForbidden
			}
			if departmentID != nil {
				return fmt.Errorf("%w: CLUB-scoped position must not specify department_id", ErrValidation)
			}
		case "DEPARTMENT":
			if !actor.HasClubWideAccess(clubID) {
				leaderDept, ok := actor.DepartmentLeaderScope(clubID)
				if !ok {
					return ErrForbidden
				}
				if departmentID == nil {
					return fmt.Errorf("%w: DEPARTMENT-scoped position requires department_id", ErrValidation)
				}
				if *departmentID != *leaderDept {
					return ErrForbidden
				}
			}
			if departmentID == nil {
				return fmt.Errorf("%w: DEPARTMENT-scoped position requires department_id", ErrValidation)
			}
			dept, err := q.GetDepartmentByID(ctx, sqlc.GetDepartmentByIDParams{
				ClubID: clubID,
				ID:     *departmentID,
			})
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrInvalidReference
				}
				return fmt.Errorf("get department: %w", err)
			}
			if dept.Status != "ACTIVE" {
				return fmt.Errorf("%w: target department is archived", ErrConflict)
			}
		default:
			return fmt.Errorf("%w: unsupported position scope %q", ErrValidation, pos.Scope)
		}

		inserted, err := q.InsertPositionAppointment(ctx, sqlc.InsertPositionAppointmentParams{
			ID:                   uuid.New(),
			ClubID:               clubID,
			MemberID:             memberID,
			PositionID:           positionID,
			Scope:                pos.Scope,
			DepartmentID:         toPgUUID(departmentID),
			StartDate:            time.Now().UTC(),
			AppointedByAccountID: actor.AccountID,
			Note:                 toPgText(note),
		})
		if err != nil {
			return mapDBError(err, "insert position appointment")
		}

		meta := map[string]any{
			"member_id":   memberID.String(),
			"position_id": positionID.String(),
			"scope":       pos.Scope,
		}
		if departmentID != nil {
			meta["department_id"] = departmentID.String()
		}
		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "POSITION_APPOINTED", "position_appointment", inserted.ID, meta); err != nil {
			return err
		}

		view = toPositionAppointmentView(inserted)
		return nil
	})
	return view, err
}

// RevokePositionAppointment ends an active position appointment with scope verification and audit trail.
func (s *Service) RevokePositionAppointment(
	ctx context.Context,
	actor *auth.AccessClaims,
	clubID, appointmentID uuid.UUID,
	note *string,
) (PositionAppointmentView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return PositionAppointmentView{}, ErrForbidden
	}

	var view PositionAppointmentView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		appt, err := q.GetPositionAppointmentByID(ctx, sqlc.GetPositionAppointmentByIDParams{
			ClubID: clubID,
			ID:     appointmentID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get position appointment: %w", err)
		}

		if !actor.HasClubWideAccess(clubID) {
			if appt.Scope != "DEPARTMENT" || !appt.DepartmentID.Valid {
				return ErrForbidden
			}
			leaderDept, ok := actor.DepartmentLeaderScope(clubID)
			if !ok || uuid.UUID(appt.DepartmentID.Bytes) != *leaderDept {
				return ErrForbidden
			}
		}

		if appt.EndDate.Valid {
			return fmt.Errorf("%w: position appointment is already ended", ErrConflict)
		}

		revoked, err := q.RevokePositionAppointment(ctx, sqlc.RevokePositionAppointmentParams{
			Note:   toPgText(note),
			ClubID: clubID,
			ID:     appointmentID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: position appointment is no longer active", ErrConflict)
			}
			return fmt.Errorf("revoke position appointment: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "POSITION_REVOKED", "position_appointment", revoked.ID, map[string]any{
			"member_id":   revoked.MemberID.String(),
			"position_id": revoked.PositionID.String(),
			"scope":       revoked.Scope,
		}); err != nil {
			return err
		}

		view = toPositionAppointmentView(revoked)
		return nil
	})
	return view, err
}

// GetMemberOrganizationHistory returns a member's active department and complete assignment/appointment history.
func (s *Service) GetMemberOrganizationHistory(
	ctx context.Context,
	actor *auth.AccessClaims,
	clubID, memberID uuid.UUID,
) (MemberOrganizationHistoryView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return MemberOrganizationHistoryView{}, ErrForbidden
	}

	q := sqlc.New(s.pool)
	deptRows, err := q.ListMemberDepartmentAssignments(ctx, sqlc.ListMemberDepartmentAssignmentsParams{
		ClubID:   clubID,
		MemberID: memberID,
	})
	if err != nil {
		return MemberOrganizationHistoryView{}, fmt.Errorf("list member department assignments: %w", err)
	}

	posRows, err := q.ListMemberPositionAppointments(ctx, sqlc.ListMemberPositionAppointmentsParams{
		ClubID:   clubID,
		MemberID: memberID,
	})
	if err != nil {
		return MemberOrganizationHistoryView{}, fmt.Errorf("list member position appointments: %w", err)
	}

	var currentDept *DepartmentAssignmentView
	deptViews := make([]DepartmentAssignmentView, 0, len(deptRows))
	for _, r := range deptRows {
		v := toDepartmentAssignmentView(r)
		if v.EndDate == nil && currentDept == nil {
			cp := v
			currentDept = &cp
		}
		deptViews = append(deptViews, v)
	}

	posViews := make([]PositionAppointmentView, 0, len(posRows))
	for _, r := range posRows {
		posViews = append(posViews, toPositionAppointmentView(r))
	}

	return MemberOrganizationHistoryView{
		ClubID:                clubID,
		MemberID:              memberID,
		CurrentDepartment:     currentDept,
		DepartmentAssignments: deptViews,
		PositionAppointments:  posViews,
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
		case "23503":
			return ErrInvalidReference
		case "23514":
			return ErrValidation
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}

func toClubView(c sqlc.Club) ClubView {
	return ClubView{
		ID:          c.ID,
		Code:        c.Code,
		Name:        c.Name,
		Description: fromPgText(c.Description),
		Status:      c.Status,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
}

func toDepartmentView(d sqlc.Department) DepartmentView {
	return DepartmentView{
		ID:          d.ID,
		ClubID:      d.ClubID,
		Code:        d.Code,
		Name:        d.Name,
		Description: fromPgText(d.Description),
		Status:      d.Status,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

func toPositionView(p sqlc.Position) PositionView {
	return PositionView{
		ID:        p.ID,
		ClubID:    p.ClubID,
		Code:      p.Code,
		Name:      p.Name,
		Scope:     p.Scope,
		CreatedAt: p.CreatedAt,
	}
}

func toDepartmentAssignmentView(a sqlc.MemberDepartmentAssignment) DepartmentAssignmentView {
	return DepartmentAssignmentView{
		ID:                  a.ID,
		ClubID:              a.ClubID,
		MemberID:            a.MemberID,
		DepartmentID:        a.DepartmentID,
		StartDate:           a.StartDate,
		EndDate:             fromPgTimestamptz(a.EndDate),
		AssignedByAccountID: a.AssignedByAccountID,
		Note:                fromPgText(a.Note),
	}
}

func toPositionAppointmentView(a sqlc.MemberPositionAppointment) PositionAppointmentView {
	return PositionAppointmentView{
		ID:                   a.ID,
		ClubID:               a.ClubID,
		MemberID:             a.MemberID,
		PositionID:           a.PositionID,
		Scope:                a.Scope,
		DepartmentID:         fromPgUUID(a.DepartmentID),
		StartDate:            a.StartDate,
		EndDate:              fromPgTimestamptz(a.EndDate),
		AppointedByAccountID: a.AppointedByAccountID,
		Note:                 fromPgText(a.Note),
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

func fromPgTimestamptz(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	v := ts.Time
	return &v
}
