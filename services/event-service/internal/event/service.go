package event

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/event-service/internal/auth"
	"github.com/CrossNO2/CloudForge/services/event-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrNotFound indicates the requested event resource or active registration does not exist in scope.
	ErrNotFound = errors.New("event resource not found")
	// ErrForbidden indicates the actor lacks role or department scope for the action.
	ErrForbidden = errors.New("forbidden")
	// ErrConflict indicates an invalid event status transition or duplicate category code.
	ErrConflict = errors.New("event resource conflict")
	// ErrValidation indicates invalid request values such as bad time range or capacity.
	ErrValidation = errors.New("validation error")
	// ErrInvalidReference indicates a referenced category or member does not exist in club scope.
	ErrInvalidReference = errors.New("invalid reference")
	// ErrCapacityExhausted indicates the event has reached its capacity or is not PUBLISHED.
	ErrCapacityExhausted = errors.New("event capacity exhausted or event not published")
	// ErrAlreadyRegistered indicates the member already holds an active REGISTERED seat for the event.
	ErrAlreadyRegistered = errors.New("member is already registered for this event")
	// ErrIdempotencyRequired indicates AddParticipant was called without an Idempotency-Key header.
	ErrIdempotencyRequired = errors.New("Idempotency-Key header is required")
	// ErrIdempotencyConflict indicates an Idempotency-Key was reused with a different request payload.
	ErrIdempotencyConflict = errors.New("idempotency key reused with different payload")
	// ErrMemberInactive indicates the referenced member is not in ACTIVE lifecycle status.
	ErrMemberInactive = errors.New("member is not active")
)

// CategoryView represents an event category in a club.
type CategoryView struct {
	ID     uuid.UUID `json:"id"`
	ClubID uuid.UUID `json:"club_id"`
	Code   string    `json:"code"`
	Name   string    `json:"name"`
}

