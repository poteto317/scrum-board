package kanban

import (
	"context"
	"database/sql/driver"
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
		if err = r.addItemSearchIndex(ctx, index.name, index.ddl, itemSearchIndexLockWaitSeconds); err != nil {
			return err
		}
	}
	return nil
}

// itemSearchIndexLockWaitSeconds is how long the ALTER may wait for the metadata lock on items. A long transaction
// on items makes the ALTER wait, and every later query on items queues behind it. MySQL's default is a year, and
// closing the client's connection (the migration's context expiring) does not reliably remove a waiting ALTER, so the
// wait is capped on the server side.
const itemSearchIndexLockWaitSeconds = 60

// addItemSearchIndex runs the ALTER on its own connection with the metadata lock wait capped at lockWaitSeconds.
// Another instance may have created the index between the existence check and here; MySQL then answers "Duplicate
// key name", which means the index is there, so it counts as done. A lock wait timeout (1205) is not: it is returned.
// The connection carries a changed session setting, so it is discarded instead of going back to the pool.
func (r MySQLRepository) addItemSearchIndex(ctx context.Context, name, ddl string, lockWaitSeconds int) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	defer conn.Close()
	defer func() { _ = conn.Raw(func(any) error { return driver.ErrBadConn }) }()
	if _, err = conn.ExecContext(ctx, fmt.Sprintf("SET SESSION lock_wait_timeout = %d", lockWaitSeconds)); err != nil {
		return fmt.Errorf("add %s: set lock wait: %w", name, err)
	}
	if _, err = conn.ExecContext(ctx, ddl); err != nil && !isDuplicateKeyNameError(err) {
		return fmt.Errorf("add %s: %w", name, err)
	}
	return nil
}

func isDuplicateKeyNameError(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == mysqlErrDupKeyName
}
