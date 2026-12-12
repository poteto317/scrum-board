package kanban

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
)

// mysqlErrDupKeyName is MySQL's error number for "Duplicate key name" (ER_DUP_KEYNAME).
const mysqlErrDupKeyName = 1061

// itemSearchIndexes are the indexes that let the item search read in updated_at order instead of sorting.
// The ALGORITHM/LOCK clauses make MySQL fail rather than silently fall back to copying the table.
// Keep in sync with database/init/001_schema.sql (items indexes).
var itemSearchIndexes = []struct {
	name string
	ddl  string
}{
	{"idx_items_project_updated", "ALTER TABLE items ADD INDEX idx_items_project_updated (project_id, deleted_at, updated_at, id), ALGORITHM=INPLACE, LOCK=NONE"},
	{"idx_items_updated", "ALTER TABLE items ADD INDEX idx_items_updated (deleted_at, updated_at, id), ALGORITHM=INPLACE, LOCK=NONE"},
}

// InitializeItemSearchIndexes adds the item search indexes that are missing. Safe to call repeatedly and from
// several instances at once.
func (r MySQLRepository) InitializeItemSearchIndexes(ctx context.Context) error {
	for _, index := range itemSearchIndexes {
		exists, err := r.indexExists(ctx, "items", index.name)
		if err != nil {
			return fmt.Errorf("check %s: %w", index.name, err)
		}
		if exists {
			continue
		}
		if err = r.addItemSearchIndex(ctx, index.name, index.ddl); err != nil {
			return err
		}
	}
	return nil
}

// addItemSearchIndex runs the ALTER. Another instance may have created the index between the existence check and
// here; MySQL then answers "Duplicate key name", which means the index is there, so it counts as done.
func (r MySQLRepository) addItemSearchIndex(ctx context.Context, name, ddl string) error {
	if _, err := r.DB.ExecContext(ctx, ddl); err != nil && !isDuplicateKeyNameError(err) {
		return fmt.Errorf("add %s: %w", name, err)
	}
	return nil
}

func isDuplicateKeyNameError(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == mysqlErrDupKeyName
}
