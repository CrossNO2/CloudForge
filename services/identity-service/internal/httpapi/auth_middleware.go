package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/CrossNO2/CloudForge/services/identity-service/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const claimsContextKey contextKey = "auth_claims"

// ClaimsFromContext retrieves verified JWT claims from ctx.
func ClaimsFromContext(ctx context.Context) (*auth.AccessClaims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(*auth.AccessClaims)
	return claims, ok && claims != nil
}

// Authenticate validates the Bearer JWT and injects verified AccessClaims into request context.
func Authenticate(tokens *auth.TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := strings.TrimSpace(r.Header.Get("Authorization"))
			if header == "" {
				WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
				return
			}

			parts := strings.SplitN(header, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
				WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authorization header must use Bearer scheme.")
				return
			}

			claims, err := tokens.VerifyAccessToken(strings.TrimSpace(parts[1]))
			if err != nil {
				WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is invalid or expired.")
				return
			}

			ctx := context.WithValue(r.Context(), claimsContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequirePlatformAdmin restricts access to platform-wide SUPER_ADMIN accounts.
func RequirePlatformAdmin() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
				return
			}
			if !claims.IsSuperAdmin() {
				WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Platform administrator role is required.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireClubAdmin enforces SUPER_ADMIN or CLUB_ADMIN authorization scoped to the URL club_id parameter.
func RequireClubAdmin(clubParam string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is required.")
				return
			}

			clubID, err := uuid.Parse(chi.URLParam(r, clubParam))
			if err != nil {
				WriteError(w, r, http.StatusBadRequest, "BAD_REQUEST", "Invalid club_id path parameter.")
				return
			}

			if !claims.CanManageClub(clubID) {
				WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Insufficient permissions for target club.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
