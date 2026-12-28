package kanban

import (
	"context"
	"net/http"
	"strings"
	"time"
)

func (h handler) getOpenAIKey(w http.ResponseWriter, r *http.Request) {
	h.manageKey(w, r, AIProviderOpenAI, h.openAIStore)
}
func (h handler) getClaudeKey(w http.ResponseWriter, r *http.Request) {
	h.manageKey(w, r, AIProviderClaude, h.claudeStore)
}
func (h handler) putOpenAIKey(w http.ResponseWriter, r *http.Request) {
	h.manageKey(w, r, AIProviderOpenAI, h.openAIStore)
}
func (h handler) putClaudeKey(w http.ResponseWriter, r *http.Request) {
	h.manageKey(w, r, AIProviderClaude, h.claudeStore)
}

func (h handler) manageKey(w http.ResponseWriter, r *http.Request, provider string, store AIKeyStore) {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := h.requireCookieUser(w, r)
	if !ok {
		return
	}
	if actor.Role != RoleAdmin {
		reply(w, 403, map[string]string{"message": msgForbidden})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 18*time.Second)
	defer cancel()
	if r.Method != http.MethodPut {
		reply(w, 200, map[string]keyState{"status": h.storedKeyState(ctx, provider, store)})
		return
	}
	if !h.originAllowed(r.Header.Get("Origin"), r) {
		reply(w, 403, map[string]string{"message": msgForbiddenOrigin})
		return
	}
	var body struct {
		Key string `json:"key"`
	}
	if !decodeWithLimit(w, r, &body, 4096) {
		return
	}
	key := strings.TrimSpace(body.Key)
	if !validKeyFormat(provider, key) {
		invalid(w, "API キーと提供元を確認してください。")
		return
	}
	switch h.replaceKey(ctx, provider, store, key) {
	case keySaved:
		w.WriteHeader(204)
	case keyProtected:
		reply(w, 409, map[string]string{"message": "有効なキーが登録されています。"})
	case keyRejected:
		invalid(w, "新しいキーの認証に失敗しました。")
	default:
		reply(w, 503, map[string]string{"message": "キーの確認または保存ができませんでした。"})
	}
}
