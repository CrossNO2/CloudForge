package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/CrossNO2/CloudForge/services/organization-service/internal/auth"
	"github.com/go-chi/chi/v5"
)

// Pinger abstracts database readiness checks for dependency injection and unit testing.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter constructs the HTTP router with observability middleware, health probes, and organization endpoints.
func NewRouter(logger *slog.Logger, db Pinger, verifier *auth.Verifier, orgHandler *OrganizationHandler) http.Handler {
	r := chi.NewRouter()
	r.Use(RequestID)
	r.Use(AccessLogger(logger, "organization-service"))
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

	if verifier != nil && orgHandler != nil {
		r.Route("/api/v1/clubs", func(clubsRouter chi.Router) {
			clubsRouter.Use(Authenticate(verifier))
			clubsRouter.Post("/", orgHandler.CreateClub)
			clubsRouter.Get("/", orgHandler.ListClubs)

			clubsRouter.Route("/{club_id}", func(clubRouter chi.Router) {
				clubRouter.Use(RequireClubAccess("club_id"))

				clubRouter.Post("/departments", orgHandler.CreateDepartment)
				clubRouter.Get("/departments", orgHandler.ListDepartments)
				clubRouter.Post("/positions", orgHandler.CreatePosition)
				clubRouter.Get("/positions", orgHandler.ListPositions)

				clubRouter.Post("/members/{member_id}/department-assignment", orgHandler.AssignDepartment)
				clubRouter.Post("/members/{member_id}/position-appointments", orgHandler.AppointPosition)
				clubRouter.Post("/position-appointments/{appointment_id}/revoke", orgHandler.RevokeAppointment)
				clubRouter.Get("/members/{member_id}/organization-history", orgHandler.GetMemberOrganizationHistory)
			})
		})
	}

	return r
}
