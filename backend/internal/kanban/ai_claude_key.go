package kanban

import (
	"context"
	"strings"
	"time"
)

func WithClaudeKeyStore(store AIKeyStore, clients func(string) (ItemFormatter, ItemChatter, []ProjectChatModel)) Option {
	return func(h *handler) { h.claudeStore = store; h.claudeClients = clients }
}

// Apply the shared credential only to this request's handler copy.
func (h handler) withStoredClaude(ctx context.Context) handler {
	if h.claudeStore == nil {
		return h
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	key, err := h.claudeStore.Read(ctx)
	key = strings.TrimSpace(key)
	if err != nil || !validKeyFormat(AIProviderClaude, key) {
		return h
	}
	formatter, chatter, models := h.claudeClients(key)
	h.formatter, h.chatter = formatter, chatter
	for _, m := range models {
		h.projectModels = h.projectModels.with(m)
	}
	return h
}
