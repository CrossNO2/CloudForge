package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/CrossNO2/CloudForge/services/identity-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrEmailAlreadyExists indicates an account already exists for the normalized email.
	ErrEmailAlreadyExists = errors.New("email already exists")
	// ErrInvalidCredentials indicates wrong email or password without leaking which one failed.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrAccountDisabled indicates the account is LOCKED or DISABLED.
	ErrAccountDisabled = errors.New("account is not active")
	// ErrInvalidToken indicates a missing, malformed, expired, or non-existent token.
	ErrInvalidToken = errors.New("invalid or expired token")
	// ErrTokenReused indicates an already-revoked refresh token was presented again.
	ErrTokenReused = errors.New("refresh token reuse detected")
	// ErrNotFound indicates the requested account could not be found.
	ErrNotFound = errors.New("resource not found")
)

// RegisterInput carries validated registration parameters.
type RegisterInput struct {
	Email    string
	Password string
	FullName string
}

// LoginInput carries validated login parameters.
type LoginInput struct {
	Email    string
	Password string
}

// AccountView is the safe public representation of an account (never includes password_hash).
type AccountView struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// TokenPair represents an issued JWT access token and opaque refresh token.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// AuthResult combines token pair and account profile for login responses.
type AuthResult struct {
	TokenPair
	Account AccountView   `json:"account"`
	Roles   []RoleBinding `json:"roles"`
}

// MeView represents the authenticated caller's account and active scoped roles.
type MeView struct {
	Account AccountView   `json:"account"`
	Roles   []RoleBinding `json:"roles"`
}

// Service implements authentication, token lifecycle, and account lookup workflows.
type Service struct {
	pool       *pgxpool.Pool
	queries    *sqlc.Queries
	tokens     *TokenManager
	refreshTTL time.Duration
	logger     *slog.Logger
	now        func() time.Time
}

// NewService constructs an auth Service with explicit dependencies.
func NewService(pool *pgxpool.Pool, tokens *TokenManager, refreshTTL time.Duration, logger *slog.Logger) *Service {
	return &Service{
		pool:       pool,
		queries:    sqlc.New(pool),
		tokens:     tokens,
		refreshTTL: refreshTTL,
		logger:     logger,
		now:        time.Now,
	}
}

// Register creates a new ACTIVE account with a hashed password.
func (s *Service) Register(ctx context.Context, input RegisterInput) (AccountView, error) {
	hash, err := HashPassword(input.Password)
	if err != nil {
		return AccountView{}, fmt.Errorf("hash password: %w", err)
	}

	account, err := s.queries.CreateAccount(ctx, sqlc.CreateAccountParams{
		ID:           uuid.New(),
		Email:        input.Email,
		PasswordHash: hash,
		FullName:     strings.TrimSpace(input.FullName),
		Status:       "ACTIVE",
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return AccountView{}, ErrEmailAlreadyExists
		}
		return AccountView{}, fmt.Errorf("create account: %w", err)
	}

	return toAccountView(account), nil
}

// Login verifies email/password and issues an access + refresh token pair.
func (s *Service) Login(ctx context.Context, input LoginInput) (AuthResult, error) {
	account, err := s.queries.GetAccountByEmail(ctx, input.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, ErrInvalidCredentials
		}
		return AuthResult{}, fmt.Errorf("get account by email: %w", err)
	}

	if !VerifyPassword(input.Password, account.PasswordHash) {
		return AuthResult{}, ErrInvalidCredentials
	}
	if account.Status != "ACTIVE" {
		return AuthResult{}, ErrAccountDisabled
	}

	roles, err := s.loadRoleBindings(ctx, s.queries, account.ID)
	if err != nil {
		return AuthResult{}, err
	}

	accessToken, err := s.tokens.IssueAccessToken(account.ID, account.Email, roles)
	if err != nil {
		return AuthResult{}, err
	}

	rawRefresh, refreshHash, err := GenerateOpaqueToken()
	if err != nil {
		return AuthResult{}, err
	}

	_, err = s.queries.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		ID:            uuid.New(),
		AccountID:     account.ID,
		TokenFamilyID: uuid.New(),
		TokenHash:     refreshHash,
		ExpiresAt:     s.now().UTC().Add(s.refreshTTL),
	})
	if err != nil {
		return AuthResult{}, fmt.Errorf("store refresh token: %w", err)
	}

	return AuthResult{
		TokenPair: TokenPair{
			AccessToken:  accessToken,
			RefreshToken: rawRefresh,
			TokenType:    "Bearer",
			ExpiresIn:    s.tokens.AccessTTLSeconds(),
		},
		Account: toAccountView(account),
		Roles:   roles,
	}, nil
}

