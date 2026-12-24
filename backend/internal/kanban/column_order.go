package kanban

import (
	"context"
	"database/sql"
)

// ReorderColumns takes every column of the project in the wanted order.
func (r MySQLRepository) ReorderColumns(ctx context.Context, projectID int64, columnIDs []int64) ([]Column, error) {
	if err := validateColumnOrder(columnIDs); err != nil {
		return nil, err
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	existing, err := lockColumnRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := requireUsableProject(ctx, tx, projectID); err != nil {
		return nil, err
	}
	if !sameColumnIDSet(columnsOf(existing, projectID), columnIDs) {
		return nil, ErrColumnMismatch
	}
	for pos, colID := range columnIDs {
		if _, err := tx.ExecContext(ctx, "UPDATE board_columns SET position=? WHERE id=?", pos, colID); err != nil {
			return nil, err
		}
	}
	cols, err := listOrderedColumns(ctx, tx)
	if err != nil {
		return nil, err
	}
	return columnsOf(cols, projectID), tx.Commit()
}

// requireUsableProject is ErrProject for a project the caller of ctx may not use, like for one that
// does not exist.
func requireUsableProject(ctx context.Context, tx *sql.Tx, projectID int64) error {
	projects, err := listProjects(ctx, tx)
	if err != nil {
		return err
	}
	if !projectIDExists(projects, projectID) {
		return ErrProject
	}
	return nil
}

// lockColumnRows locks the columns of every project: it is what keeps the writers of columns and
// items apart. Narrow the result with columnsOf before looking anything up in it.
func lockColumnRows(ctx context.Context, tx *sql.Tx) ([]Column, error) {
	return queryColumns(ctx, tx, "SELECT id,name,position,COALESCE(project_id,0) FROM board_columns ORDER BY id FOR UPDATE")
}

// listOrderedColumns lists the columns of every project. project_id is NULL until
// InitializeColumnProjects has run, and reads as 0.
func listOrderedColumns(ctx context.Context, tx *sql.Tx) ([]Column, error) {
	return queryColumns(ctx, tx, "SELECT id,name,position,COALESCE(project_id,0) FROM board_columns ORDER BY position,id")
}

func queryColumns(ctx context.Context, tx *sql.Tx, query string) ([]Column, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := []Column{}
	for rows.Next() {
		var c Column
		if err := rows.Scan(&c.ID, &c.Name, &c.Position, &c.ProjectID); err != nil {
			return nil, err
		}
		cols = append(cols, newColumn(c.ProjectID, c.ID, c.Name, c.Position))
	}
	return cols, rows.Err()
}

func sameColumnIDSet(existing projectColumns, requested []int64) bool {
	if len(existing) != len(requested) {
		return false
	}
	known := make(map[int64]struct{}, len(existing))
	for _, c := range existing {
		known[c.ID] = struct{}{}
	}
	for _, colID := range requested {
		if _, ok := known[colID]; !ok {
			return false
		}
	}
	return true
}
