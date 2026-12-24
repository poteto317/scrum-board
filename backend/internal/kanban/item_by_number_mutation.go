package kanban

import "net/http"

// mutateItemByNumber applies a change to the item with a public number: look it up, check that it
// may be changed, save the patch and reply with the item. patch runs after the permission check.
func (h handler) mutateItemByNumber(w http.ResponseWriter, r *http.Request, number int64, patch func(Item) (ItemPatch, error)) {
	pid, err := h.resolveByNumberProjectID(r)
	if err != nil {
		fail(w, err)
		return
	}
	card, err := h.repo.GetItemByNumber(r.Context(), number, pid)
	if err != nil {
		fail(w, err)
		return
	}
	userPtr, ok := h.requireActiveEdit(w, r, card)
	if !ok {
		return
	}
	p, err := patch(card)
	if err != nil {
		fail(w, err)
		return
	}
	updated, err := h.repo.UpdateItem(r.Context(), card.ID, p)
	if err != nil {
		fail(w, err)
		return
	}
	if err := h.enrichItemForReply(r.Context(), &updated, userPtr); err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, updated)
}
