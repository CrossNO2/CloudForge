package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/CrossNO2/CloudForge/services/attendance-service/internal/auth"
	"github.com/go-chi/chi/v5"
)

// Pinger abstracts database readiness checks for dependency injection and unit testing.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter constructs the HTTP router with observability middleware, health probes, and scoped attendance routes.
func NewRouter(logger *slog.Logger, db Pinger, verifier *auth.Verifier, attendanceHandler *AttendanceHandler) http.Handler {
	r := chi.NewRouter()
	r.Use(RequestID)
	r.Use(AccessLogger(logger, "attendance-service"))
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

	if verifier != nil && attendanceHandler != nil {
		r.Route("/api/v1/clubs/{club_id}", func(clubRouter chi.Router) {
			clubRouter.Use(Authenticate(verifier))
			clubRouter.Use(RequireClubAccess("club_id"))

			clubRouter.Post("/events/{event_id}/attendance-sessions", attendanceHandler.CreateSession)
			clubRouter.Get("/events/{event_id}/attendance-sessions", attendanceHandler.ListSessions)
			clubRouter.Post("/events/{event_id}/attendance-sessions/{session_id}/open", attendanceHandler.OpenSession)
			clubRouter.Post("/events/{event_id}/attendance-sessions/{session_id}/close", attendanceHandler.CloseSession)
			clubRouter.Post("/events/{event_id}/attendance-sessions/{session_id}/records", attendanceHandler.RecordSingle)
			clubRouter.Post("/events/{event_id}/attendance-sessions/{session_id}/records/bulk", attendanceHandler.RecordBulk)
			clubRouter.Get("/events/{event_id}/attendance-sessions/{session_id}/records", attendanceHandler.ListSessionRecords)
			clubRouter.Patch("/attendance-records/{record_id}", attendanceHandler.CorrectRecord)
		})
	}

	return r
}
