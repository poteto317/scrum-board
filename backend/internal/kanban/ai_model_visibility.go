package kanban

import (
	"errors"
	"net/http"
	"slices"
)

func (list projectChatModels) visible(hidden []ChatModelID) projectChatModels {
	if len(hidden) == 0 {
		return list
	}
	return slices.DeleteFunc(slices.Clone(list), func(m ProjectChatModel) bool {
		return slices.Contains(hidden, ChatModelID{Provider: m.Provider, Model: m.Model})
	})
}

type chatModelSetting struct {
	ChatModelID
	Visible *bool `json:"visible"`
}

func (h handler) putChatModels(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireUser(w, r)
	if !ok {
		return
	}
	if !isJSONRequest(r) {
		reply(w, http.StatusUnsupportedMediaType, map[string]string{"message": "Content-Typeはapplication/jsonにしてください。"})
		return
	}
	var body struct {
		ExpectedUserID int64              `json:"expectedUserId"`
		Models         []chatModelSetting `json:"models"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.ExpectedUserID != actor.ID {
		reply(w, http.StatusConflict, map[string]string{"message": "利用者が変わりました。設定を読み直してください。"})
		return
	}
	if len(body.Models) == 0 {
		invalid(w, "表示するモデルを選んでください。")
		return
	}
	available := h.withStoredClaude(r.Context()).withStoredOpenAI(r.Context()).projectModels.ids()
	hidden, err := validateChatModels(available, body.Models)
	if errors.Is(err, errChatModelsChanged) {
		reply(w, http.StatusConflict, map[string]string{"message": err.Error()})
		return
	}
	if err != nil {
		invalid(w, err.Error())
		return
	}
	previous, err := h.repo.HiddenChatModels(r.Context(), actor.ID)
	if err != nil {
		fail(w, err)
		return
	}
	// A provider's key may be temporarily unavailable. Keep its hidden models.
	for _, old := range previous {
		if !slices.Contains(available, old) {
			hidden = append(hidden, old)
		}
	}
	if err := h.repo.SetHiddenChatModels(r.Context(), actor.ID, hidden); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var errChatModelsChanged = errors.New("モデルの候補が変わりました。設定を読み直してください。")

func validateChatModels(available []ChatModelID, settings []chatModelSetting) ([]ChatModelID, error) {
	seen := make(map[ChatModelID]bool)
	var hidden []ChatModelID
	for _, setting := range settings {
		model := setting.ChatModelID
		if setting.Visible == nil || seen[model] {
			return nil, errors.New("モデルの指定を確認してください。")
		}
		seen[model] = true
		if !*setting.Visible {
			hidden = append(hidden, model)
		}
	}
	if len(seen) != len(available) || slices.ContainsFunc(available, func(m ChatModelID) bool { return !seen[m] }) {
		return nil, errChatModelsChanged
	}
	if len(hidden) == len(available) {
		return nil, errors.New("表示するモデルを1つ以上選んでください。")
	}
	return hidden, nil
}
