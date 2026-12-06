package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const claimsContextKey contextKey = "auth_claims"
const bearerTokenContextKey contextKey = "raw_bearer_token"

// ClaimsFromContext returns the verified JWT claims attached to ctx.
func ClaimsFromContext(ctx context.Context) (*auth.AccessClaims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(*auth.AccessClaims)
	return claims, ok && claims != nil
}

// BearerTokenFromContext returns the validated raw Bearer JWT token from ctx.
func BearerTokenFromContext(ctx context.Context) string {
	tok, _ := ctx.Value(bearerTokenContextKey).(string)
	return tok
}

// Authenticate validates Bearer JWTs issued by identity-service.
func Authenticate(verifier *auth.Verifier) func(http.Handler) http.Handler {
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

			rawToken := strings.TrimSpace(parts[1])
			claims, err := verifier.VerifyAccessToken(rawToken)
			if err != nil {
				WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication token is invalid or expired.")
				return
			}

			ctx := context.WithValue(r.Context(), claimsContextKey, claims)
			ctx = context.WithValue(ctx, bearerTokenContextKey, rawToken)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireClubAccess ensures the caller holds any authorized administrative role inside club_id.
func RequireClubAccess(clubParam string) func(http.Handler) http.Handler {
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

			if !claims.CanAccessClub(clubID) {
				WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Insufficient permissions for target club.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
