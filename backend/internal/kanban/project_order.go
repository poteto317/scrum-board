package kanban

import (
	"context"
	"database/sql"
)

func (r MySQLRepository) ReorderProjects(ctx context.Context, projectIDs []int64) ([]Project, error) {
	if err := validateProjectOrder(projectIDs); err != nil {
		return nil, err
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := lockProjectRows(ctx, tx); err != nil {
		return nil, err
	}
	existing, err := listAllProjects(ctx, tx)
	if err != nil {
		return nil, err
	}
	order, ok := mergeProjectOrder(existing, projectIDs, projectAccessFrom(ctx))
	if !ok {
		return nil, ErrProjectMismatch
	}
	for pos, id := range order {
		if _, err := tx.ExecContext(ctx, "UPDATE projects SET position=? WHERE id=?", pos, id); err != nil {
			return nil, err
		}
	}
	projects, err := listProjects(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return projects, nil
}

func lockProjectRows(ctx context.Context, tx *sql.Tx) error {
	_, err := queryProjects(ctx, tx, `SELECT `+projectSelectCols+` FROM projects ORDER BY id FOR UPDATE`)
	return err
}

func lockProjectRowsForShare(ctx context.Context, tx *sql.Tx) error {
	_, err := queryProjects(ctx, tx, `SELECT `+projectSelectCols+` FROM projects ORDER BY id FOR SHARE`)
	return err
}

// mergeProjectOrder returns the order of all of existing (given in its current order) after the
// projects access allows are rearranged as requested. The others keep their places. It reports
// false unless requested names exactly the projects access allows.
func mergeProjectOrder(existing []Project, requested []int64, access projectAccess) ([]int64, bool) {
	if !sameProjectIDSet(access.filter(existing), requested) {
		return nil, false
	}
	order := make([]int64, 0, len(existing))
	for _, p := range existing {
		if access.allows(p.ID) {
			order = append(order, requested[0])
			requested = requested[1:]
		} else {
			order = append(order, p.ID)
		}
	}
	return order, true
}

func sameProjectIDSet(existing []Project, requested []int64) bool {
	if len(existing) != len(requested) {
		return false
	}
	known := make(map[int64]struct{}, len(existing))
	for _, p := range existing {
		known[p.ID] = struct{}{}
	}
	for _, id := range requested {
		if _, ok := known[id]; !ok {
			return false
		}
	}
	return true
}
