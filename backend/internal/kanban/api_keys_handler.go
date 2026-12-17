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
	actor, ok := h.requireCookieUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	created, err := h.repo.CreateAPIKey(r.Context(), actor.ID, in.Name)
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
	mux.HandleFunc("DELETE /api/users/me/api-keys/{id}", h.revokeMyAPIKey)
}
