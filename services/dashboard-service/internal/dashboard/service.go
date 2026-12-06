package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/dashboard-service/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrForbidden indicates the actor lacks authorization for the club overview or audit log query.
var ErrForbidden = errors.New("forbidden")

// Pools bundles read-only connections to each CloudForge service database.
type Pools struct {
	Identity     *pgxpool.Pool
	Member       *pgxpool.Pool
	Organization *pgxpool.Pool
	Event        *pgxpool.Pool
	Attendance   *pgxpool.Pool
}

// MemberStats summarizes real member lifecycle and missing-from-source counts.
type MemberStats struct {
	Total             int64 `json:"total"`
	Active            int64 `json:"active"`
	Inactive          int64 `json:"inactive"`
	Alumni            int64 `json:"alumni"`
	OnLeave           int64 `json:"on_leave"`
	Suspended         int64 `json:"suspended"`
	Rejoined          int64 `json:"rejoined"`
	MissingFromSource int64 `json:"missing_from_source"`
}

// DepartmentCount summarizes members per department.
type DepartmentCount struct {
	DepartmentID   *uuid.UUID `json:"department_id,omitempty"`
	DepartmentName string     `json:"department_name"`
	MemberCount    int64      `json:"member_count"`
}

// CohortCount summarizes member distribution across university or club cohorts.
type CohortCount struct {
	Code        string `json:"code"`
	Label       string `json:"label"`
	MemberCount int64  `json:"member_count"`
}

// OrganizationStats summarizes active departments and position definitions.
type OrganizationStats struct {
	ActiveDepartments int64 `json:"active_departments"`
	PositionsCount    int64 `json:"positions_count"`
}

// EventStats summarizes events and active registrations.
type EventStats struct {
	Total                    int64 `json:"total"`
	Draft                    int64 `json:"draft"`
	Published                int64 `json:"published"`
	Completed                int64 `json:"completed"`
	Cancelled                int64 `json:"cancelled"`
	RegisteredParticipations int64 `json:"registered_participations"`
}

// AttendanceStats summarizes multi-session attendance outcomes and overall rate.
type AttendanceStats struct {
	TotalSessions  int64   `json:"total_sessions"`
	PresentCount   int64   `json:"present_count"`
	AbsentCount    int64   `json:"absent_count"`
	ExcusedCount   int64   `json:"excused_count"`
	AttendanceRate float64 `json:"attendance_rate"`
}

// OverviewResponse holds aggregated real-time PostgreSQL statistics for one club.
type OverviewResponse struct {
	ClubID              uuid.UUID         `json:"club_id"`
	ScopedDepartmentID  *uuid.UUID        `json:"scoped_department_id,omitempty"`
	GeneratedAt         time.Time         `json:"generated_at"`
	Members             MemberStats       `json:"members"`
	DepartmentBreakdown []DepartmentCount `json:"department_breakdown"`
	UniversityCohorts   []CohortCount     `json:"university_cohorts"`
	ClubCohorts         []CohortCount     `json:"club_cohorts"`
	Organization        OrganizationStats `json:"organization"`
	Events              EventStats        `json:"events"`
	Attendance          AttendanceStats   `json:"attendance"`
}

// AuditLogEntry represents one immutable audit log row tagged with its originating service DB.
type AuditLogEntry struct {
	ID             uuid.UUID       `json:"id"`
	ServiceSource  string          `json:"service_source"`
	ClubID         *uuid.UUID      `json:"club_id,omitempty"`
	ActorAccountID *uuid.UUID      `json:"actor_account_id,omitempty"`
	Action         string          `json:"action"`
	EntityType     string          `json:"entity_type"`
	EntityID       *uuid.UUID      `json:"entity_id,omitempty"`
	Metadata       json.RawMessage `json:"metadata"`
	CreatedAt      time.Time       `json:"created_at"`
}

// AuditLogFilter specifies query filters and pagination for cross-service audit logs.
type AuditLogFilter struct {
	ActorAccountID *uuid.UUID
	Action         *string
	EntityType     *string
	From           *time.Time
	To             *time.Time
	Page           int
	PageSize       int
}

// PaginationMeta provides standard pagination metadata.
type PaginationMeta struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalItems int64 `json:"total_items"`
	TotalPages int   `json:"total_pages"`
}

