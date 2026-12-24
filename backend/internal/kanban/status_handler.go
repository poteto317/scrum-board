package kanban

import (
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
		Status string `json:"status"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Status = strings.TrimSpace(input.Status)
	if !validColumnName(input.Status) {
		invalid(w, "ステータス名は1〜60文字で入力してください。")
		return
	}
	h.mutateItemByNumber(w, r, number, func(card Item) (ItemPatch, error) {
		column, err := h.repo.GetColumnByName(r.Context(), card.ProjectID, input.Status)
		if err != nil {
			return ItemPatch{}, err
		}
		return ItemPatch{ColumnID: &column.ID}, nil
	})
}
