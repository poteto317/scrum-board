package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

var (
	errColumnScope    = errors.New("invalid column scope")
	errColumnInUse    = errors.New("column in use outside scope")
	errProjectInScope = errors.New("project referenced by column")
)

func (c Column) allows(pid int64) bool {
	return len(c.ProjectIDs) == 0 || slices.Contains(c.ProjectIDs, pid)
}

func visibleColumns(cols []Column, pid int64) []Column {
	out := make([]Column, 0, len(cols))
	for _, c := range cols {
		if c.allows(pid) {
			out = append(out, c)
		}
	}
	return out
}

func validateColumnProject(cols []Column, id, pid int64) error {
	for _, c := range cols {
		if c.ID == id {
			if !c.allows(pid) {
				return errColumnScope
			}
			return nil
		}
	}
	return ErrColumn
}

func validScope(ids []int64) bool {
	if ids == nil {
		return false
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// Column locks serialize scope changes with item moves, project deletion and rule writes.
// Check all references, including archived and deleted items, before narrowing visibility.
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

func (r MySQLRepository) SetColumnProjects(ctx context.Context, id int64, ids []int64) (Column, error) {
	if !validScope(ids) {
		return Column{}, errColumnScope
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Column{}, err
	}
	defer tx.Rollback()
	cols, err := lockColumnRows(ctx, tx)
	if err != nil {
		return Column{}, err
	}
	i := slices.IndexFunc(cols, func(c Column) bool { return c.ID == id })
	if i < 0 {
		return Column{}, ErrColumn
	}
	col := cols[i]
	if col.Name == todoColumnName && len(ids) > 0 {
		return Column{}, errColumnScope
	}
	projects, err := listProjects(ctx, tx)
	if err != nil {
		return Column{}, err
	}
	for _, pid := range ids {
		if !projectIDExists(projects, pid) {
			return Column{}, ErrProject
		}
	}
	if err = checkColumnUsage(ctx, tx, id, ids); err != nil {
		return Column{}, err
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return Column{}, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE board_columns SET project_ids=? WHERE id=?", string(data), id); err != nil {
		return Column{}, err
	}
	col.ProjectIDs = ids
	return col, tx.Commit()
}
