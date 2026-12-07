package auth

import (
	"context"
	"encoding/json"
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
	// ErrAccountDisabled indicates the account is LOCKED or DISABLED by admin status.
	ErrAccountDisabled = errors.New("account is not active")
	// ErrAccountLocked indicates login is temporarily blocked due to repeated failed attempts.
	ErrAccountLocked = errors.New("account is temporarily locked due to failed login attempts")
	// ErrInvalidToken indicates a missing, malformed, expired, or non-existent token.
	ErrInvalidToken = errors.New("invalid or expired token")
	// ErrTokenReused indicates an already-revoked refresh token was presented again.
	ErrTokenReused = errors.New("refresh token reuse detected")
	// ErrNotFound indicates the requested account or role assignment could not be found.
	ErrNotFound = errors.New("resource not found")
	// ErrForbidden indicates the authenticated actor lacks scope or permission for the action.
	ErrForbidden = errors.New("forbidden")
	// ErrRoleNotLoginAllowed indicates the role cannot be assigned to a login account in MVP (e.g. MEMBER, APPLICANT).
	ErrRoleNotLoginAllowed = errors.New("role is not allowed for system login")
	// ErrInvalidRoleScope indicates club_id or department_id does not match the role's required scope.
	ErrInvalidRoleScope = errors.New("invalid role scope")
	// ErrRoleAlreadyAssigned indicates the same active scoped role is already granted to the account.
	ErrRoleAlreadyAssigned = errors.New("role already assigned")
)

// ServiceOptions configures security policy thresholds for auth workflows.
type ServiceOptions struct {
	MaxLoginAttempts int
	LockDuration     time.Duration
}

// LoginInput carries validated login parameters.
type LoginInput struct {
	Email     string
	Password  string
	UserAgent string
	IPAddress string
}

// ProvisionAccountInput carries admin-managed account creation and initial role binding parameters.
type ProvisionAccountInput struct {
	Email        string
	Password     string
	FullName     string
	RoleCode     string
	ClubID       *uuid.UUID
	DepartmentID *uuid.UUID
}