// AuditLogPage wraps paginated audit log entries.
type AuditLogPage struct {
	Data       []AuditLogEntry `json:"data"`
	Pagination PaginationMeta  `json:"pagination"`
}

// Service performs read-only aggregations and audit log federation across CloudForge DBs.
type Service struct {
	pools  Pools
	logger *slog.Logger
}

// NewService constructs a read-only dashboard Service.
func NewService(pools Pools, logger *slog.Logger) *Service {
	return &Service{
		pools:  pools,
		logger: logger,
	}
}

// GetOverview computes real-time PostgreSQL aggregations across member, organization, event, and attendance DBs.
func (s *Service) GetOverview(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID) (OverviewResponse, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return OverviewResponse{}, ErrForbidden
	}

	var deptScope *uuid.UUID
	if !actor.HasClubWideAccess(clubID) {
		scopedID, ok := actor.DepartmentLeaderScope(clubID)
		if !ok {
			return OverviewResponse{}, ErrForbidden
		}
		deptScope = scopedID
	}

	resp := OverviewResponse{
		ClubID:              clubID,
		ScopedDepartmentID:  deptScope,
		GeneratedAt:         time.Now().UTC(),
		DepartmentBreakdown: []DepartmentCount{},
		UniversityCohorts:   []CohortCount{},
		ClubCohorts:         []CohortCount{},
	}

	deptNames := make(map[uuid.UUID]string)
	if s.pools.Organization != nil {
		if err := s.queryOrganizationStats(ctx, clubID, &resp.Organization, deptNames); err != nil {
			return OverviewResponse{}, err
		}
	}

	if s.pools.Member != nil {
		if err := s.queryMemberStats(ctx, clubID, deptScope, deptNames, &resp); err != nil {
			return OverviewResponse{}, err
		}
	}

	var deptEventIDs []uuid.UUID
	if s.pools.Event != nil {
		var err error
		deptEventIDs, err = s.queryEventStats(ctx, clubID, deptScope, &resp.Events)
		if err != nil {
			return OverviewResponse{}, err
		}
	}

	if s.pools.Attendance != nil {
		if err := s.queryAttendanceStats(ctx, clubID, deptScope, deptEventIDs, &resp.Attendance); err != nil {
			return OverviewResponse{}, err
		}
	}

	return resp, nil
}