// EventView represents an event and its real-time registration count.
type EventView struct {
	ID                 uuid.UUID  `json:"id"`
	ClubID             uuid.UUID  `json:"club_id"`
	DepartmentID       *uuid.UUID `json:"department_id,omitempty"`
	CategoryID         *uuid.UUID `json:"category_id,omitempty"`
	Title              string     `json:"title"`
	Description        *string    `json:"description,omitempty"`
	Location           *string    `json:"location,omitempty"`
	StartsAt           time.Time  `json:"starts_at"`
	EndsAt             time.Time  `json:"ends_at"`
	Capacity           int32      `json:"capacity"`
	RegisteredCount    int32      `json:"registered_count"`
	Status             string     `json:"status"`
	CreatedByAccountID uuid.UUID  `json:"created_by_account_id"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// PaginationMeta provides standard pagination metadata.
type PaginationMeta struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalItems int64 `json:"total_items"`
	TotalPages int   `json:"total_pages"`
}

// EventListPage wraps paginated events.
type EventListPage struct {
	Data       []EventView    `json:"data"`
	Pagination PaginationMeta `json:"pagination"`
}

// StatusHistoryView represents one event lifecycle transition record.
type StatusHistoryView struct {
	ID                 uuid.UUID `json:"id"`
	ClubID             uuid.UUID `json:"club_id"`
	EventID            uuid.UUID `json:"event_id"`
	FromStatus         *string   `json:"from_status,omitempty"`
	ToStatus           string    `json:"to_status"`
	ChangedByAccountID uuid.UUID `json:"changed_by_account_id"`
	Reason             *string   `json:"reason,omitempty"`
	ChangedAt          time.Time `json:"changed_at"`
}

// ParticipantView represents one member registration entry in an event.
type ParticipantView struct {
	ID               uuid.UUID  `json:"id"`
	ClubID           uuid.UUID  `json:"club_id"`
	EventID          uuid.UUID  `json:"event_id"`
	MemberID         uuid.UUID  `json:"member_id"`
	Status           string     `json:"status"`
	AddedByAccountID uuid.UUID  `json:"added_by_account_id"`
	RegisteredAt     time.Time  `json:"registered_at"`
	CancelledAt      *time.Time `json:"cancelled_at,omitempty"`
	Replayed         bool       `json:"replayed,omitempty"`
}

// CreateEventInput holds validated fields for creating an event.
type CreateEventInput struct {
	DepartmentID *uuid.UUID
	CategoryID   *uuid.UUID
	Title        string
	Description  *string
	Location     *string
	StartsAt     time.Time
	EndsAt       time.Time
	Capacity     int32
}

// ListEventsFilter holds filters and pagination for listing club events.
type ListEventsFilter struct {
	Status       *string
	CategoryID   *uuid.UUID
	DepartmentID *uuid.UUID
	Page         int
	PageSize     int
}

// Service implements event categories, lifecycle transitions, atomic participant capacity, and audit logs.
type Service struct {
	pool     *pgxpool.Pool
	verifier MemberVerifier
	logger   *slog.Logger
}

// NewService constructs an event Service.
func NewService(pool *pgxpool.Pool, verifier MemberVerifier, logger *slog.Logger) *Service {
	if verifier == nil {
		verifier = NoopMemberVerifier{}
	}
	return &Service{
		pool:     pool,
		verifier: verifier,
		logger:   logger,
	}
}

// CreateCategory creates an event category inside clubID (club-wide roles only).
func (s *Service) CreateCategory(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, code, name string) (CategoryView, error) {
	if actor == nil || !actor.HasClubWideAccess(clubID) {
		return CategoryView{}, ErrForbidden
	}

	var view CategoryView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		row, err := q.CreateEventCategory(ctx, sqlc.CreateEventCategoryParams{
			ID:     uuid.New(),
			ClubID: clubID,
			Code:   code,
			Name:   name,
		})
		if err != nil {
			return mapDBError(err, "create event category")
		}
		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "EVENT_CATEGORY_CREATED", "event_category", row.ID, map[string]any{
			"code": row.Code,
			"name": row.Name,
		}); err != nil {
			return err
		}
		view = CategoryView{
			ID:     row.ID,
			ClubID: row.ClubID,
			Code:   row.Code,
			Name:   row.Name,
		}
		return nil
	})
	return view, err
}

// ListCategories lists event categories configured for clubID.
func (s *Service) ListCategories(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID) ([]CategoryView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return nil, ErrForbidden
	}

	q := sqlc.New(s.pool)
	rows, err := q.ListEventCategories(ctx, clubID)
	if err != nil {
		return nil, fmt.Errorf("list event categories: %w", err)
	}
	out := make([]CategoryView, 0, len(rows))
	for _, r := range rows {
		out = append(out, CategoryView{ID: r.ID, ClubID: r.ClubID, Code: r.Code, Name: r.Name})
	}
	return out, nil
}

// CreateEvent creates a DRAFT event, enforcing department scope for DEPARTMENT_LEADER.
func (s *Service) CreateEvent(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, input CreateEventInput) (EventView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return EventView{}, ErrForbidden
	}

	deptID := input.DepartmentID
	if !actor.HasClubWideAccess(clubID) {
		leaderDept, ok := actor.DepartmentLeaderScope(clubID)
		if !ok {
			return EventView{}, ErrForbidden
		}
		if deptID == nil {
			deptID = leaderDept
		} else if *deptID != *leaderDept {
			return EventView{}, ErrForbidden
		}
	}

	if input.Capacity <= 0 {
		return EventView{}, fmt.Errorf("%w: capacity must be positive", ErrValidation)
	}
	if !input.EndsAt.After(input.StartsAt) {
		return EventView{}, fmt.Errorf("%w: ends_at must be after starts_at", ErrValidation)
	}

	var view EventView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		if input.CategoryID != nil {
			if _, err := q.GetEventCategoryByID(ctx, sqlc.GetEventCategoryByIDParams{
				ClubID: clubID,
				ID:     *input.CategoryID,
			}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrInvalidReference
				}
				return fmt.Errorf("get event category: %w", err)
			}
		}

		row, err := q.CreateEvent(ctx, sqlc.CreateEventParams{
			ID:                 uuid.New(),
			ClubID:             clubID,
			DepartmentID:       toPgUUID(deptID),
			CategoryID:         toPgUUID(input.CategoryID),
			Title:              input.Title,
			Description:        toPgText(input.Description),
			Location:           toPgText(input.Location),
			StartsAt:           input.StartsAt.UTC(),
			EndsAt:             input.EndsAt.UTC(),
			Capacity:           input.Capacity,
			Status:             "DRAFT",
			CreatedByAccountID: actor.AccountID,
		})
		if err != nil {
			return mapDBError(err, "create event")
		}

		if _, err := q.InsertEventStatusHistory(ctx, sqlc.InsertEventStatusHistoryParams{
			ID:                 uuid.New(),
			ClubID:             clubID,
			EventID:            row.ID,
			FromStatus:         pgtype.Text{},
			ToStatus:           "DRAFT",
			ChangedByAccountID: actor.AccountID,
			Reason:             pgtype.Text{String: "Initial event creation", Valid: true},
		}); err != nil {
			return fmt.Errorf("insert initial event status history: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "EVENT_CREATED", "event", row.ID, map[string]any{
			"title":    row.Title,
			"capacity": row.Capacity,
			"status":   row.Status,
		}); err != nil {
			return err
		}

		view = toEventView(row)
		return nil
	})
	return view, err
}

// ListEvents lists events scoped to clubID and department (when DEPARTMENT_LEADER).
func (s *Service) ListEvents(ctx context.Context, actor *auth.AccessClaims, clubID uuid.UUID, filter ListEventsFilter) (EventListPage, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return EventListPage{}, ErrForbidden
	}

	deptID := filter.DepartmentID
	if !actor.HasClubWideAccess(clubID) {
		leaderDept, ok := actor.DepartmentLeaderScope(clubID)
		if !ok {
			return EventListPage{}, ErrForbidden
		}
		if deptID != nil && *deptID != *leaderDept {
			return EventListPage{}, ErrForbidden
		}
		deptID = leaderDept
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
	offset := (page - 1) * pageSize

	var statusParam pgtype.Text
	if filter.Status != nil && strings.TrimSpace(*filter.Status) != "" {
		statusParam = pgtype.Text{String: strings.ToUpper(strings.TrimSpace(*filter.Status)), Valid: true}
	}

	q := sqlc.New(s.pool)
	total, err := q.CountEvents(ctx, sqlc.CountEventsParams{
		ClubID:       clubID,
		Status:       statusParam,
		CategoryID:   toPgUUID(filter.CategoryID),
		DepartmentID: toPgUUID(deptID),
	})
	if err != nil {
		return EventListPage{}, fmt.Errorf("count events: %w", err)
	}

	rows, err := q.ListEvents(ctx, sqlc.ListEventsParams{
		ClubID:       clubID,
		Status:       statusParam,
		CategoryID:   toPgUUID(filter.CategoryID),
		DepartmentID: toPgUUID(deptID),
		OffsetCount:  int32(offset),
		LimitCount:   int32(pageSize),
	})
	if err != nil {
		return EventListPage{}, fmt.Errorf("list events: %w", err)
	}

	items := make([]EventView, 0, len(rows))
	for _, r := range rows {
		items = append(items, toEventView(r))
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(pageSize) - 1) / int64(pageSize))
	}
	return EventListPage{
		Data: items,
		Pagination: PaginationMeta{
			Page:       page,
			PageSize:   pageSize,
			TotalItems: total,
			TotalPages: totalPages,
		},
	}, nil
}

// GetEvent fetches a single event within club/department scope.
func (s *Service) GetEvent(ctx context.Context, actor *auth.AccessClaims, clubID, eventID uuid.UUID) (EventView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return EventView{}, ErrForbidden
	}

	q := sqlc.New(s.pool)
	row, err := q.GetEventByID(ctx, sqlc.GetEventByIDParams{
		ClubID: clubID,
		ID:     eventID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EventView{}, ErrNotFound
		}
		return EventView{}, fmt.Errorf("get event: %w", err)
	}
	if !canManageEvent(actor, clubID, row.DepartmentID) {
		return EventView{}, ErrForbidden
	}
	return toEventView(row), nil
}

// PublishEvent transitions an event from DRAFT to PUBLISHED.
func (s *Service) PublishEvent(ctx context.Context, actor *auth.AccessClaims, clubID, eventID uuid.UUID, reason *string) (EventView, error) {
	return s.transitionStatus(ctx, actor, clubID, eventID, "PUBLISHED", "EVENT_PUBLISHED", reason, func(cur string) bool {
		return cur == "DRAFT"
	})
}

// CancelEvent transitions a DRAFT or PUBLISHED event to CANCELLED.
func (s *Service) CancelEvent(ctx context.Context, actor *auth.AccessClaims, clubID, eventID uuid.UUID, reason string) (EventView, error) {
	trimmed := strings.TrimSpace(reason)
	if len(trimmed) < 2 {
		return EventView{}, fmt.Errorf("%w: cancellation reason is required", ErrValidation)
	}
	return s.transitionStatus(ctx, actor, clubID, eventID, "CANCELLED", "EVENT_CANCELLED", &trimmed, func(cur string) bool {
		return cur == "DRAFT" || cur == "PUBLISHED"
	})
}

// CompleteEvent transitions a PUBLISHED event to COMPLETED.
func (s *Service) CompleteEvent(ctx context.Context, actor *auth.AccessClaims, clubID, eventID uuid.UUID, reason *string) (EventView, error) {
	return s.transitionStatus(ctx, actor, clubID, eventID, "COMPLETED", "EVENT_COMPLETED", reason, func(cur string) bool {
		return cur == "PUBLISHED"
	})
}

func (s *Service) transitionStatus(
	ctx context.Context,
	actor *auth.AccessClaims,
	clubID, eventID uuid.UUID,
	targetStatus, auditAction string,
	reason *string,
	allowedFrom func(string) bool,
) (EventView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return EventView{}, ErrForbidden
	}

	var view EventView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		cur, err := q.GetEventByID(ctx, sqlc.GetEventByIDParams{
			ClubID: clubID,
			ID:     eventID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get event: %w", err)
		}
		if !canManageEvent(actor, clubID, cur.DepartmentID) {
			return ErrForbidden
		}
		if !allowedFrom(cur.Status) {
			return fmt.Errorf("%w: cannot transition event from %s to %s", ErrConflict, cur.Status, targetStatus)
		}

		updated, err := q.UpdateEventStatus(ctx, sqlc.UpdateEventStatusParams{
			ClubID: clubID,
			ID:     eventID,
			Status: targetStatus,
		})
		if err != nil {
			return fmt.Errorf("update event status: %w", err)
		}

		if _, err := q.InsertEventStatusHistory(ctx, sqlc.InsertEventStatusHistoryParams{
			ID:                 uuid.New(),
			ClubID:             clubID,
			EventID:            eventID,
			FromStatus:         pgtype.Text{String: cur.Status, Valid: true},
			ToStatus:           targetStatus,
			ChangedByAccountID: actor.AccountID,
			Reason:             toPgText(reason),
		}); err != nil {
			return fmt.Errorf("insert event status history: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, auditAction, "event", eventID, map[string]any{
			"from_status": cur.Status,
			"to_status":   targetStatus,
		}); err != nil {
			return err
		}

		view = toEventView(updated)
		return nil
	})
	return view, err
}

// AddParticipant registers a member atomically into a PUBLISHED event using Idempotency-Key.
func (s *Service) AddParticipant(
	ctx context.Context,
	actor *auth.AccessClaims,
	bearerToken string,
	clubID, eventID, memberID uuid.UUID,
	idempotencyKey string,
) (ParticipantView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return ParticipantView{}, ErrForbidden
	}

	cleanKey := strings.TrimSpace(idempotencyKey)
	if cleanKey == "" {
		return ParticipantView{}, ErrIdempotencyRequired
	}

	qRead := sqlc.New(s.pool)
	evRead, err := qRead.GetEventByID(ctx, sqlc.GetEventByIDParams{
		ClubID: clubID,
		ID:     eventID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ParticipantView{}, ErrNotFound
		}
		return ParticipantView{}, fmt.Errorf("get event: %w", err)
	}
	if !canManageEvent(actor, clubID, evRead.DepartmentID) {
		return ParticipantView{}, ErrForbidden
	}

	scope := "event_participant_add:" + eventID.String()
	reqHash := hashParticipantRequest(clubID, eventID, memberID)

	if existingKey, found, err := s.lookupIdempotencyKey(ctx, clubID, scope, cleanKey); err != nil {
		return ParticipantView{}, err
	} else if found {
		if existingKey.RequestHash != reqHash {
			return ParticipantView{}, ErrIdempotencyConflict
		}
		return decodeReplayedParticipant(existingKey.ResponseBody)
	}

	// Verify active member with member-service OUTSIDE the DB transaction so no row locks are held over HTTP.
	if err := s.verifier.VerifyActiveMember(ctx, clubID, memberID, bearerToken); err != nil {
		return ParticipantView{}, err
	}

	var result ParticipantView
	err = s.withTx(ctx, func(q *sqlc.Queries) error {
		if existing, err := q.GetIdempotencyKey(ctx, sqlc.GetIdempotencyKeyParams{
			ClubID:         clubID,
			Scope:          scope,
			IdempotencyKey: cleanKey,
		}); err == nil {
			if existing.RequestHash != reqHash {
				return ErrIdempotencyConflict
			}
			replayed, err := decodeReplayedParticipant(existing.ResponseBody)
			if err != nil {
				return err
			}
			result = replayed
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check idempotency key: %w", err)
		}

		ev, err := q.GetEventByID(ctx, sqlc.GetEventByIDParams{
			ClubID: clubID,
			ID:     eventID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get event: %w", err)
		}
		if ev.Status != "PUBLISHED" {
			return ErrCapacityExhausted
		}

		part, err := q.InsertEventParticipant(ctx, sqlc.InsertEventParticipantParams{
			ID:               uuid.New(),
			ClubID:           clubID,
			EventID:          eventID,
			MemberID:         memberID,
			Status:           "REGISTERED",
			AddedByAccountID: actor.AccountID,
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrAlreadyRegistered
			}
			return fmt.Errorf("insert event participant: %w", err)
		}

		// Conditional atomic update guards both PUBLISHED status and registered_count < capacity under concurrency.
		if _, err := q.IncrementEventRegisteredCount(ctx, sqlc.IncrementEventRegisteredCountParams{
			ClubID: clubID,
			ID:     eventID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrCapacityExhausted
			}
			return fmt.Errorf("increment event registered count: %w", err)
		}

		view := toParticipantView(part)
		respJSON, err := json.Marshal(view)
		if err != nil {
			return fmt.Errorf("marshal participant idempotency payload: %w", err)
		}

		if _, err := q.InsertIdempotencyKey(ctx, sqlc.InsertIdempotencyKeyParams{
			ID:             uuid.New(),
			ClubID:         clubID,
			Scope:          scope,
			IdempotencyKey: cleanKey,
			RequestHash:    reqHash,
			ResponseStatus: 201,
			ResponseBody:   respJSON,
			ExpiresAt:      time.Now().UTC().Add(24 * time.Hour),
		}); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrConflict
			}
			return fmt.Errorf("insert idempotency key: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "EVENT_PARTICIPANT_ADDED", "event_participant", part.ID, map[string]any{
			"event_id":  eventID.String(),
			"member_id": memberID.String(),
		}); err != nil {
			return err
		}

		result = view
		return nil
	})
	if err != nil {
		// Handle concurrent duplicate Idempotency-Key race gracefully if the sibling committed cleanly.
		if errors.Is(err, ErrConflict) {
			if existingKey, found, lookupErr := s.lookupIdempotencyKey(ctx, clubID, scope, cleanKey); lookupErr == nil && found {
				if existingKey.RequestHash != reqHash {
					return ParticipantView{}, ErrIdempotencyConflict
				}
				return decodeReplayedParticipant(existingKey.ResponseBody)
			}
		}
		return ParticipantView{}, err
	}
	return result, nil
}

// RemoveParticipant cancels a member's active registration and decrements registered_count atomically.
func (s *Service) RemoveParticipant(ctx context.Context, actor *auth.AccessClaims, clubID, eventID, memberID uuid.UUID) (ParticipantView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return ParticipantView{}, ErrForbidden
	}

	var view ParticipantView
	err := s.withTx(ctx, func(q *sqlc.Queries) error {
		ev, err := q.GetEventByID(ctx, sqlc.GetEventByIDParams{
			ClubID: clubID,
			ID:     eventID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("get event: %w", err)
		}
		if !canManageEvent(actor, clubID, ev.DepartmentID) {
			return ErrForbidden
		}

		cancelled, err := q.CancelEventParticipant(ctx, sqlc.CancelEventParticipantParams{
			ClubID:   clubID,
			EventID:  eventID,
			MemberID: memberID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("cancel event participant: %w", err)
		}

		if _, err := q.DecrementEventRegisteredCount(ctx, sqlc.DecrementEventRegisteredCountParams{
			ClubID: clubID,
			ID:     eventID,
		}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("decrement event registered count: %w", err)
		}

		if err := insertAuditLog(ctx, q, clubID, actor.AccountID, "EVENT_PARTICIPANT_REMOVED", "event_participant", cancelled.ID, map[string]any{
			"event_id":  eventID.String(),
			"member_id": memberID.String(),
		}); err != nil {
			return err
		}

		view = toParticipantView(cancelled)
		return nil
	})
	return view, err
}

// ListParticipants lists all participant registrations for eventID within scope.
func (s *Service) ListParticipants(ctx context.Context, actor *auth.AccessClaims, clubID, eventID uuid.UUID) ([]ParticipantView, error) {
	if actor == nil || !actor.CanAccessClub(clubID) {
		return nil, ErrForbidden
	}

	q := sqlc.New(s.pool)
	ev, err := q.GetEventByID(ctx, sqlc.GetEventByIDParams{
		ClubID: clubID,
		ID:     eventID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get event: %w", err)
	}
	if !canManageEvent(actor, clubID, ev.DepartmentID) {
		return nil, ErrForbidden
	}

	rows, err := q.ListEventParticipants(ctx, sqlc.ListEventParticipantsParams{
		ClubID:  clubID,
		EventID: eventID,
	})
	if err != nil {
		return nil, fmt.Errorf("list event participants: %w", err)
	}

	out := make([]ParticipantView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toParticipantView(r))
	}
	return out, nil
}

func (s *Service) lookupIdempotencyKey(ctx context.Context, clubID uuid.UUID, scope, key string) (sqlc.IdempotencyKey, bool, error) {
	q := sqlc.New(s.pool)
	row, err := q.GetIdempotencyKey(ctx, sqlc.GetIdempotencyKeyParams{
		ClubID:         clubID,
		Scope:          scope,
		IdempotencyKey: key,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.IdempotencyKey{}, false, nil
		}
		return sqlc.IdempotencyKey{}, false, fmt.Errorf("lookup idempotency key: %w", err)
	}
	return row, true, nil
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

func canManageEvent(actor *auth.AccessClaims, clubID uuid.UUID, evDepartmentID pgtype.UUID) bool {
	if actor.HasClubWideAccess(clubID) {
		return true
	}
	leaderDept, ok := actor.DepartmentLeaderScope(clubID)
	if !ok || !evDepartmentID.Valid {
		return false
	}
	return uuid.UUID(evDepartmentID.Bytes) == *leaderDept
}

func hashParticipantRequest(clubID, eventID, memberID uuid.UUID) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%s", clubID, eventID, memberID)))
	return hex.EncodeToString(sum[:])
}

func decodeReplayedParticipant(raw []byte) (ParticipantView, error) {
	var view ParticipantView
	if err := json.Unmarshal(raw, &view); err != nil {
		return ParticipantView{}, fmt.Errorf("decode cached participant response: %w", err)
	}
	view.Replayed = true
	return view, nil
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

func toEventView(e sqlc.Event) EventView {
	return EventView{
		ID:                 e.ID,
		ClubID:             e.ClubID,
		DepartmentID:       fromPgUUID(e.DepartmentID),
		CategoryID:         fromPgUUID(e.CategoryID),
		Title:              e.Title,
		Description:        fromPgText(e.Description),
		Location:           fromPgText(e.Location),
		StartsAt:           e.StartsAt,
		EndsAt:             e.EndsAt,
		Capacity:           e.Capacity,
		RegisteredCount:    e.RegisteredCount,
		Status:             e.Status,
		CreatedByAccountID: e.CreatedByAccountID,
		CreatedAt:          e.CreatedAt,
		UpdatedAt:          e.UpdatedAt,
	}
}

func toParticipantView(p sqlc.EventParticipant) ParticipantView {
	return ParticipantView{
		ID:               p.ID,
		ClubID:           p.ClubID,
		EventID:          p.EventID,
		MemberID:         p.MemberID,
		Status:           p.Status,
		AddedByAccountID: p.AddedByAccountID,
		RegisteredAt:     p.RegisteredAt,
		CancelledAt:      fromPgTimestamptz(p.CancelledAt),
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
