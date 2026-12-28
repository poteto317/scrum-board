package kanban

import (
	"context"
	"strings"
	"time"
)

// AIKeyStore is restricted to one server-configured secret. Neither its
// value nor errors from the storage provider may be returned to callers.
type AIKeyStore interface {
	Read(context.Context) (string, error)
	ReadForUpdate(context.Context) (string, error)
	Save(context.Context, string) error
}

func WithOpenAIKeyStore(store AIKeyStore, models func(string) []ProjectChatModel) Option {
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
	key = strings.TrimSpace(key)
	if err == nil && validKeyFormat(AIProviderOpenAI, key) {
		for _, m := range h.openAIModels(key) {
			h.projectModels = h.projectModels.with(m)
		}
	}
	return h
}
