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
	cols, err := r.Columns(ctx)
	if err != nil {
		return counts, err
	}
	// A missing column binds NULL, which cannot match an item.
	column := func(name string) any {
		id, ok := resolveNamedColumnID(cols, name)
		if !ok {
			return nil
		}
		return id
	}
	todo, doing, review := column("Todo"), column("Doing"), column("Review")
	if todo == nil && doing == nil && review == nil {
		return counts, nil
	}
	view, args := itemSearchViewSQL(v)
	const query = `SELECT COUNT(CASE WHEN c.column_id=? THEN 1 END),
 COUNT(CASE WHEN c.column_id=? THEN 1 END),
 COUNT(CASE WHEN c.column_id=? THEN 1 END)
 FROM items c WHERE c.column_id IN (?,?,?)
 AND c.deleted_at IS NULL AND c.archived_at IS NULL AND `
	args = append([]any{todo, doing, review, todo, doing, review}, args...)
	err = r.DB.QueryRowContext(ctx, query+view, args...).Scan(&counts.Todo, &counts.Doing, &counts.Review)
	return counts, err
}
