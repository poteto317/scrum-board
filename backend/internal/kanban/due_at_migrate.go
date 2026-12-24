package kanban

import (
	"context"
)

// InitializeDueAt adds items.due_at when missing. Existing rows keep NULL.
func (r MySQLRepository) InitializeDueAt(ctx context.Context) error {
	_, err := r.addColumnIfMissing(ctx, "items", "due_at", "ALTER TABLE items ADD COLUMN due_at DATETIME NULL")
	return err
}
