package kanban

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// OpenAIKeyStore is restricted to one server-configured secret. Neither its
// value nor errors from the storage provider may be returned to callers.
type OpenAIKeyStore interface {
	Read(context.Context) (string, error)
	Save(context.Context, string) error
}

func WithOpenAIKeyStore(store OpenAIKeyStore, models func(string) []ProjectChatModel) Option {
	return func(h *handler) { h.openAIStore = store; h.openAIModels = models }
}

// Only this request sees the loaded key. Never change the shared model list.
func (h handler) withStoredOpenAI(ctx context.Context) handler {
	if h.openAIStore == nil {
		return h
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	key, err := h.openAIStore.Read(ctx)
	if err == nil && strings.TrimSpace(key) != "" {
		for _, m := range h.openAIModels(strings.TrimSpace(key)) {
			h.projectModels = h.projectModels.with(m)
		}
	}
	return h
}

func (h handler) putOpenAIKey(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireCookieUser(w, r)
	if !ok {
		return
	}
	if actor.Role != RoleAdmin {
		reply(w, http.StatusForbidden, map[string]string{"message": msgForbidden})
		return
	}
	if !h.originAllowed(r.Header.Get("Origin"), r) {
		reply(w, http.StatusForbidden, map[string]string{"message": msgForbiddenOrigin})
		return
	}
	var body struct {
		Key string `json:"key"`
	}
	if !decodeWithLimit(w, r, &body, 4096) {
		return
	}
	key := strings.TrimSpace(body.Key)
	if !strings.HasPrefix(key, "sk-") || len(key) < 10 || len(key) > 1024 || strings.IndexFunc(key, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		invalid(w, "OpenAI の API キーを確認してください。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if h.openAIStore == nil || h.openAIStore.Save(ctx, key) != nil {
		reply(w, http.StatusServiceUnavailable, map[string]string{"message": "OpenAI の設定を確認してください。"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
