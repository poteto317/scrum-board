package kanban

import (
	"context"
	"net/http"
)

func (h handler) todoCount(w http.ResponseWriter, r *http.Request) {
	user := requestUserPtr(r)
	if user == nil {
		reply(w, http.StatusUnauthorized, map[string]string{"error": "認証が必要です。"})
		return
	}
	n, err := h.repo.CountVisibleStatuses(r.Context(), itemSearchViewer(user))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, n)
}

// StatusCounts keeps "count" for clients displaying only Todo.
type StatusCounts struct {
	Todo   int `json:"count"`
	Doing  int `json:"doing"`
	Review int `json:"review"`
}

func (r MySQLRepository) CountVisibleStatuses(ctx context.Context, v ItemSearchViewer) (StatusCounts, error) {
	var counts StatusCounts
	view, args := itemSearchViewSQL(v)
	const query = `SELECT COUNT(CASE WHEN b.name='Todo' THEN 1 END),
 COUNT(CASE WHEN b.name='Doing' THEN 1 END),
 COUNT(CASE WHEN b.name='Review' THEN 1 END)
 FROM items c JOIN board_columns b ON b.id=c.column_id
 WHERE b.name IN ('Todo','Doing','Review')
 AND c.deleted_at IS NULL AND c.archived_at IS NULL AND `
	err := r.DB.QueryRowContext(ctx, query+view, args...).Scan(&counts.Todo, &counts.Doing, &counts.Review)
	return counts, err
}
