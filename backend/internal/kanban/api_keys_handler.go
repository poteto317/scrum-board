package kanban

import (
	"errors"
	"net/http"
	"strconv"
)

func (h handler) listMyAPIKeys(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireCookieUser(w, r)
	if !ok {
		return
	}
	keys, err := h.repo.ListAPIKeys(r.Context(), actor.ID)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]APIKeyPublic, 0, len(keys))
	for _, k := range keys {
		out = append(out, k.Public())
	}
	reply(w, 200, out)
}

func (h handler) createMyAPIKey(w http.ResponseWriter, r *http.Request) {
	h.issueAPIKey(w, r, 0)
}
func (h handler) createProjectAPIKey(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(r.PathValue("projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		invalid(w, "プロジェクトIDが不正です。")
		return
	}
	h.issueAPIKey(w, r, projectID)
}
func (h handler) issueAPIKey(w http.ResponseWriter, r *http.Request, projectID int64) {
	actor, ok := h.requireCookieUser(w, r)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		invalid(w, "クエリは指定できません。")
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	var created APIKeyCreated
	var err error
	if projectID == 0 {
		created, err = h.repo.CreateAPIKey(r.Context(), actor.ID, in.Name)
	} else {
		created, err = h.repo.CreateProjectAPIKey(r.Context(), actor.ID, projectID, in.Name)
		if errors.Is(err, ErrNotFound) {
			reply(w, 404, map[string]string{"message": "プロジェクトが見つかりません。"})
			return
		}
	}
	if err != nil {
		failUserWrite(w, err)
		return
	}
	auditAPIKeyCreate(actor.ID, created.ID, clientIP(r), created.KeyPrefix)
	reply(w, 201, created)
}

func (h handler) revokeMyAPIKey(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireCookieUser(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		reply(w, 404, map[string]string{"message": "API キーが見つかりません。"})
		return
	}
	if err := h.repo.RevokeAPIKey(r.Context(), actor.ID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			reply(w, 404, map[string]string{"message": "API キーが見つかりません。"})
			return
		}
		fail(w, err)
		return
	}
	auditAPIKeyRevoke(actor.ID, id, clientIP(r))
	w.WriteHeader(204)
}

// registerAPIKeyRoutes registers the own API key routes.
func registerAPIKeyRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/users/me/api-keys", h.listMyAPIKeys)
	mux.HandleFunc("POST /api/users/me/api-keys", h.createMyAPIKey)
	mux.HandleFunc("POST /api/users/me/api-keys/projects/{projectId}", h.createProjectAPIKey)
	mux.HandleFunc("DELETE /api/users/me/api-keys/{id}", h.revokeMyAPIKey)
}
