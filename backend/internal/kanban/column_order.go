package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
)

func (r MySQLRepository) ReorderColumns(ctx context.Context, columnIDs []int64) ([]Column, error) {
	return r.ReorderProjectColumns(ctx, 0, columnIDs)
}

func (r MySQLRepository) ReorderProjectColumns(ctx context.Context, pid int64, columnIDs []int64) ([]Column, error) {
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
	if pid != 0 {
		projects, err := listProjects(ctx, tx)
		if err != nil {
			return nil, err
		}
		if !projectIDExists(projects, pid) {
			return nil, ErrProject
		}
		columnIDs, err = mergeVisibleOrder(existing, columnIDs, pid)
		if err != nil {
			return nil, err
		}
	} else if !sameColumnIDSet(existing, columnIDs) {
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
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if pid != 0 {
		cols = visibleColumns(cols, pid)
	}
	return cols, nil
}

func lockColumnRows(ctx context.Context, tx *sql.Tx) ([]Column, error) {
	return queryColumns(ctx, tx, "SELECT id,name,position,project_ids FROM board_columns ORDER BY id FOR UPDATE")
}

func listOrderedColumns(ctx context.Context, tx *sql.Tx) ([]Column, error) {
	return queryColumns(ctx, tx, "SELECT id,name,position,project_ids FROM board_columns ORDER BY position,id")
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
		var raw []byte
		if err := rows.Scan(&c.ID, &c.Name, &c.Position, &raw); err != nil {
			return nil, err
		}
		if raw != nil {
			if err := json.Unmarshal(raw, &c.ProjectIDs); err != nil {
				return nil, err
			}
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func sameColumnIDSet(existing []Column, requested []int64) bool {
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

// The locking read is in ID order. Restore display order before filling only visible slots.
func mergeVisibleOrder(cols []Column, ids []int64, pid int64) ([]int64, error) {
	if !sameColumnIDSet(visibleColumns(cols, pid), ids) {
		return nil, ErrColumnMismatch
	}
	slices.SortStableFunc(cols, func(a, b Column) int { return a.Position - b.Position })
	out := make([]int64, len(cols))
	for i, c := range cols {
		out[i] = c.ID
		if c.allows(pid) {
			out[i] = ids[0]
			ids = ids[1:]
		}
	}
	return out, nil
}
