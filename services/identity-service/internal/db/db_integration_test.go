package db_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/CrossNO2/CloudForge/services/identity-service/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("pool.Ping: %v", err)
	}
	return pool
}

func TestIdentityQueriesIntegration(t *testing.T) {
	pool := openTestPool(t)
	queries := sqlc.New(pool)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	t.Run("ListRoles returns all 6 seeded roles with v3 login flags", func(t *testing.T) {
		roles, err := queries.ListRoles(ctx)
		if err != nil {
			t.Fatalf("ListRoles: %v", err)
		}
		if len(roles) != 6 {
			t.Fatalf("len(roles) = %d, want 6", len(roles))
		}

		allowedByCode := make(map[string]bool, len(roles))
		for _, r := range roles {
			allowedByCode[r.Code] = r.IsLoginAllowed
		}

		for _, code := range []string{"SUPER_ADMIN", "CLUB_ADMIN", "BOARD_MEMBER", "DEPARTMENT_LEADER"} {
			if !allowedByCode[code] {
				t.Fatalf("expected role %s to have is_login_allowed = true", code)
			}
		}
		for _, code := range []string{"MEMBER", "APPLICANT"} {
			if allowedByCode[code] {
				t.Fatalf("expected role %s to have is_login_allowed = false", code)
			}
		}
	})

	t.Run("CreateAccount, GetAccountByEmail and unique lowercase email constraint", func(t *testing.T) {
		accountID := uuid.New()
		uniqueSuffix := accountID.String()[:8]
		rawEmail := "  Student." + uniqueSuffix + "@ClubHub.Edu  "
		normalizedEmail := "student." + uniqueSuffix + "@clubhub.edu"

		t.Cleanup(func() {
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cleanupCancel()
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM accounts WHERE id = $1", accountID)
		})

		created, err := queries.CreateAccount(ctx, sqlc.CreateAccountParams{
			ID:           accountID,
			Email:        rawEmail,
			PasswordHash: "hashed-secret-placeholder",
			FullName:     "ClubHub Integration User",
			Status:       "ACTIVE",
		})
		if err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}
		if created.Email != normalizedEmail {
			t.Fatalf("created.Email = %q, want %q", created.Email, normalizedEmail)
		}

		fetched, err := queries.GetAccountByEmail(ctx, "STUDENT."+uniqueSuffix+"@clubhub.edu")
		if err != nil {
			t.Fatalf("GetAccountByEmail: %v", err)
		}
		if fetched.ID != accountID {
			t.Fatalf("fetched.ID = %s, want %s", fetched.ID, accountID)
		}

		_, dupErr := queries.CreateAccount(ctx, sqlc.CreateAccountParams{
			ID:           uuid.New(),
			Email:        "STUDENT." + uniqueSuffix + "@CLUBHUB.EDU",
			PasswordHash: "another-hash",
			FullName:     "Duplicate Email User",
			Status:       "ACTIVE",
		})
		if dupErr == nil {
			t.Fatal("expected unique constraint error on duplicate case-insensitive email, got nil")
		}
		var pgErr *pgconn.PgError
		if !errors.As(dupErr, &pgErr) || pgErr.Code != "23505" {
			t.Fatalf("expected PostgreSQL unique violation 23505, got %v", dupErr)
		}
	})

	t.Run("RecordFailedLogin locks at threshold and ResetFailedLogin clears it", func(t *testing.T) {
		accountID := uuid.New()
		t.Cleanup(func() {
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cleanupCancel()
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM accounts WHERE id = $1", accountID)
		})

		_, err := queries.CreateAccount(ctx, sqlc.CreateAccountParams{
			ID:           accountID,
			Email:        "lockout." + accountID.String()[:8] + "@clubhub.edu",
			PasswordHash: "hashed-secret-placeholder",
			FullName:     "Lockout Test User",
			Status:       "ACTIVE",
		})
		if err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}

		lockUntil := time.Now().UTC().Add(15 * time.Minute)
		row1, err := queries.RecordFailedLogin(ctx, sqlc.RecordFailedLoginParams{
			MaxAttempts: 2,
			LockUntil:   lockUntil,
			ID:          accountID,
		})
		if err != nil {
			t.Fatalf("RecordFailedLogin attempt 1: %v", err)
		}
		if row1.FailedLoginAttempts != 1 || row1.LockedUntil.Valid {
			t.Fatalf("after 1 attempt: count=%d locked=%v, want count=1 locked=false", row1.FailedLoginAttempts, row1.LockedUntil.Valid)
		}

		row2, err := queries.RecordFailedLogin(ctx, sqlc.RecordFailedLoginParams{
			MaxAttempts: 2,
			LockUntil:   lockUntil,
			ID:          accountID,
		})
		if err != nil {
			t.Fatalf("RecordFailedLogin attempt 2: %v", err)
		}
		if row2.FailedLoginAttempts != 2 || !row2.LockedUntil.Valid {
			t.Fatalf("after 2 attempts: count=%d locked=%v, want count=2 locked=true", row2.FailedLoginAttempts, row2.LockedUntil.Valid)
		}

		if err := queries.ResetFailedLogin(ctx, accountID); err != nil {
			t.Fatalf("ResetFailedLogin: %v", err)
		}
		afterReset, err := queries.GetAccountByID(ctx, accountID)
		if err != nil {
			t.Fatalf("GetAccountByID: %v", err)
		}
		if afterReset.FailedLoginAttempts != 0 || afterReset.LockedUntil.Valid {
			t.Fatalf("after reset: count=%d locked=%v, want 0 and false", afterReset.FailedLoginAttempts, afterReset.LockedUntil.Valid)
		}
	})

	t.Run("CreateAccountSession, RevokeAccountSessionByFamily and InsertAuditLog", func(t *testing.T) {
		accountID := uuid.New()
		auditID := uuid.New()
		t.Cleanup(func() {
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cleanupCancel()
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM audit_logs WHERE id = $1", auditID)
			_, _ = pool.Exec(cleanupCtx, "DELETE FROM accounts WHERE id = $1", accountID)
		})

		_, err := queries.CreateAccount(ctx, sqlc.CreateAccountParams{
			ID:           accountID,
			Email:        "session." + accountID.String()[:8] + "@clubhub.edu",
			PasswordHash: "hashed-secret-placeholder",
			FullName:     "Session Audit User",
			Status:       "ACTIVE",
		})
		if err != nil {
			t.Fatalf("CreateAccount: %v", err)
		}

		familyID := uuid.New()
		session, err := queries.CreateAccountSession(ctx, sqlc.CreateAccountSessionParams{
			ID:            uuid.New(),
			AccountID:     accountID,
			TokenFamilyID: familyID,
			UserAgent:     "ClubHubTestAgent/1.0",
			IpAddress:     "127.0.0.1",
		})
		if err != nil {
			t.Fatalf("CreateAccountSession: %v", err)
		}
		if session.RevokedAt.Valid {
			t.Fatal("expected new session revoked_at to be NULL")
		}

		if err := queries.RevokeAccountSessionByFamily(ctx, familyID); err != nil {
			t.Fatalf("RevokeAccountSessionByFamily: %v", err)
		}

		var revoked bool
		if err := pool.QueryRow(ctx, "SELECT revoked_at IS NOT NULL FROM account_sessions WHERE id = $1", session.ID).Scan(&revoked); err != nil {
			t.Fatalf("check session revoked: %v", err)
		}
		if !revoked {
			t.Fatal("expected account_session to be revoked")
		}

		audit, err := queries.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
			ID:             auditID,
			ClubID:         pgtype.UUID{},
			ActorAccountID: pgtype.UUID{Bytes: accountID, Valid: true},
			Action:         "LOGIN_SUCCESS",
			EntityType:     "ACCOUNT",
			EntityID:       pgtype.UUID{Bytes: accountID, Valid: true},
			Metadata:       []byte(`{"source":"integration_test"}`),
		})
		if err != nil {
			t.Fatalf("InsertAuditLog: %v", err)
		}
		if audit.Action != "LOGIN_SUCCESS" {
			t.Fatalf("audit.Action = %q, want LOGIN_SUCCESS", audit.Action)
		}
	})
}
