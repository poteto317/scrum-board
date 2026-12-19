package kanban

import (
	"context"
	"database/sql"
	"errors"
)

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
