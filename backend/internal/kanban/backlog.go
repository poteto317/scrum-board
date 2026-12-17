package kanban

import (
	"context"
	"database/sql"
	"sort"
)

func (r MySQLRepository) Backlog(ctx context.Context) ([]Item, error) {
	return r.loadBacklog(ctx, 0)
}

func (r MySQLRepository) BacklogForProject(ctx context.Context, projectID int64) ([]Item, error) {
	if projectID <= 0 {
		return nil, ErrProject
	}
	return r.loadBacklog(ctx, projectID)
}

func (r MySQLRepository) loadBacklog(ctx context.Context, itemProjectID int64) ([]Item, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rawSettings, err := loadBoardSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	projects, err := listProjects(ctx, tx)
	if err != nil {
		return nil, err
	}
	active := resolveActiveProjectID(rawSettings.ActiveProjectID, projects)
	scope, err := resolveItemListScope(active, itemProjectID, projects)
	if err != nil {
		return nil, err
	}
	cards, err := listBacklogCards(ctx, tx, scope)
	if err != nil {
		return nil, err
	}
	return cards, tx.Commit()
}

// BacklogOrder returns id + ACL columns of the active project's living backlog cards, ordered like Backlog.
func (r MySQLRepository) BacklogOrder(ctx context.Context) ([]Item, error) {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	active, err := resolvedActiveProjectID(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, view_access, edit_access, created_by_user_id FROM items WHERE project_id=? AND deleted_at IS NULL AND archived_at IS NULL ORDER BY backlog_position,id", active)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		var creator sql.NullInt64
		if err = rows.Scan(&it.ID, &it.ViewAccess, &it.EditAccess, &creator); err != nil {
			return nil, err
		}
		if creator.Valid {
			id := creator.Int64
			it.CreatedByUserID = &id
		}
		out = append(out, it)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// ReorderBacklog applies the full ordering and returns only the cards whose position changed.
//
// Lock design (card #316): the all-columns lock is taken first, as every writer of card position or
// membership does (see lockColumnRows), so the project's card set cannot change under us. After that
// the positions are read with a plain SELECT and only the changed rows are UPDATEd, which row-locks just
// those rows (in ascending id order, see sortAssignmentsByID). Rows that do not move are never locked, so an
// unrelated title/description edit or ACL change on an unmoved card does not wait for a reorder.
//
// The one writer that does not take the all-columns lock yet writes backlog_position is UpdateItem's
// title/description-only path: it row-locks first and then writes back the position it read after the
// lock. Do not add a plain SELECT of these rows before that row lock, and do not take row locks here
// before the UPDATE: either would let a stale position overwrite this reorder.
func (r MySQLRepository) ReorderBacklog(ctx context.Context, cardIDs []int64) ([]Item, error) {
	if err := validateBacklogOrder(cardIDs); err != nil {
		return nil, err
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = lockColumnRows(ctx, tx); err != nil {
		return nil, err
	}
	noteMeasured(r.measure.backlog)
	active, err := resolvedActiveProjectID(ctx, tx)
	if err != nil {
		return nil, err
	}
	noteMeasured(r.measure.backlog)
	current, err := readBacklogPositions(ctx, tx, active)
	if err != nil {
		return nil, err
	}
	noteMeasured(r.measure.backlog)
	changed, err := planBacklogReorder(current, cardIDs)
	if err != nil {
		return nil, err
	}
	if len(changed) == 0 {
		return []Item{}, tx.Commit()
	}
	if err = execBacklogReorderBatch(ctx, tx, changed, r.measure.backlog); err != nil {
		return nil, err
	}
	cards, err := listBacklogCardsByIDs(ctx, tx, active, assignmentIDs(changed))
	if err != nil {
		return nil, err
	}
	noteMeasured(r.measure.backlog)
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return cards, nil
}

func nextBacklogPosition(ctx context.Context, tx *sql.Tx, projectID int64) (int, error) {
	ids, err := lockProjectCards(ctx, tx, projectID)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	var maxPos int
	err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(backlog_position), -1) FROM items WHERE project_id=? AND deleted_at IS NULL AND archived_at IS NULL", projectID).Scan(&maxPos)
	if err != nil {
		return 0, err
	}
	return maxPos + 1, nil
}

type backlogPositionAssign struct {
	ID       int64
	Position int
}

// readBacklogPositions reads id → backlog_position of the project's living cards without locking them.
func readBacklogPositions(ctx context.Context, tx *sql.Tx, projectID int64) (map[int64]int, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id, backlog_position FROM items WHERE project_id=? AND deleted_at IS NULL AND archived_at IS NULL", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]int)
	for rows.Next() {
		var id int64
		var pos int
		if err = rows.Scan(&id, &pos); err != nil {
			return nil, err
		}
		out[id] = pos
	}
	return out, rows.Err()
}

// planBacklogReorder decides, from the positions just read, which cards the requested order moves. It is pure:
// ErrBacklogMismatch when the request is not exactly the project's card set, otherwise the assignments to write,
// ascending by id (see sortAssignmentsByID).
func planBacklogReorder(current map[int64]int, cardIDs []int64) ([]backlogPositionAssign, error) {
	if !sameItemIDSet(backlogPositionIDs(current), cardIDs) {
		return nil, ErrBacklogMismatch
	}
	return sortAssignmentsByID(changedBacklogAssignments(current, cardIDs)), nil
}

func assignmentIDs(rows []backlogPositionAssign) []int64 {
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	return ids
}

func backlogPositionIDs(positions map[int64]int) []int64 {
	ids := make([]int64, 0, len(positions))
	for id := range positions {
		ids = append(ids, id)
	}
	return ids
}

// sortAssignmentsByID orders assignments by ascending id. The reorder UPDATE row-locks its targets, and every
// other writer that row-locks several cards does so in ascending id, so a fixed order keeps lock waits acyclic.
func sortAssignmentsByID(rows []backlogPositionAssign) []backlogPositionAssign {
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

func changedBacklogAssignments(current map[int64]int, cardIDs []int64) []backlogPositionAssign {
	changed := make([]backlogPositionAssign, 0, len(cardIDs))
	for pos, id := range cardIDs {
		if cur, ok := current[id]; !ok || cur != pos {
			changed = append(changed, backlogPositionAssign{ID: id, Position: pos})
		}
	}
	return changed
}

func buildBacklogReorderBatchSQL(rows []backlogPositionAssign) (string, []any) {
	ids := make([]int64, len(rows))
	values := make([]int, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
		values[i] = row.Position
	}
	return buildIntCaseColumnUpdateSQL("backlog_position", ids, values)
}

func execBacklogReorderBatch(ctx context.Context, tx *sql.Tx, rows []backlogPositionAssign, measure func()) error {
	if len(rows) == 0 {
		return nil
	}
	query, args := buildBacklogReorderBatchSQL(rows)
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	noteMeasured(measure)
	return nil
}

func lockProjectCards(ctx context.Context, tx *sql.Tx, projectID int64) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM items WHERE project_id=? AND deleted_at IS NULL AND archived_at IS NULL ORDER BY id FOR UPDATE", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func lockAllCards(ctx context.Context, tx *sql.Tx) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM items ORDER BY id FOR UPDATE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// listBacklogCards は一覧の形（board と同じ短い description。boardCardListFields）で返す。
// 応答にだけ使い、書き戻しには使わない。
func listBacklogCards(ctx context.Context, tx *sql.Tx, projectID int64) ([]Item, error) {
	return queryBacklogCards(ctx, tx, "", []any{projectID})
}

// listBacklogCardsByIDs is listBacklogCards limited to the given ids (still ordered by backlog position).
func listBacklogCardsByIDs(ctx context.Context, tx *sql.Tx, projectID int64, ids []int64) ([]Item, error) {
	if len(ids) == 0 {
		return []Item{}, nil
	}
	args := append([]any{projectID}, int64Args(ids)...)
	return queryBacklogCards(ctx, tx, " AND c.id IN ("+placeholders(len(ids))+")", args)
}

func queryBacklogCards(ctx context.Context, tx *sql.Tx, extraWhere string, args []any) ([]Item, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+boardCardListFields+numberedCards+" WHERE c.project_id=? AND c.deleted_at IS NULL AND c.archived_at IS NULL"+extraWhere+" ORDER BY c.backlog_position,c.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := []Item{}
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		cards = append(cards, c)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = attachPRURLs(ctx, tx, cards); err != nil {
		return nil, err
	}
	if err = attachRelatedItems(ctx, tx, cards); err != nil {
		return nil, err
	}
	if err = attachLabels(ctx, tx, cards); err != nil {
		return nil, err
	}
	return cards, nil
}

func sameItemIDSet(existing, requested []int64) bool {
	if len(existing) != len(requested) {
		return false
	}
	known := make(map[int64]struct{}, len(existing))
	for _, id := range existing {
		known[id] = struct{}{}
	}
	for _, id := range requested {
		if _, ok := known[id]; !ok {
			return false
		}
	}
	return true
}
