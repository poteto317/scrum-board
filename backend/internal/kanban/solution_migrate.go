package kanban

import (
	"context"
)

// InitializeSolution adds items.solution when missing. Existing rows keep the default empty string.
func (r MySQLRepository) InitializeSolution(ctx context.Context) error {
	_, err := r.addColumnIfMissing(ctx, "items", "solution", "ALTER TABLE items ADD COLUMN solution TEXT NOT NULL DEFAULT ('')")
	return err
}