// ProvisionedAccountView combines the created account and its initial scoped role assignment.
type ProvisionedAccountView struct {
	Account AccountView `json:"account"`
	Role    RoleBinding `json:"role"`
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

// Service implements v3.0 admin authentication, lockout, token lifecycle, RBAC provisioning, and audit logging.
type Service struct {
	pool             *pgxpool.Pool
	queries          *sqlc.Queries
	tokens           *TokenManager
	refreshTTL       time.Duration
	maxLoginAttempts int
	lockDuration     time.Duration
	logger           *slog.Logger
	now              func() time.Time
}

// NewService constructs an auth Service with explicit dependencies and security policy defaults.
func NewService(pool *pgxpool.Pool, tokens *TokenManager, refreshTTL time.Duration, opts ServiceOptions, logger *slog.Logger) *Service {
	maxAttempts := opts.MaxLoginAttempts
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	lockDuration := opts.LockDuration
	if lockDuration <= 0 {
		lockDuration = 15 * time.Minute
	}

	return &Service{
		pool:             pool,
		queries:          sqlc.New(pool),
		tokens:           tokens,
		refreshTTL:       refreshTTL,
		maxLoginAttempts: maxAttempts,
		lockDuration:     lockDuration,
		logger:           logger,
		now:              time.Now,
	}
}

// BootstrapSuperAdmin idempotently creates the initial SUPER_ADMIN account when none exists.
func (s *Service) BootstrapSuperAdmin(ctx context.Context, email, password, fullName string) (bool, error) {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(password) == "" {
		return false, nil
	}

	hash, err := HashPassword(password)
	if err != nil {
		return false, fmt.Errorf("hash bootstrap password: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin bootstrap tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	count, err := qtx.CountSuperAdmins(ctx)
	if err != nil {
		return false, fmt.Errorf("count super admins: %w", err)
	}
	if count > 0 {
		return false, nil
	}

	role, err := qtx.GetRoleByCode(ctx, "SUPER_ADMIN")
	if err != nil {
		return false, fmt.Errorf("get SUPER_ADMIN role: %w", err)
	}

	accountID := uuid.New()
	account, err := qtx.CreateAccount(ctx, sqlc.CreateAccountParams{
		ID:           accountID,
		Email:        email,
		PasswordHash: hash,
		FullName:     strings.TrimSpace(fullName),
		Status:       "ACTIVE",
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return false, ErrEmailAlreadyExists
		}
		return false, fmt.Errorf("create bootstrap account: %w", err)
	}

	assignment, err := qtx.AssignAccountRole(ctx, sqlc.AssignAccountRoleParams{
		ID:        uuid.New(),
		AccountID: account.ID,
		RoleID:    role.ID,
	})
	if err != nil {
		return false, fmt.Errorf("assign bootstrap SUPER_ADMIN role: %w", err)
	}

	if err := s.writeAudit(ctx, qtx, nil, &account.ID, "ADMIN_ACCOUNT_CREATED", "ACCOUNT", &account.ID, map[string]any{
		"source":    "bootstrap",
		"role_code": "SUPER_ADMIN",
	}); err != nil {
		return false, err
	}
	if err := s.writeAudit(ctx, qtx, nil, &account.ID, "ROLE_GRANTED", "ACCOUNT_CLUB_ROLE", &assignment.ID, map[string]any{
		"target_account_id": account.ID.String(),
		"role_code":         "SUPER_ADMIN",
	}); err != nil {
		return false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit bootstrap tx: %w", err)
	}
	return true, nil
}

// Login verifies credentials, enforces lockout policy, records session + audit log, and issues tokens.
func (s *Service) Login(ctx context.Context, input LoginInput) (AuthResult, error) {
	now := s.now().UTC()

	account, err := s.queries.GetAccountByEmail(ctx, input.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_ = s.writeAudit(ctx, s.queries, nil, nil, "LOGIN_FAILED", "ACCOUNT", nil, map[string]any{
				"reason": "invalid_credentials",
			})
			return AuthResult{}, ErrInvalidCredentials
		}
		return AuthResult{}, fmt.Errorf("get account by email: %w", err)
	}

	if account.Status != "ACTIVE" {
		_ = s.writeAudit(ctx, s.queries, nil, &account.ID, "LOGIN_FAILED", "ACCOUNT", &account.ID, map[string]any{
			"reason": "account_disabled",
		})
		return AuthResult{}, ErrAccountDisabled
	}

	// Check temporary lockout before running expensive bcrypt comparison.
	if account.LockedUntil.Valid && account.LockedUntil.Time.After(now) {
		_ = s.writeAudit(ctx, s.queries, nil, &account.ID, "LOGIN_FAILED", "ACCOUNT", &account.ID, map[string]any{
			"reason": "account_locked",
		})
		return AuthResult{}, ErrAccountLocked
	}

	if !VerifyPassword(input.Password, account.PasswordHash) {
		updated, recErr := s.queries.RecordFailedLogin(ctx, sqlc.RecordFailedLoginParams{
			MaxAttempts: int32(s.maxLoginAttempts),
			LockUntil:   now.Add(s.lockDuration),
			ID:          account.ID,
		})
		if recErr != nil {
			return AuthResult{}, fmt.Errorf("record failed login: %w", recErr)
		}
		if updated.LockedUntil.Valid && updated.LockedUntil.Time.After(now) {
			_ = s.writeAudit(ctx, s.queries, nil, &account.ID, "ACCOUNT_LOCKED", "ACCOUNT", &account.ID, map[string]any{
				"failed_attempts": updated.FailedLoginAttempts,
				"locked_until":    updated.LockedUntil.Time.Format(time.RFC3339),
			})
			return AuthResult{}, ErrAccountLocked
		}
		_ = s.writeAudit(ctx, s.queries, nil, &account.ID, "LOGIN_FAILED", "ACCOUNT", &account.ID, map[string]any{
			"reason":          "invalid_credentials",
			"failed_attempts": updated.FailedLoginAttempts,
		})
		return AuthResult{}, ErrInvalidCredentials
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

	familyID := uuid.New()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AuthResult{}, fmt.Errorf("begin login tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	if err := qtx.ResetFailedLogin(ctx, account.ID); err != nil {
		return AuthResult{}, fmt.Errorf("reset failed login: %w", err)
	}

	if _, err := qtx.CreateAccountSession(ctx, sqlc.CreateAccountSessionParams{
		ID:            uuid.New(),
		AccountID:     account.ID,
		TokenFamilyID: familyID,
		UserAgent:     truncateString(input.UserAgent, 512),
		IpAddress:     truncateString(input.IPAddress, 128),
	}); err != nil {
		return AuthResult{}, fmt.Errorf("create account session: %w", err)
	}

	if _, err := qtx.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		ID:            uuid.New(),
		AccountID:     account.ID,
		TokenFamilyID: familyID,
		TokenHash:     refreshHash,
		ExpiresAt:     now.Add(s.refreshTTL),
	}); err != nil {
		return AuthResult{}, fmt.Errorf("store refresh token: %w", err)
	}

	if err := s.writeAudit(ctx, qtx, nil, &account.ID, "LOGIN_SUCCESS", "ACCOUNT", &account.ID, map[string]any{
		"token_family_id": familyID.String(),
	}); err != nil {
		return AuthResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return AuthResult{}, fmt.Errorf("commit login tx: %w", err)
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

// Refresh rotates a valid refresh token and revokes the entire token family and session if reuse is detected.
func (s *Service) Refresh(ctx context.Context, rawRefreshToken string) (TokenPair, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return TokenPair{}, ErrInvalidToken
	}

	now := s.now().UTC()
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
		if sessErr := qtx.RevokeAccountSessionByFamily(ctx, rt.TokenFamilyID); sessErr != nil {
			return TokenPair{}, fmt.Errorf("revoke account session: %w", sessErr)
		}
		if auditErr := s.writeAudit(ctx, qtx, nil, &rt.AccountID, "TOKEN_REUSE_DETECTED", "REFRESH_TOKEN", &rt.ID, map[string]any{
			"token_family_id": rt.TokenFamilyID.String(),
		}); auditErr != nil {
			return TokenPair{}, auditErr
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return TokenPair{}, fmt.Errorf("commit family revocation: %w", commitErr)
		}
		s.logger.WarnContext(ctx, "refresh token reuse detected; token family and session revoked",
			slog.String("account_id", rt.AccountID.String()),
			slog.String("token_family_id", rt.TokenFamilyID.String()),
		)
		return TokenPair{}, ErrTokenReused
	}

	if !rt.ExpiresAt.After(now) {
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
		ExpiresAt:     now.Add(s.refreshTTL),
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

	if err := qtx.TouchAccountSession(ctx, rt.TokenFamilyID); err != nil {
		return TokenPair{}, fmt.Errorf("touch account session: %w", err)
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

// Logout revokes the caller's presented refresh token and its corresponding session.
func (s *Service) Logout(ctx context.Context, accountID uuid.UUID, rawRefreshToken string) error {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return ErrInvalidToken
	}

	tokenHash := HashToken(rawRefreshToken)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin logout tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	rt, err := qtx.GetRefreshTokenByHashForUpdate(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidToken
		}
		return fmt.Errorf("lookup refresh token: %w", err)
	}
	if rt.AccountID != accountID || rt.RevokedAt.Valid {
		return ErrInvalidToken
	}

	affected, err := qtx.RevokeRefreshTokenByHash(ctx, sqlc.RevokeRefreshTokenByHashParams{
		TokenHash: tokenHash,
		AccountID: accountID,
	})
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	if affected == 0 {
		return ErrInvalidToken
	}

	if err := qtx.RevokeAccountSessionByFamily(ctx, rt.TokenFamilyID); err != nil {
		return fmt.Errorf("revoke account session: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit logout tx: %w", err)
	}
	return nil
}

// LogoutAll revokes all active refresh tokens and sessions across every device for accountID.
func (s *Service) LogoutAll(ctx context.Context, accountID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin logout-all tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	if err := qtx.RevokeAllRefreshTokensForAccount(ctx, accountID); err != nil {
		return fmt.Errorf("revoke all refresh tokens: %w", err)
	}
	if err := qtx.RevokeAllAccountSessions(ctx, accountID); err != nil {
		return fmt.Errorf("revoke all account sessions: %w", err)
	}
	if err := s.writeAudit(ctx, qtx, nil, &accountID, "LOGOUT_ALL", "ACCOUNT", &accountID, map[string]any{}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit logout-all tx: %w", err)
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

// ProvisionAccount creates an admin account and assigns its initial scoped role under strict RBAC rules.
func (s *Service) ProvisionAccount(ctx context.Context, actor *AccessClaims, input ProvisionAccountInput) (ProvisionedAccountView, error) {
	hash, err := HashPassword(input.Password)
	if err != nil {
		return ProvisionedAccountView{}, fmt.Errorf("hash password: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ProvisionedAccountView{}, fmt.Errorf("begin provision tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	role, err := s.authorizeRoleAssignment(ctx, qtx, actor, input.RoleCode, input.ClubID, input.DepartmentID)
	if err != nil {
		return ProvisionedAccountView{}, err
	}

	account, err := qtx.CreateAccount(ctx, sqlc.CreateAccountParams{
		ID:           uuid.New(),
		Email:        input.Email,
		PasswordHash: hash,
		FullName:     strings.TrimSpace(input.FullName),
		Status:       "ACTIVE",
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ProvisionedAccountView{}, ErrEmailAlreadyExists
		}
		return ProvisionedAccountView{}, fmt.Errorf("create account: %w", err)
	}

	assignment, err := qtx.AssignAccountRole(ctx, sqlc.AssignAccountRoleParams{
		ID:           uuid.New(),
		AccountID:    account.ID,
		RoleID:       role.ID,
		ClubID:       toPgUUID(input.ClubID),
		DepartmentID: toPgUUID(input.DepartmentID),
		GrantedBy:    pgtype.UUID{Bytes: actor.AccountID, Valid: true},
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ProvisionedAccountView{}, ErrRoleAlreadyAssigned
		}
		return ProvisionedAccountView{}, fmt.Errorf("assign initial role: %w", err)
	}

	if err := s.writeAudit(ctx, qtx, input.ClubID, &actor.AccountID, "ADMIN_ACCOUNT_CREATED", "ACCOUNT", &account.ID, map[string]any{
		"role_code": role.Code,
	}); err != nil {
		return ProvisionedAccountView{}, err
	}
	if err := s.writeAudit(ctx, qtx, input.ClubID, &actor.AccountID, "ROLE_GRANTED", "ACCOUNT_CLUB_ROLE", &assignment.ID, map[string]any{
		"target_account_id": account.ID.String(),
		"role_code":         role.Code,
	}); err != nil {
		return ProvisionedAccountView{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return ProvisionedAccountView{}, fmt.Errorf("commit provision tx: %w", err)
	}

	assignmentID := assignment.ID
	return ProvisionedAccountView{
		Account: toAccountView(account),
		Role: RoleBinding{
			AssignmentID: &assignmentID,
			RoleCode:     role.Code,
			ClubID:       input.ClubID,
			DepartmentID: input.DepartmentID,
		},
	}, nil
}

// GrantRole assigns a club- or department-scoped admin role to an existing account.
func (s *Service) GrantRole(ctx context.Context, actor *AccessClaims, targetAccountID, clubID uuid.UUID, roleCode string, departmentID *uuid.UUID) (RoleBinding, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RoleBinding{}, fmt.Errorf("begin grant role tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	role, err := s.authorizeRoleAssignment(ctx, qtx, actor, roleCode, &clubID, departmentID)
	if err != nil {
		return RoleBinding{}, err
	}

	if _, err := qtx.GetAccountByID(ctx, targetAccountID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RoleBinding{}, ErrNotFound
		}
		return RoleBinding{}, fmt.Errorf("get target account: %w", err)
	}

	assignment, err := qtx.AssignAccountRole(ctx, sqlc.AssignAccountRoleParams{
		ID:           uuid.New(),
		AccountID:    targetAccountID,
		RoleID:       role.ID,
		ClubID:       toPgUUID(&clubID),
		DepartmentID: toPgUUID(departmentID),
		GrantedBy:    pgtype.UUID{Bytes: actor.AccountID, Valid: true},
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return RoleBinding{}, ErrRoleAlreadyAssigned
		}
		return RoleBinding{}, fmt.Errorf("assign role: %w", err)
	}

	if err := s.writeAudit(ctx, qtx, &clubID, &actor.AccountID, "ROLE_GRANTED", "ACCOUNT_CLUB_ROLE", &assignment.ID, map[string]any{
		"target_account_id": targetAccountID.String(),
		"role_code":         role.Code,
	}); err != nil {
		return RoleBinding{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return RoleBinding{}, fmt.Errorf("commit grant role tx: %w", err)
	}

	assignmentID := assignment.ID
	return RoleBinding{
		AssignmentID: &assignmentID,
		RoleCode:     role.Code,
		ClubID:       &clubID,
		DepartmentID: departmentID,
	}, nil
}

// RevokeRole soft-revokes a scoped role assignment inside a club.
func (s *Service) RevokeRole(ctx context.Context, actor *AccessClaims, targetAccountID, clubID, assignmentID uuid.UUID) error {
	if !actor.CanManageClub(clubID) {
		return ErrForbidden
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin revoke role tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	affected, err := qtx.RevokeAccountRole(ctx, sqlc.RevokeAccountRoleParams{
		ID:        assignmentID,
		AccountID: targetAccountID,
		ClubID:    pgtype.UUID{Bytes: clubID, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("revoke role: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}

	if err := s.writeAudit(ctx, qtx, &clubID, &actor.AccountID, "ROLE_REVOKED", "ACCOUNT_CLUB_ROLE", &assignmentID, map[string]any{
		"target_account_id": targetAccountID.String(),
	}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit revoke role tx: %w", err)
	}
	return nil
}

func (s *Service) authorizeRoleAssignment(ctx context.Context, q *sqlc.Queries, actor *AccessClaims, roleCode string, clubID, departmentID *uuid.UUID) (sqlc.Role, error) {
	if actor == nil {
		return sqlc.Role{}, ErrForbidden
	}

	normalizedCode := strings.ToUpper(strings.TrimSpace(roleCode))
	role, err := q.GetRoleByCode(ctx, normalizedCode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Role{}, ErrRoleNotLoginAllowed
		}
		return sqlc.Role{}, fmt.Errorf("get role by code: %w", err)
	}
	if !role.IsLoginAllowed {
		return sqlc.Role{}, ErrRoleNotLoginAllowed
	}

	isSuperAdmin := actor.IsSuperAdmin()

	switch normalizedCode {
	case "SUPER_ADMIN":
		if clubID != nil || departmentID != nil {
			return sqlc.Role{}, ErrInvalidRoleScope
		}
		if !isSuperAdmin {
			return sqlc.Role{}, ErrForbidden
		}
	case "CLUB_ADMIN":
		if clubID == nil || departmentID != nil {
			return sqlc.Role{}, ErrInvalidRoleScope
		}
		if !isSuperAdmin {
			return sqlc.Role{}, ErrForbidden
		}
	case "BOARD_MEMBER":
		if clubID == nil || departmentID != nil {
			return sqlc.Role{}, ErrInvalidRoleScope
		}
		if !actor.CanManageClub(*clubID) {
			return sqlc.Role{}, ErrForbidden
		}
	case "DEPARTMENT_LEADER":
		if clubID == nil || departmentID == nil {
			return sqlc.Role{}, ErrInvalidRoleScope
		}
		if !actor.CanManageClub(*clubID) {
			return sqlc.Role{}, ErrForbidden
		}
	default:
		return sqlc.Role{}, ErrRoleNotLoginAllowed
	}

	return role, nil
}

func (s *Service) writeAudit(ctx context.Context, q *sqlc.Queries, clubID, actorID *uuid.UUID, action, entityType string, entityID *uuid.UUID, metadata map[string]any) error {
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
		ClubID:         toPgUUID(clubID),
		ActorAccountID: toPgUUID(actorID),
		Action:         action,
		EntityType:     entityType,
		EntityID:       toPgUUID(entityID),
		Metadata:       payload,
	}); err != nil {
		return fmt.Errorf("insert audit log %s: %w", action, err)
	}
	return nil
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

func toPgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
