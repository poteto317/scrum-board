package kanban

import "time"

// isFinishedColumnName tells the columns whose items count as finished (ColumnRole.Finished).
func isFinishedColumnName(name string) bool {
	return columnRole(name).Finished()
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
