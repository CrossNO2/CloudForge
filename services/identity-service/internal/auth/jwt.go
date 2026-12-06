package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// RoleBinding represents a scoped authorization assignment carried in JWT claims and /auth/me.
type RoleBinding struct {
	AssignmentID *uuid.UUID `json:"assignment_id,omitempty"`
	RoleCode     string     `json:"role_code"`
	ClubID       *uuid.UUID `json:"club_id,omitempty"`
	DepartmentID *uuid.UUID `json:"department_id,omitempty"`
}

// AccessClaims defines the JWT claims payload issued for authenticated accounts.
type AccessClaims struct {
	AccountID uuid.UUID     `json:"account_id"`
	Email     string        `json:"email"`
	Roles     []RoleBinding `json:"roles"`
	jwt.RegisteredClaims
}

// IsSuperAdmin reports whether the caller holds an active platform-wide SUPER_ADMIN role.
func (c *AccessClaims) IsSuperAdmin() bool {
	if c == nil {
		return false
	}
	for _, r := range c.Roles {
		if r.RoleCode == "SUPER_ADMIN" && r.ClubID == nil {
			return true
		}
	}
	return false
}

// CanManageClub reports whether the caller is SUPER_ADMIN or CLUB_ADMIN for clubID.
func (c *AccessClaims) CanManageClub(clubID uuid.UUID) bool {
	if c == nil {
		return false
	}
	if c.IsSuperAdmin() {
		return true
	}
	for _, r := range c.Roles {
		if r.RoleCode == "CLUB_ADMIN" && r.ClubID != nil && *r.ClubID == clubID {
			return true
		}
	}
	return false
}

// TokenManager issues and verifies HS256 JWT access tokens.
type TokenManager struct {
	secret    []byte
	issuer    string
	accessTTL time.Duration
	now       func() time.Time
}

// NewTokenManager constructs a TokenManager after validating secret length.
func NewTokenManager(secret, issuer string, accessTTL time.Duration) (*TokenManager, error) {
	if len(secret) < 32 {
		return nil, fmt.Errorf("jwt secret must be at least 32 bytes")
	}
	if accessTTL <= 0 {
		return nil, fmt.Errorf("access TTL must be positive")
	}
	if issuer == "" {
		issuer = "clubhub-identity"
	}
	return &TokenManager{
		secret:    []byte(secret),
		issuer:    issuer,
		accessTTL: accessTTL,
		now:       time.Now,
	}, nil
}

// AccessTTLSeconds returns the configured access token lifetime in seconds.
func (tm *TokenManager) AccessTTLSeconds() int64 {
	return int64(tm.accessTTL.Seconds())
}

// IssueAccessToken signs a short-lived HS256 JWT for the given account and scoped roles.
func (tm *TokenManager) IssueAccessToken(accountID uuid.UUID, email string, roles []RoleBinding) (string, error) {
	now := tm.now().UTC()
	if roles == nil {
		roles = []RoleBinding{}
	}

	claims := AccessClaims{
		AccountID: accountID,
		Email:     email,
		Roles:     roles,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tm.issuer,
			Subject:   accountID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tm.accessTTL)),
			ID:        uuid.NewString(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(tm.secret)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}
	return signed, nil
}

// VerifyAccessToken validates signature, algorithm (HS256 only), issuer, and expiry.
func (tm *TokenManager) VerifyAccessToken(tokenString string) (*AccessClaims, error) {
	if tokenString == "" {
		return nil, ErrInvalidToken
	}

	claims := &AccessClaims{}
	parsed, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwt.Token) (any, error) {
			// Enforce exact HS256 to prevent algorithm confusion attacks.
			if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, ErrInvalidToken
			}
			return tm.secret, nil
		},
		jwt.WithIssuer(tm.issuer),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(tm.now),
	)
	if err != nil || !parsed.Valid {
		return nil, errors.Join(ErrInvalidToken, err)
	}
	if claims.AccountID == uuid.Nil {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
