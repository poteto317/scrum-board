package kanban

import (
	"context"
)

// InitializeItemOffsetY adds items.offset_y when missing. Existing rows keep the default 0.
func (r MySQLRepository) InitializeItemOffsetY(ctx context.Context) error {
	_, err := r.addColumnIfMissing(ctx, "items", "offset_y", "ALTER TABLE items ADD COLUMN offset_y INT NOT NULL DEFAULT 0")
	return err
}
