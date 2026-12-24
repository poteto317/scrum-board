package kanban

import (
	"context"
)

// InitializeAssignee adds items.assignee when missing. Existing rows keep the default empty string.
func (r MySQLRepository) InitializeAssignee(ctx context.Context) error {
	_, err := r.addColumnIfMissing(ctx, "items", "assignee", "ALTER TABLE items ADD COLUMN assignee VARCHAR(60) NOT NULL DEFAULT ''")
	return err
}
