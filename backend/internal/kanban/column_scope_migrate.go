package kanban

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

var errColumnInUse = errors.New("column in use outside scope")

// SQL NULL means an existing row has not yet been initialized. An explicit [] always
// stays shared, including after a restart or a later rename of the intake project.
func (r MySQLRepository) InitializeColumnScopes(ctx context.Context) error {
	exists, err := r.columnExists(ctx, "board_columns", "project_ids")
	if err != nil {
		return err
	}
	if !exists {
		if _, err = r.DB.ExecContext(ctx, "ALTER TABLE board_columns ADD COLUMN project_ids JSON NULL"); err != nil {
			if ok, _ := r.columnExists(ctx, "board_columns", "project_ids"); !ok {
				return err
			}
		}
	}
	// InitializeColumnProjects fills project_id. It is added here because the migrations in between read
	// the columns with the queries of today.
	if _, err = r.addColumnIfMissing(ctx, "board_columns", "project_id",
		"ALTER TABLE board_columns ADD COLUMN project_id BIGINT NULL AFTER id"); err != nil {
		if ok, _ := r.columnExists(ctx, "board_columns", "project_id"); !ok {
			return err
		}
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM board_columns WHERE BINARY name='受付' AND project_ids IS NULL FOR UPDATE`).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		if err = seedIntakeScope(ctx, tx, id); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE board_columns SET project_ids=JSON_ARRAY() WHERE project_ids IS NULL"); err != nil {
		return err
	}
	return tx.Commit()
}

// Project names are not unique. Only an unambiguous match may change visibility.
func seedIntakeScope(ctx context.Context, tx *sql.Tx, id int64) error {
	var pid int64
	err := tx.QueryRowContext(ctx, `SELECT MIN(id) FROM projects WHERE BINARY name='daily-routine' HAVING COUNT(*)=1`).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	err = checkColumnUsage(ctx, tx, id, []int64{pid})
	if errors.Is(err, errColumnInUse) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE board_columns SET project_ids=JSON_ARRAY(?) WHERE id=?", pid, id)
	return err
}

// checkColumnUsage looks at archived and deleted items too.
func checkColumnUsage(ctx context.Context, tx *sql.Tx, id int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT project_id FROM items WHERE column_id=?
 UNION SELECT project_id FROM recurring_rules WHERE column_id=?`, id, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			return err
		}
		if !slices.Contains(ids, pid) {
			return errColumnInUse
		}
	}
	return rows.Err()
}
