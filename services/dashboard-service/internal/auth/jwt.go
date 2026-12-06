package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ErrInvalidToken indicates a missing, malformed, expired, or untrusted JWT.
var ErrInvalidToken = errors.New("invalid or expired token")

// RoleBinding mirrors the scoped authorization claims issued by identity-service.
type RoleBinding struct {
	AssignmentID *uuid.UUID `json:"assignment_id,omitempty"`
	RoleCode     string     `json:"role_code"`
	ClubID       *uuid.UUID `json:"club_id,omitempty"`
	DepartmentID *uuid.UUID `json:"department_id,omitempty"`
}

// AccessClaims defines the verified JWT payload trusted by dashboard-service.
type AccessClaims struct {
	AccountID uuid.UUID     `json:"account_id"`
	Email     string        `json:"email"`
	Roles     []RoleBinding `json:"roles"`
	jwt.RegisteredClaims
}

// Verifier validates HS256 JWT access tokens issued by identity-service.
type Verifier struct {
	secret []byte
	issuer string
	now    func() time.Time
}

// NewVerifier constructs a JWT Verifier after checking secret strength.
func NewVerifier(secret, issuer string) (*Verifier, error) {
	if len(secret) < 32 {
		return nil, fmt.Errorf("jwt secret must be at least 32 bytes")
	}
	if issuer == "" {
		issuer = "clubhub-identity"
	}
	return &Verifier{
		secret: []byte(secret),
		issuer: issuer,
		now:    time.Now,
	}, nil
}

// VerifyAccessToken validates signature, HS256 algorithm, issuer, and expiry.
func (v *Verifier) VerifyAccessToken(tokenString string) (*AccessClaims, error) {
	if tokenString == "" {
		return nil, ErrInvalidToken
	}

	claims := &AccessClaims{}
	parsed, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwt.Token) (any, error) {
			if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, ErrInvalidToken
			}
			return v.secret, nil
		},
		jwt.WithIssuer(v.issuer),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(v.now),
	)
	if err != nil || !parsed.Valid || claims.AccountID == uuid.Nil {
		return nil, errors.Join(ErrInvalidToken, err)
	}
	return claims, nil
}

// IsSuperAdmin reports whether the caller holds platform-wide SUPER_ADMIN.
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

// HasClubWideAccess reports whether the caller holds SUPER_ADMIN, CLUB_ADMIN, or BOARD_MEMBER for clubID.
func (c *AccessClaims) HasClubWideAccess(clubID uuid.UUID) bool {
	if c == nil {
		return false
	}
	if c.IsSuperAdmin() {
		return true
	}
	for _, r := range c.Roles {
		if r.ClubID != nil && *r.ClubID == clubID {
			if r.RoleCode == "CLUB_ADMIN" || r.RoleCode == "BOARD_MEMBER" {
				return true
			}
		}
	}
	return false
}

// CanViewAuditLogs enforces strict SUPER_ADMIN or CLUB_ADMIN access to cross-service audit logs.
func (c *AccessClaims) CanViewAuditLogs(clubID uuid.UUID) bool {
	if c == nil {
		return false
	}
	if c.IsSuperAdmin() {
		return true
	}
	for _, r := range c.Roles {
		if r.ClubID != nil && *r.ClubID == clubID && r.RoleCode == "CLUB_ADMIN" {
			return true
		}
	}
	return false
}

// DepartmentLeaderScope returns the caller's department_id if scoped as DEPARTMENT_LEADER for clubID.
func (c *AccessClaims) DepartmentLeaderScope(clubID uuid.UUID) (*uuid.UUID, bool) {
	if c == nil {
		return nil, false
	}
	for _, r := range c.Roles {
		if r.RoleCode == "DEPARTMENT_LEADER" && r.ClubID != nil && *r.ClubID == clubID && r.DepartmentID != nil {
			deptID := *r.DepartmentID
			return &deptID, true
		}
	}
	return nil, false
}

// CanAccessClub reports whether the caller has any active administrative role inside clubID (or SUPER_ADMIN).
func (c *AccessClaims) CanAccessClub(clubID uuid.UUID) bool {
	if c.HasClubWideAccess(clubID) {
		return true
	}
	_, ok := c.DepartmentLeaderScope(clubID)
	return ok
}
