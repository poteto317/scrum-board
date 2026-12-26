package kanban

import (
	"encoding/json"
	"net/http"
	"strings"
)

// changeStatusByNumber lets API clients use the same number and column names as the UI.
func (h handler) changeStatusByNumber(w http.ResponseWriter, r *http.Request) {
	number, ok := taskNumber(w, r)
	if !ok {
		return
	}
	var input struct {
		Status   string          `json:"status"`
		Assignee json.RawMessage `json:"assignee"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Status = strings.TrimSpace(input.Status)
	if !validColumnName(input.Status) {
		invalid(w, "ステータス名は1〜60文字で入力してください。")
		return
	}
	var p ItemPatch
	if msg := parseAssigneeField(itemPatchBody{Assignee: input.Assignee}, &p); msg != "" {
		invalid(w, msg)
		return
	}
	h.mutateItemByNumber(w, r, number, func(card Item) (ItemPatch, error) {
		column, err := h.repo.GetColumnByName(r.Context(), card.ProjectID, input.Status)
		if err != nil {
			return ItemPatch{}, err
		}
		p.ColumnID = &column.ID
		return p, h.requireAgentAssignee(r, card, p)
	})
}
