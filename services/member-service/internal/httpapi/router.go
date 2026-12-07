package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/CrossNO2/CloudForge/services/member-service/internal/auth"
	"github.com/go-chi/chi/v5"
)

// Pinger abstracts database readiness checks for dependency injection and unit testing.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NewRouter constructs the HTTP router with observability middleware, health probes, and scoped member/sync routes.
func NewRouter(logger *slog.Logger, db Pinger, verifier *auth.Verifier, memberHandler *MemberHandler, syncHandler *SyncHandler) http.Handler {
	r := chi.NewRouter()
	r.Use(RequestID)
	r.Use(AccessLogger(logger, "member-service"))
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

	if verifier != nil && (memberHandler != nil || syncHandler != nil) {
		r.Route("/api/v1/clubs/{club_id}", func(clubRouter chi.Router) {
			clubRouter.Use(Authenticate(verifier))
			clubRouter.Use(RequireClubAccess("club_id"))

			if memberHandler != nil {
				clubRouter.Post("/university-cohorts", memberHandler.CreateUniversityCohort)
				clubRouter.Get("/university-cohorts", memberHandler.ListUniversityCohorts)
				clubRouter.Post("/club-cohorts", memberHandler.CreateClubCohort)
				clubRouter.Get("/club-cohorts", memberHandler.ListClubCohorts)

				clubRouter.Post("/members", memberHandler.CreateMember)
				clubRouter.Get("/members", memberHandler.ListMembers)
				clubRouter.Get("/members/{member_id}", memberHandler.GetMember)
				clubRouter.Patch("/members/{member_id}", memberHandler.UpdateMember)
				clubRouter.Post("/members/{member_id}/status", memberHandler.TransitionStatus)
				clubRouter.Get("/members/{member_id}/status-history", memberHandler.ListStatusHistory)
			}

			if syncHandler != nil {
				clubRouter.Route("/sync", func(syncRouter chi.Router) {
					syncRouter.Post("/sources", syncHandler.CreateSource)
					syncRouter.Get("/sources", syncHandler.ListSources)
					syncRouter.Post("/imports/preview", syncHandler.PreviewImport)
					syncRouter.Post("/google-sheets/preview", syncHandler.PreviewGoogleSheet)
					syncRouter.Get("/runs", syncHandler.ListSyncRuns)
					syncRouter.Post("/runs/{sync_run_id}/confirm", syncHandler.ConfirmSyncRun)
					syncRouter.Post("/runs/{sync_run_id}/cancel", syncHandler.CancelSyncRun)
					syncRouter.Get("/runs/{sync_run_id}/conflicts", syncHandler.ListSyncConflicts)
					syncRouter.Post("/runs/{sync_run_id}/conflicts/{conflict_id}/resolve", syncHandler.ResolveConflict)
				})
			}
		})
	}

	return r
}
