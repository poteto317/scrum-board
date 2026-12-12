package kanban

import (
	"context"
	"database/sql"
	"time"
)

// isFinishedColumnName tells the columns whose items count as finished (ColumnRole.Finished).
func isFinishedColumnName(name string) bool {
	return columnRole(name).Finished()
}

func isFinishedColumn(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, columnID int64) (bool, error) {
	var name string
	if err := q.QueryRowContext(ctx, "SELECT name FROM board_columns WHERE id=?", columnID).Scan(&name); err != nil {
		return false, err
	}
	return isFinishedColumnName(name), nil
}

// transitionDoneAt is the done_at of an item that goes from one column to another: none outside
// the finished columns, now on entering them, unchanged between them.
func transitionDoneAt(doneAt *time.Time, fromFinished, toFinished bool, now time.Time) *time.Time {
	if !toFinished {
		return nil
	}
	if !fromFinished {
		return &now
	}
	return doneAt
}

func doneAtForColumn(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, columnID int64) (*time.Time, error) {
	finished, err := isFinishedColumn(ctx, q, columnID)
	if err != nil {
		return nil, err
	}
	// A new item comes from outside the finished columns.
	return transitionDoneAt(nil, false, finished, time.Now().UTC()), nil
}
