package kanban

import (
	"context"
)

// InitializeCloseReason adds items.close_reason when missing. Existing rows keep the default empty string.
func (r MySQLRepository) InitializeCloseReason(ctx context.Context) error {
	_, err := r.addColumnIfMissing(ctx, "items", "close_reason", "ALTER TABLE items ADD COLUMN close_reason TEXT NOT NULL DEFAULT ('')")
	return err
}