// ListAuditLogs federates immutable audit_logs from all 5 service databases (SUPER_ADMIN / CLUB_ADMIN only).
func (s *Service) ListAuditLogs(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, filter AuditLogFilter) (AuditLogPage, error) {
	if actor == nil || !actor.CanViewAuditLogs(clubID) {
		return AuditLogPage{}, ErrForbidden
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	actorParam := toPgUUID(filter.ActorAccountID)
	actionParam := toPgText(filter.Action)
	entityParam := toPgText(filter.EntityType)
	fromParam := toPgTimestamptz(filter.From)
	toParam := toPgTimestamptz(filter.To)

	sources := []struct {
		name string
		pool *pgxpool.Pool
	}{
		{name: "identity-service", pool: s.pools.Identity},
		{name: "member-service", pool: s.pools.Member},
		{name: "organization-service", pool: s.pools.Organization},
		{name: "event-service", pool: s.pools.Event},
		{name: "attendance-service", pool: s.pools.Attendance},
	}

	const countSQL = `
SELECT COUNT(*)::bigint
FROM audit_logs
WHERE club_id = $1
  AND ($2::uuid IS NULL OR actor_account_id = $2::uuid)
  AND ($3::text IS NULL OR action = $3::text)
  AND ($4::text IS NULL OR entity_type = $4::text)
  AND ($5::timestamptz IS NULL OR created_at >= $5::timestamptz)
  AND ($6::timestamptz IS NULL OR created_at <= $6::timestamptz)`

	const selectSQL = `
SELECT id, club_id, actor_account_id, action, entity_type, entity_id, metadata, created_at
FROM audit_logs
WHERE club_id = $1
  AND ($2::uuid IS NULL OR actor_account_id = $2::uuid)
  AND ($3::text IS NULL OR action = $3::text)
  AND ($4::text IS NULL OR entity_type = $4::text)
  AND ($5::timestamptz IS NULL OR created_at >= $5::timestamptz)
  AND ($6::timestamptz IS NULL OR created_at <= $6::timestamptz)
ORDER BY created_at DESC, id DESC
LIMIT $7`

	fetchLimit := page * pageSize
	var totalItems int64
	merged := make([]AuditLogEntry, 0)

	for _, src := range sources {
		if src.pool == nil {
			continue
		}
		var cnt int64
		if err := src.pool.QueryRow(ctx, countSQL, clubID, actorParam, actionParam, entityParam, fromParam, toParam).Scan(&cnt); err != nil {
			return AuditLogPage{}, fmt.Errorf("count audit_logs (%s): %w", src.name, err)
		}
		totalItems += cnt

		rows, err := src.pool.Query(ctx, selectSQL, clubID, actorParam, actionParam, entityParam, fromParam, toParam, fetchLimit)
		if err != nil {
			return AuditLogPage{}, fmt.Errorf("query audit_logs (%s): %w", src.name, err)
		}
		for rows.Next() {
			var (
				id      uuid.UUID
				cid     pgtype.UUID
				aid     pgtype.UUID
				action  string
				entType string
				entID   pgtype.UUID
				meta    []byte
				created time.Time
			)
			if err := rows.Scan(&id, &cid, &aid, &action, &entType, &entID, &meta, &created); err != nil {
				rows.Close()
				return AuditLogPage{}, fmt.Errorf("scan audit_logs (%s): %w", src.name, err)
			}
			merged = append(merged, AuditLogEntry{
				ID:             id,
				ServiceSource:  src.name,
				ClubID:         fromPgUUID(cid),
				ActorAccountID: fromPgUUID(aid),
				Action:         action,
				EntityType:     entType,
				EntityID:       fromPgUUID(entID),
				Metadata:       json.RawMessage(meta),
				CreatedAt:      created,
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return AuditLogPage{}, fmt.Errorf("iterate audit_logs (%s): %w", src.name, err)
		}
		rows.Close()
	}

	sort.Slice(merged, func(i, j int) bool {
		if merged[i].CreatedAt.Equal(merged[j].CreatedAt) {
			return merged[i].ID.String() > merged[j].ID.String()
		}
		return merged[i].CreatedAt.After(merged[j].CreatedAt)
	})

	offset := (page - 1) * pageSize
	paged := make([]AuditLogEntry, 0)
	if offset < len(merged) {
		end := min(len(merged), offset+pageSize)
		paged = merged[offset:end]
	}

	totalPages := 0
	if totalItems > 0 {
		totalPages = int((totalItems + int64(pageSize) - 1) / int64(pageSize))
	}

	return AuditLogPage{
		Data: paged,
		Pagination: PaginationMeta{
			Page:       page,
			PageSize:   pageSize,
			TotalItems: totalItems,
			TotalPages: totalPages,
		},
	}, nil
}

func (s *Service) queryOrganizationStats(ctx context.Context, clubID uuid.UUID, stats *OrganizationStats, deptNames map[uuid.UUID]string) error {
	if err := s.pools.Organization.QueryRow(ctx,
		`SELECT COUNT(*) FILTER (WHERE status = 'ACTIVE')::bigint FROM departments WHERE club_id = $1`, clubID,
	).Scan(&stats.ActiveDepartments); err != nil {
		return fmt.Errorf("count active departments: %w", err)
	}

	if err := s.pools.Organization.QueryRow(ctx,
		`SELECT COUNT(*)::bigint FROM positions WHERE club_id = $1`, clubID,
	).Scan(&stats.PositionsCount); err != nil {
		return fmt.Errorf("count positions: %w", err)
	}

	rows, err := s.pools.Organization.Query(ctx,
		`SELECT id, name FROM departments WHERE club_id = $1`, clubID,
	)
	if err != nil {
		return fmt.Errorf("list department names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return fmt.Errorf("scan department name: %w", err)
		}
		deptNames[id] = name
	}
	return rows.Err()
}

func (s *Service) queryMemberStats(
	ctx context.Context,
	clubID uuid.UUID,
	deptScope *uuid.UUID,
	deptNames map[uuid.UUID]string,
	resp *OverviewResponse,
) error {
	deptParam := toPgUUID(deptScope)
	err := s.pools.Member.QueryRow(ctx, `
SELECT
    COUNT(*)::bigint,
    COUNT(*) FILTER (WHERE status = 'ACTIVE')::bigint,
    COUNT(*) FILTER (WHERE status = 'INACTIVE')::bigint,
    COUNT(*) FILTER (WHERE status = 'ALUMNI')::bigint,
    COUNT(*) FILTER (WHERE status = 'ON_LEAVE')::bigint,
    COUNT(*) FILTER (WHERE status = 'SUSPENDED')::bigint,
    COUNT(*) FILTER (WHERE status = 'REJOINED')::bigint,
    COUNT(*) FILTER (WHERE missing_from_source = TRUE)::bigint
FROM members
WHERE club_id = $1
  AND ($2::uuid IS NULL OR current_department_id = $2::uuid)`,
		clubID, deptParam,
	).Scan(
		&resp.Members.Total,
		&resp.Members.Active,
		&resp.Members.Inactive,
		&resp.Members.Alumni,
		&resp.Members.OnLeave,
		&resp.Members.Suspended,
		&resp.Members.Rejoined,
		&resp.Members.MissingFromSource,
	)
	if err != nil {
		return fmt.Errorf("query member stats: %w", err)
	}

	deptRows, err := s.pools.Member.Query(ctx, `
SELECT current_department_id, COUNT(*)::bigint
FROM members
WHERE club_id = $1
  AND ($2::uuid IS NULL OR current_department_id = $2::uuid)
GROUP BY current_department_id
ORDER BY COUNT(*) DESC`,
		clubID, deptParam,
	)
	if err != nil {
		return fmt.Errorf("query member department breakdown: %w", err)
	}
	for deptRows.Next() {
		var deptID pgtype.UUID
		var cnt int64
		if err := deptRows.Scan(&deptID, &cnt); err != nil {
			deptRows.Close()
			return fmt.Errorf("scan member department breakdown: %w", err)
		}
		idPtr := fromPgUUID(deptID)
		name := "Unassigned"
		if idPtr != nil {
			if n, ok := deptNames[*idPtr]; ok {
				name = n
			} else {
				name = idPtr.String()
			}
		}
		resp.DepartmentBreakdown = append(resp.DepartmentBreakdown, DepartmentCount{
			DepartmentID:   idPtr,
			DepartmentName: name,
			MemberCount:    cnt,
		})
	}
	if err := deptRows.Err(); err != nil {
		deptRows.Close()
		return err
	}
	deptRows.Close()

	uniRows, err := s.pools.Member.Query(ctx, `
SELECT uc.code, uc.label, COUNT(m.id)::bigint
FROM university_cohorts uc
LEFT JOIN members m ON m.university_cohort_id = uc.id
  AND m.club_id = $1
  AND ($2::uuid IS NULL OR m.current_department_id = $2::uuid)
WHERE uc.club_id = $1
GROUP BY uc.id, uc.code, uc.label
ORDER BY uc.code ASC`,
		clubID, deptParam,
	)
	if err != nil {
		return fmt.Errorf("query university cohort breakdown: %w", err)
	}
	for uniRows.Next() {
		var c CohortCount
		if err := uniRows.Scan(&c.Code, &c.Label, &c.MemberCount); err != nil {
			uniRows.Close()
			return fmt.Errorf("scan university cohort breakdown: %w", err)
		}
		resp.UniversityCohorts = append(resp.UniversityCohorts, c)
	}
	if err := uniRows.Err(); err != nil {
		uniRows.Close()
		return err
	}
	uniRows.Close()

	clubRows, err := s.pools.Member.Query(ctx, `
SELECT cc.code, cc.label, COUNT(m.id)::bigint
FROM club_cohorts cc
LEFT JOIN members m ON m.club_cohort_id = cc.id
  AND m.club_id = $1
  AND ($2::uuid IS NULL OR m.current_department_id = $2::uuid)
WHERE cc.club_id = $1
GROUP BY cc.id, cc.code, cc.label
ORDER BY cc.code ASC`,
		clubID, deptParam,
	)
	if err != nil {
		return fmt.Errorf("query club cohort breakdown: %w", err)
	}
	defer clubRows.Close()
	for clubRows.Next() {
		var c CohortCount
		if err := clubRows.Scan(&c.Code, &c.Label, &c.MemberCount); err != nil {
			return fmt.Errorf("scan club cohort breakdown: %w", err)
		}
		resp.ClubCohorts = append(resp.ClubCohorts, c)
	}
	return clubRows.Err()
}

func (s *Service) queryEventStats(ctx context.Context, clubID uuid.UUID, deptScope *uuid.UUID, stats *EventStats) ([]uuid.UUID, error) {
	deptParam := toPgUUID(deptScope)
	err := s.pools.Event.QueryRow(ctx, `
SELECT
    COUNT(*)::bigint,
    COUNT(*) FILTER (WHERE status = 'DRAFT')::bigint,
    COUNT(*) FILTER (WHERE status = 'PUBLISHED')::bigint,
    COUNT(*) FILTER (WHERE status = 'COMPLETED')::bigint,
    COUNT(*) FILTER (WHERE status = 'CANCELLED')::bigint
FROM events
WHERE club_id = $1
  AND ($2::uuid IS NULL OR department_id = $2::uuid)`,
		clubID, deptParam,
	).Scan(&stats.Total, &stats.Draft, &stats.Published, &stats.Completed, &stats.Cancelled)
	if err != nil {
		return nil, fmt.Errorf("query event stats: %w", err)
	}

	if err := s.pools.Event.QueryRow(ctx, `
SELECT COUNT(*)::bigint
FROM event_participants ep
JOIN events e ON e.id = ep.event_id
WHERE ep.club_id = $1
  AND ep.status = 'REGISTERED'
  AND ($2::uuid IS NULL OR e.department_id = $2::uuid)`,
		clubID, deptParam,
	).Scan(&stats.RegisteredParticipations); err != nil {
		return nil, fmt.Errorf("query event participations count: %w", err)
	}

	if deptScope == nil {
		return nil, nil
	}

	rows, err := s.pools.Event.Query(ctx, `SELECT id FROM events WHERE club_id = $1 AND department_id = $2`, clubID, *deptScope)
	if err != nil {
		return nil, fmt.Errorf("list department event ids: %w", err)
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) queryAttendanceStats(
	ctx context.Context,
	clubID uuid.UUID,
	deptScope *uuid.UUID,
	deptEventIDs []uuid.UUID,
	stats *AttendanceStats,
) error {
	if deptScope != nil {
		if len(deptEventIDs) == 0 {
			return nil
		}
		if err := s.pools.Attendance.QueryRow(ctx,
			`SELECT COUNT(*)::bigint FROM attendance_sessions WHERE club_id = $1 AND event_id = ANY($2)`,
			clubID, deptEventIDs,
		).Scan(&stats.TotalSessions); err != nil {
			return fmt.Errorf("count department attendance sessions: %w", err)
		}

		if err := s.pools.Attendance.QueryRow(ctx, `
SELECT
    COUNT(*) FILTER (WHERE status = 'PRESENT')::bigint,
    COUNT(*) FILTER (WHERE status = 'ABSENT')::bigint,
    COUNT(*) FILTER (WHERE status = 'EXCUSED')::bigint
FROM attendance_records
WHERE club_id = $1 AND event_id = ANY($2)`,
			clubID, deptEventIDs,
		).Scan(&stats.PresentCount, &stats.AbsentCount, &stats.ExcusedCount); err != nil {
			return fmt.Errorf("count department attendance records: %w", err)
		}
	} else {
		if err := s.pools.Attendance.QueryRow(ctx,
			`SELECT COUNT(*)::bigint FROM attendance_sessions WHERE club_id = $1`, clubID,
		).Scan(&stats.TotalSessions); err != nil {
			return fmt.Errorf("count attendance sessions: %w", err)
		}

		if err := s.pools.Attendance.QueryRow(ctx, `
SELECT
    COUNT(*) FILTER (WHERE status = 'PRESENT')::bigint,
    COUNT(*) FILTER (WHERE status = 'ABSENT')::bigint,
    COUNT(*) FILTER (WHERE status = 'EXCUSED')::bigint
FROM attendance_records
WHERE club_id = $1`,
			clubID,
		).Scan(&stats.PresentCount, &stats.AbsentCount, &stats.ExcusedCount); err != nil {
			return fmt.Errorf("count attendance records: %w", err)
		}
	}

	totalRecords := stats.PresentCount + stats.AbsentCount + stats.ExcusedCount
	if totalRecords > 0 {
		stats.AttendanceRate = float64(stats.PresentCount) / float64(totalRecords)
	}
	return nil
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
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}

func toPgTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}
