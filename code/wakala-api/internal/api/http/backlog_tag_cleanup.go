package http

import (
	"net/http"

	"wakalaserver/internal/agencies"
)

func registerBacklogTagCleanupRoute(mux *http.ServeMux, d *Deps, auth callers) {
	mux.HandleFunc("GET /instances/{instanceID}/backlog-tag-cleanup", auth.require(d.backlogTagCleanupRoute(false)))
	mux.HandleFunc("POST /instances/{instanceID}/backlog-tag-cleanup", auth.require(d.backlogTagCleanupRoute(true)))
}

func (d *Deps) backlogTagCleanupRoute(apply bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID := r.PathValue("instanceID")
		if _, err := d.tagsAsAdministrator(r.Context(), instanceID); err != nil {
			writeTagErr(w, err)
			return
		}
		cleaner, ok := d.Registry.(agencies.BacklogTagCleaner)
		if !ok {
			writeTagErr(w, agencies.ErrNoBacklogTagCleanup)
			return
		}
		report, err := cleaner.BacklogTagCleanup(r.Context(), instanceID, apply)
		if err != nil {
			writeTagErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, report)
	}
}
