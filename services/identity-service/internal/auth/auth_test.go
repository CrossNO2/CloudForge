package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswordHashing(t *testing.T) {
	t.Parallel()

	hash, err := HashPassword("StrongPass123!")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "StrongPass123!" {
		t.Fatal("hash must not equal plaintext password")
	}
	if !VerifyPassword("StrongPass123!", hash) {
		t.Fatal("VerifyPassword returned false for matching password")
	}
	if VerifyPassword("WrongPass123!", hash) {
		t.Fatal("VerifyPassword returned true for wrong password")
	}
	if _, err := HashPassword(""); err == nil {
		t.Fatal("expected error for empty password")
	}
}

func TestTokenManagerIssueAndVerify(t *testing.T) {
	t.Parallel()

	const secret = "0123456789abcdef0123456789abcdef"
	tm, err := NewTokenManager(secret, "clubhub-identity", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}

	accountID := uuid.New()
	clubID := uuid.New()
	roles := []RoleBinding{{RoleCode: "CLUB_ADMIN", ClubID: &clubID}}

	token, err := tm.IssueAccessToken(accountID, "admin@clubhub.edu", roles)
	if err != nil {
		t.Fatalf("IssueAccessToken: %v", err)
	}

	claims, err := tm.VerifyAccessToken(token)
	if err != nil {
		t.Fatalf("VerifyAccessToken: %v", err)
	}
	if claims.AccountID != accountID {
		t.Fatalf("claims.AccountID = %s, want %s", claims.AccountID, accountID)
	}
	if len(claims.Roles) != 1 || claims.Roles[0].RoleCode != "CLUB_ADMIN" {
		t.Fatalf("unexpected roles claims: %+v", claims.Roles)
	}

	t.Run("rejects token signed with different secret", func(t *testing.T) {
		t.Parallel()
		otherTM, err := NewTokenManager("ffffffffffffffffffffffffffffffff", "clubhub-identity", 15*time.Minute)
		if err != nil {
			t.Fatalf("NewTokenManager: %v", err)
		}
		if _, err := otherTM.VerifyAccessToken(token); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken, got %v", err)
		}
	})

	t.Run("rejects expired token", func(t *testing.T) {
		t.Parallel()
		baseTime := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
		expiredTM, err := NewTokenManager(secret, "clubhub-identity", 5*time.Minute)
		if err != nil {
			t.Fatalf("NewTokenManager: %v", err)
		}
		expiredTM.now = func() time.Time { return baseTime }
		shortToken, err := expiredTM.IssueAccessToken(accountID, "admin@clubhub.edu", nil)
		if err != nil {
			t.Fatalf("IssueAccessToken: %v", err)
		}

		expiredTM.now = func() time.Time { return baseTime.Add(10 * time.Minute) }
		if _, err := expiredTM.VerifyAccessToken(shortToken); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for expired token, got %v", err)
		}
	})
}
