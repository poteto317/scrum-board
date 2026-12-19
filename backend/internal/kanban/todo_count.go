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
	n, err := h.repo.CountVisibleTodo(r.Context(), itemSearchViewer(user))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]int{"count": n})
}

func (r MySQLRepository) CountVisibleTodo(ctx context.Context, v ItemSearchViewer) (int, error) {
	cols, err := r.Columns(ctx)
	if err != nil {
		return 0, err
	}
	id, ok := resolveTodoColumnID(cols)
	if !ok {
		return 0, nil
	}
	view, args := itemSearchViewSQL(v)
	const query = "SELECT COUNT(*) FROM items c WHERE c.column_id=? AND c.deleted_at IS NULL AND c.archived_at IS NULL AND "
	var n int
	err = r.DB.QueryRowContext(ctx, query+view, append([]any{id}, args...)...).Scan(&n)
	return n, err
}
