package kanban

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

func (h handler) purgeExpiredSessionsBestEffort(ctx context.Context, now time.Time) {
	if _, err := h.repo.PurgeExpiredSessions(ctx, now); err != nil {
		slog.Error("purge expired sessions", "error", err)
	}
}

func (h handler) purgeSessions(w http.ResponseWriter, r *http.Request) {
	if !h.requireJobRunnerAuth(w, r) {
		return
	}
	n, err := h.repo.PurgeExpiredSessions(r.Context(), time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]int64{"purged": n})
}
