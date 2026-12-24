package kanban

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

const keyProject ctxKey = 2

// Zero is reserved for sessions and unrestricted credentials.
func scopedProjectID(ctx context.Context) int64 {
	id, _ := ctx.Value(keyProject).(int64)
	return id
}

// Use the matched method and pattern, never the client's spelling of the URL.
// Adding a new endpoint does not grant access to existing project keys.
func allowsProjectKey(pattern string) bool {
	switch pattern {
	case "GET /api/board", "GET /api/backlog",
		"POST /api/items", "GET /api/items/{id}", "PATCH /api/items/{id}", "DELETE /api/items/{id}",
		"GET /api/items/by-number/{number}",
		"PATCH /api/items/by-number/{number}/status",
		"PATCH /api/items/by-number/{number}/assignee",
		"GET /api/items/by-number/{number}/comments",
		"POST /api/items/by-number/{number}/comments",
		"PATCH /api/items/by-number/{number}/comments/{id}",
		"DELETE /api/items/by-number/{number}/comments/{id}",
		"GET /api/items/by-number/{number}/attachments",
		"POST /api/items/by-number/{number}/attachments",
		"GET /api/items/by-number/{number}/attachments/{id}/content",
		"DELETE /api/items/by-number/{number}/attachments/{id}":
		return true
	}
	return false
}

type projectKeyRoutes struct{ mux *http.ServeMux }

func (m projectKeyRoutes) HandleFunc(pattern string, next func(http.ResponseWriter, *http.Request)) {
	m.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if pid := scopedProjectID(r.Context()); pid != 0 {
			if !allowsProjectKey(pattern) {
				reply(w, http.StatusForbidden, map[string]string{"message": msgForbidden})
				return
			}
			query, err := url.ParseQuery(r.URL.RawQuery)
			id, present, invalidID := optionalQueryProjectID(r)
			if err != nil || invalidID != nil {
				invalid(w, "projectId は正の整数を1つ指定してください。")
				return
			}
			if present && id != pid {
				reply(w, http.StatusForbidden, map[string]string{"message": msgForbidden})
				return
			}
			if !present {
				query.Set("projectId", strconv.FormatInt(pid, 10))
				r.URL.RawQuery = query.Encode()
			}
		}
		next(w, r)
	})
}