// Refresh rotates a valid refresh token and revokes the entire token family if reuse is detected.
func (s *Service) Refresh(ctx context.Context, rawRefreshToken string) (TokenPair, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return TokenPair{}, ErrInvalidToken
	}

	tokenHash := HashToken(rawRefreshToken)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TokenPair{}, fmt.Errorf("begin refresh tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	rt, err := qtx.GetRefreshTokenByHashForUpdate(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TokenPair{}, ErrInvalidToken
		}
		return TokenPair{}, fmt.Errorf("lookup refresh token: %w", err)
	}

	if rt.RevokedAt.Valid {
		if revokeErr := qtx.RevokeRefreshTokenFamily(ctx, rt.TokenFamilyID); revokeErr != nil {
			return TokenPair{}, fmt.Errorf("revoke token family: %w", revokeErr)
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return TokenPair{}, fmt.Errorf("commit family revocation: %w", commitErr)
		}
		s.logger.WarnContext(ctx, "refresh token reuse detected; token family revoked",
			slog.String("account_id", rt.AccountID.String()),
			slog.String("token_family_id", rt.TokenFamilyID.String()),
		)
		return TokenPair{}, ErrTokenReused
	}

	if !rt.ExpiresAt.After(s.now().UTC()) {
		return TokenPair{}, ErrInvalidToken
	}

	account, err := qtx.GetAccountByID(ctx, rt.AccountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TokenPair{}, ErrInvalidToken
		}
		return TokenPair{}, fmt.Errorf("get account: %w", err)
	}
	if account.Status != "ACTIVE" {
		return TokenPair{}, ErrAccountDisabled
	}

	roles, err := s.loadRoleBindings(ctx, qtx, account.ID)
	if err != nil {
		return TokenPair{}, err
	}

	accessToken, err := s.tokens.IssueAccessToken(account.ID, account.Email, roles)
	if err != nil {
		return TokenPair{}, err
	}

	newTokenID := uuid.New()
	newRaw, newHash, err := GenerateOpaqueToken()
	if err != nil {
		return TokenPair{}, err
	}

	if _, err := qtx.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		ID:            newTokenID,
		AccountID:     account.ID,
		TokenFamilyID: rt.TokenFamilyID,
		TokenHash:     newHash,
		ExpiresAt:     s.now().UTC().Add(s.refreshTTL),
	}); err != nil {
		return TokenPair{}, fmt.Errorf("insert rotated refresh token: %w", err)
	}

	affected, err := qtx.RevokeRefreshTokenWithReplacement(ctx, sqlc.RevokeRefreshTokenWithReplacementParams{
		ID:           rt.ID,
		ReplacedByID: pgtype.UUID{Bytes: newTokenID, Valid: true},
	})
	if err != nil {
		return TokenPair{}, fmt.Errorf("revoke old refresh token: %w", err)
	}
	if affected == 0 {
		return TokenPair{}, ErrInvalidToken
	}

	if err := tx.Commit(ctx); err != nil {
		return TokenPair{}, fmt.Errorf("commit refresh rotation: %w", err)
	}

	return TokenPair{
		AccessToken:  accessToken,
		RefreshToken: newRaw,
		TokenType:    "Bearer",
		ExpiresIn:    s.tokens.AccessTTLSeconds(),
	}, nil
}

// Logout revokes the caller's presented refresh token.
func (s *Service) Logout(ctx context.Context, accountID uuid.UUID, rawRefreshToken string) error {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return ErrInvalidToken
	}

	affected, err := s.queries.RevokeRefreshTokenByHash(ctx, sqlc.RevokeRefreshTokenByHashParams{
		TokenHash: HashToken(rawRefreshToken),
		AccountID: accountID,
	})
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	if affected == 0 {
		return ErrInvalidToken
	}
	return nil
}

// GetMe returns the account profile and active club/department role bindings.
func (s *Service) GetMe(ctx context.Context, accountID uuid.UUID) (MeView, error) {
	account, err := s.queries.GetAccountByID(ctx, accountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MeView{}, ErrNotFound
		}
		return MeView{}, fmt.Errorf("get account: %w", err)
	}

	roles, err := s.loadRoleBindings(ctx, s.queries, account.ID)
	if err != nil {
		return MeView{}, err
	}

	return MeView{
		Account: toAccountView(account),
		Roles:   roles,
	}, nil
}

func (s *Service) loadRoleBindings(ctx context.Context, q *sqlc.Queries, accountID uuid.UUID) ([]RoleBinding, error) {
	rows, err := q.ListActiveAccountRoles(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("list active roles: %w", err)
	}

	bindings := make([]RoleBinding, 0, len(rows))
	for _, row := range rows {
		assignmentID := row.ID
		b := RoleBinding{
			AssignmentID: &assignmentID,
			RoleCode:     row.RoleCode,
		}
		if row.ClubID.Valid {
			id := uuid.UUID(row.ClubID.Bytes)
			b.ClubID = &id
		}
		if row.DepartmentID.Valid {
			id := uuid.UUID(row.DepartmentID.Bytes)
			b.DepartmentID = &id
		}
		bindings = append(bindings, b)
	}
	return bindings, nil
}

func toAccountView(a sqlc.Account) AccountView {
	return AccountView{
		ID:        a.ID,
		Email:     a.Email,
		FullName:  a.FullName,
		Status:    a.Status,
		CreatedAt: a.CreatedAt,
	}
}
