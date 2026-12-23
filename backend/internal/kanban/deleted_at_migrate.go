package kanban

import (
	"context"
)

// InitializeDeletedAt adds items.deleted_at (soft delete) and supporting index when missing.
func (r MySQLRepository) InitializeDeletedAt(ctx context.Context) error {
	if _, err := r.addColumnIfMissing(ctx, "items", "deleted_at", "ALTER TABLE items ADD COLUMN deleted_at DATETIME(6) NULL"); err != nil {
		return err
	}
	return r.addIndexIfMissing(ctx, "items", "items_project_deleted_at", `ALTER TABLE items ADD INDEX items_project_deleted_at (project_id, deleted_at)`)
}
