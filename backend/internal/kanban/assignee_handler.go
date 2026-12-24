package kanban

import "net/http"

// changeAssigneeByNumber lets agents set the assignee using the public task number.
func (h handler) changeAssigneeByNumber(w http.ResponseWriter, r *http.Request) {
	number, ok := taskNumber(w, r)
	if !ok {
		return
	}
	var input struct {
		Assignee *string `json:"assignee"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Assignee == nil {
		invalid(w, msgAssigneeRequired)
		return
	}
	value, valid := NormalizeAssignee(*input.Assignee)
	if !valid {
		invalid(w, msgInvalidAssignee)
		return
	}
	h.mutateItemByNumber(w, r, number, func(Item) (ItemPatch, error) {
		return ItemPatch{Assignee: &value}, nil
	})
}
