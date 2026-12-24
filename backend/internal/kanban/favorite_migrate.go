package kanban

import (
	"context"
)

// InitializeFavorite adds items.favorite when missing. Existing rows keep the default false (0).
func (r MySQLRepository) InitializeFavorite(ctx context.Context) error {
	_, err := r.addColumnIfMissing(ctx, "items", "favorite", "ALTER TABLE items ADD COLUMN favorite TINYINT(1) NOT NULL DEFAULT 0")
	return err
}
