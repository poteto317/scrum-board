package kanban

import (
	"net/http"
	"strconv"
)

func (h handler) history(w http.ResponseWriter, r *http.Request) {
	number, ok := taskNumber(w, r)
	if !ok {
		return
	}
	var before int64
	if values, exists := r.URL.Query()["before"]; exists {
		var err error
		if len(values) != 1 {
			invalid(w, "履歴カーソルが不正です。")
			return
		}
		before, err = strconv.ParseInt(values[0], 10, 64)
		if err != nil || before <= 0 {
			invalid(w, "履歴カーソルが不正です。")
			return
		}
	}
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
	_, viewer, ok := h.requireView(w, r, card)
	if !ok {
		return
	}
	page, err := h.repo.History(r.Context(), number, pid, before)
	if err != nil {
		fail(w, err)
		return
	}
	if page.Events, err = h.historyForViewer(r.Context(), page.Events, viewer); err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, page)
}
