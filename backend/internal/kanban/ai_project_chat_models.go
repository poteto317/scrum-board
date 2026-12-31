package kanban

import (
	"cmp"
	"context"
	"net/http"
	"slices"
)

// The providers of the project chat, as the API names them.
const (
	AIProviderClaude = "claude"
	AIProviderOpenAI = "openai"
)

// projectChatProviders is the order the models are offered in. The first one that is configured
// answers a request that names no provider.
var projectChatProviders = []string{AIProviderClaude, AIProviderOpenAI}

// ProjectChatModel is one model people can choose in the project chat.
type ProjectChatModel struct {
	Provider string // AIProviderClaude or AIProviderOpenAI
	Model    string // shown to people; empty only for a chatter that came through WithAIChat
	Chatter  ProjectChatter
	// Formatter tidies a Todo draft with this model; nil when it cannot.
	Formatter ItemFormatter
}

// projectChatModels holds the configured models, grouped by provider, in the order of projectChatProviders.
type projectChatModels []ProjectChatModel

// with replaces an identical pair, keeping the first position. A model without a
// name never replaces one with a name, so the order of the options does not matter.
func (list projectChatModels) with(m ProjectChatModel) projectChatModels {
	if i := list.index(m.Provider); i >= 0 && m.Model == "" && list[i].Model != "" {
		return list
	}
	out := slices.Clone(list)
	for i, old := range out {
		if old.Provider == m.Provider && (old.Model == m.Model || old.Model == "") {
			out[i] = m
			return out
		}
	}
	out = append(out, m)
	slices.SortStableFunc(out, func(a, b ProjectChatModel) int {
		return cmp.Compare(slices.Index(projectChatProviders, a.Provider), slices.Index(projectChatProviders, b.Provider))
	})
	return out
}

func (list projectChatModels) index(provider string) int {
	return slices.IndexFunc(list, func(m ProjectChatModel) bool { return m.Provider == provider })
}

// choose returns the model of the provider, or the first one when provider is empty.
func (list projectChatModels) choose(provider string, name *string) (ProjectChatModel, bool) {
	i := 0
	if name != nil {
		i = slices.IndexFunc(list, func(m ProjectChatModel) bool { return m.Provider == provider && m.Model == *name })
	} else if provider != "" {
		i = list.index(provider)
	}
	if i < 0 || i >= len(list) {
		return ProjectChatModel{}, false
	}
	return list[i], true
}

// canFormat reports whether any of the models can tidy a Todo draft.
func (list projectChatModels) canFormat() bool {
	return slices.ContainsFunc(list, func(m ProjectChatModel) bool { return m.Formatter != nil })
}

// ChatModelID identifies the same model in preferences and in the provider catalog.
type ChatModelID struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

func (list projectChatModels) ids() []ChatModelID {
	out := make([]ChatModelID, 0, len(list))
	for _, m := range list {
		out = append(out, ChatModelID{Provider: m.Provider, Model: m.Model})
	}
	return out
}

// AIChatModelView is one entry of chatModels in GET /api/ai/credits.
type AIChatModelView struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

func (list projectChatModels) views() []AIChatModelView {
	out := make([]AIChatModelView, 0, len(list))
	for _, m := range list {
		out = append(out, AIChatModelView{Provider: m.Provider, Model: m.Model})
	}
	return out
}

// WithProjectChatModels sets the models POST /api/projects/{id}/ai-chat offers. Without any, that
// POST answers 503.
func WithProjectChatModels(models ...ProjectChatModel) Option {
	return func(h *handler) {
		for _, m := range models {
			h.projectModels = h.projectModels.with(m)
		}
	}
}

// chatModelsFor are the models the user has not hidden, among which a request that names provider
// ("" for the default) is answered. Only the stored keys it may need are read. The returned handler
// carries the stored Claude key unless provider is openai.
func (h handler) chatModelsFor(ctx context.Context, userID int64, provider string) (handler, projectChatModels, error) {
	hidden, err := h.repo.HiddenChatModels(ctx, userID)
	if err != nil {
		return h, nil, err
	}
	if provider != AIProviderOpenAI {
		h = h.withStoredClaude(ctx)
	}
	visible := h.projectModels.visible(hidden)
	if provider == AIProviderOpenAI || (provider == "" && len(visible) == 0) {
		visible = h.withStoredOpenAI(ctx).projectModels.visible(hidden)
	}
	return h, visible, nil
}

// aiChatConfigured reports whether any chat can answer.
func (h handler) aiChatConfigured() bool { return h.chatter != nil || len(h.projectModels) > 0 }

// projectChatNotConfigured answers a project chat without any API key (503).
func projectChatNotConfigured(w http.ResponseWriter) {
	aiChatError(w, http.StatusServiceUnavailable, "ai_not_configured", "AIチャットが設定されていません。管理者にClaudeまたはOpenAIのキー設定と保存先の確認を依頼してください。")
}

// projectChatProviderNotConfigured answers a project chat that names a provider without a key
// (503). It is not sent to another provider: the person chose who gets the project's text.
func projectChatProviderNotConfigured(w http.ResponseWriter) {
	aiChatError(w, http.StatusServiceUnavailable, "ai_not_configured", "選んだAIは設定されていません。")
}
