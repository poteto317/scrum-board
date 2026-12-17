package kanban

import (
	"net/http"
	"strconv"
)

func (h handler) listSecurityAudit(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	limit := defaultSecurityAuditListLimit
	if values, exists := r.URL.Query()["limit"]; exists {
		if len(values) != 1 {
			invalid(w, "limit が不正です。")
			return
		}
		n, err := strconv.Atoi(values[0])
		if err != nil || n < 1 {
			invalid(w, "limit が不正です。")
			return
		}
		limit = n
	}
	events, err := h.repo.ListSecurityAuditEvents(r.Context(), limit)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]any{"events": events})
}

// registerSecurityAuditRoutes registers the security audit routes.
func registerSecurityAuditRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/security-audit", h.listSecurityAudit)
}
