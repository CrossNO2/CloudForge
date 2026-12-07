package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/CrossNO2/CloudForge/services/identity-service/internal/auth"
	"github.com/go-chi/chi/v5"
)

// Pinger abstracts database readiness checks for dependency injection and unit testing.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter constructs the HTTP router with observability middleware, health probes, and v3.0 admin auth routes.
func NewRouter(logger *slog.Logger, db Pinger, tokens *auth.TokenManager, authHandler *AuthHandler) http.Handler {
	r := chi.NewRouter()
	r.Use(RequestID)
	r.Use(AccessLogger(logger, "identity-service"))
	r.Use(Recoverer(logger))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		if db == nil {
			WriteError(w, req, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Database dependency is not configured.")
			return
		}

		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			logger.WarnContext(req.Context(), "readiness check failed",
				slog.String("request_id", RequestIDFromContext(req.Context())),
				slog.String("error", err.Error()),
			)
			WriteError(w, req, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Service dependencies are not ready.")
			return
		}

		WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	if authHandler != nil && tokens != nil {
		r.Route("/api/v1", func(v1 chi.Router) {
			v1.Route("/auth", func(authRouter chi.Router) {
				authRouter.Post("/login", authHandler.Login)
				authRouter.Post("/refresh", authHandler.Refresh)

				authRouter.Group(func(protected chi.Router) {
					protected.Use(Authenticate(tokens))
					protected.Post("/logout", authHandler.Logout)
					protected.Post("/logout-all", authHandler.LogoutAll)
					protected.Get("/me", authHandler.Me)
				})
			})

			v1.Group(func(platformAdmin chi.Router) {
				platformAdmin.Use(Authenticate(tokens))
				platformAdmin.Use(RequirePlatformAdmin())
				platformAdmin.Post("/accounts", authHandler.ProvisionGlobalAccount)
			})

			v1.Route("/clubs/{club_id}", func(clubRouter chi.Router) {
				clubRouter.Use(Authenticate(tokens))
				clubRouter.Use(RequireClubAdmin("club_id"))
				clubRouter.Post("/admin-accounts", authHandler.ProvisionClubAdminAccount)
				clubRouter.Post("/accounts/{account_id}/roles", authHandler.GrantClubRole)
				clubRouter.Delete("/accounts/{account_id}/roles/{assignment_id}", authHandler.RevokeClubRole)
			})
		})
	}

	return r
}
