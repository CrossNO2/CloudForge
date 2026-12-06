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

	t.Run("ListRoles returns all 6 seeded roles", func(t *testing.T) {
		roles, err := queries.ListRoles(ctx)
		if err != nil {
			t.Fatalf("ListRoles: %v", err)
		}
		if len(roles) != 6 {
			t.Fatalf("len(roles) = %d, want 6", len(roles))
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
}
