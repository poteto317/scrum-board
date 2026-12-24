package kanban

import (
	"context"
	"database/sql"
	"slices"
)

// attachLabels sets Labels (id ASC) on every item; items without labels get an empty slice.
// A label of another project, which an older server may have attached or left on the item, is not shown.
func attachLabels(ctx context.Context, q queryable, items []Item) error {
	for i := range items {
		if items[i].Labels == nil {
			items[i].Labels = []Label{}
		}
	}
	if len(items) == 0 {
		return nil
	}
	ids := make([]any, len(items))
	index := make(map[int64]int, len(items))
	for i, it := range items {
		ids[i] = it.ID
		index[it.ID] = i
	}
	rows, err := q.QueryContext(ctx, `SELECT il.item_id, l.id, l.project_id, l.name, l.color
FROM item_labels il JOIN items c ON c.id=il.item_id JOIN labels l ON l.id=il.label_id AND l.project_id=c.project_id
WHERE il.item_id IN (`+placeholders(len(items))+`) ORDER BY il.item_id, l.id`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var itemID int64
		var l Label
		if err := rows.Scan(&itemID, &l.ID, &l.ProjectID, &l.Name, &l.Color); err != nil {
			return err
		}
		if i, ok := index[itemID]; ok {
			items[i].Labels = append(items[i].Labels, l)
		}
	}
	return rows.Err()
}

func attachLabel(ctx context.Context, q queryable, c *Item) error {
	items := []Item{*c}
	if err := attachLabels(ctx, q, items); err != nil {
		return err
	}
	*c = items[0]
	return nil
}

const labelCols = `id, project_id, name, color`

func scanLabel(s scanner) (Label, error) {
	var l Label
	err := s.Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color)
	return l, err
}

func queryLabels(ctx context.Context, q queryable, query string, args ...any) ([]Label, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Label{}
	for rows.Next() {
		l, err := scanLabel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r MySQLRepository) ListLabels(ctx context.Context, projectID int64) ([]Label, error) {
	if !projectAccessFrom(ctx).allows(projectID) {
		return []Label{}, nil
	}
	return queryLabels(ctx, r.DB, `SELECT `+labelCols+` FROM labels WHERE project_id=? ORDER BY id`, projectID)
}

func (r MySQLRepository) ListUsableLabels(ctx context.Context) ([]Label, error) {
	labels, err := queryLabels(ctx, r.DB, `SELECT `+labelCols+` FROM labels ORDER BY id`)
	if err != nil {
		return nil, err
	}
	access := projectAccessFrom(ctx)
	return slices.DeleteFunc(labels, func(l Label) bool { return !access.allows(l.ProjectID) }), nil
}

// CreateLabel serializes on board_columns before reading labels so concurrent inserts into a
// project without labels do not take compatible gap locks and deadlock; the unique
// (project_id, name_key) decides duplicates (L-862).
func (r MySQLRepository) CreateLabel(ctx context.Context, projectID int64, in LabelInput) (Label, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Label{}, err
	}
	defer tx.Rollback()
	if _, err = lockColumnRows(ctx, tx); err != nil {
		return Label{}, err
	}
	projects, err := listProjects(ctx, tx)
	if err != nil {
		return Label{}, err
	}
	if !projectIDExists(projects, projectID) {
		return Label{}, ErrProject
	}
	labels, err := projectLabelsForUpdateTx(ctx, tx, projectID)
	if err != nil {
		return Label{}, err
	}
	if len(labels) >= MaxProjectLabels {
		return Label{}, ErrLabelLimit
	}
	created, err := insertLabelTx(ctx, tx, projectID, in)
	if err != nil {
		return Label{}, err
	}
	return created, tx.Commit()
}

func projectLabelsForUpdateTx(ctx context.Context, tx *sql.Tx, projectID int64) ([]Label, error) {
	return queryLabels(ctx, tx, `SELECT `+labelCols+` FROM labels WHERE project_id=? ORDER BY id FOR UPDATE`, projectID)
}

func insertLabelTx(ctx context.Context, tx *sql.Tx, projectID int64, in LabelInput) (Label, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO labels(project_id, name, name_key, color) VALUES(?,?,?,?)`, projectID, in.Name, LabelNameKey(in.Name), in.Color)
	if err != nil {
		return Label{}, dbError(err)
	}
	id, err := res.LastInsertId()
	return Label{ID: id, ProjectID: projectID, Name: in.Name, Color: in.Color}, err
}

// usableLabelForUpdateTx locks the label. One of a project the caller may not use is ErrNotFound,
// like a label that does not exist.
func usableLabelForUpdateTx(ctx context.Context, tx *sql.Tx, id int64) (Label, error) {
	l, err := scanLabel(tx.QueryRowContext(ctx, `SELECT `+labelCols+` FROM labels WHERE id=? FOR UPDATE`, id))
	if err != nil {
		return Label{}, dbError(err)
	}
	if !projectAccessFrom(ctx).allows(l.ProjectID) {
		return Label{}, ErrNotFound
	}
	return l, nil
}

// UpdateLabel queues on the all-columns lock first, like every other writer of labels and
// item_labels: taking label rows and their index in another order than an item update would deadlock.
func (r MySQLRepository) UpdateLabel(ctx context.Context, id int64, p LabelPatch) (Label, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Label{}, err
	}
	defer tx.Rollback()
	if _, err = lockColumnRows(ctx, tx); err != nil {
		return Label{}, err
	}
	cur, err := usableLabelForUpdateTx(ctx, tx, id)
	if err != nil {
		return Label{}, err
	}
	if p.Name != nil {
		cur.Name = *p.Name
	}
	if p.Color != nil {
		cur.Color = *p.Color
	}
	if _, err = tx.ExecContext(ctx, `UPDATE labels SET name=?, name_key=?, color=? WHERE id=?`, cur.Name, LabelNameKey(cur.Name), cur.Color, id); err != nil {
		return Label{}, dbError(err)
	}
	if err = tx.Commit(); err != nil {
		return Label{}, err
	}
	return cur, nil
}

// DeleteLabel queues on the all-columns lock first, like every other writer of labels and
// item_labels: taking label rows and their index in another order than an item update would deadlock.
func (r MySQLRepository) DeleteLabel(ctx context.Context, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = lockColumnRows(ctx, tx); err != nil {
		return err
	}
	if _, err = usableLabelForUpdateTx(ctx, tx, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM labels WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// knownLabelIDs is the set of label ids of the project.
func knownLabelIDs(ctx context.Context, q queryable, projectID int64) (map[int64]struct{}, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM labels WHERE project_id=?`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]struct{}{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = struct{}{}
	}
	return out, rows.Err()
}

// verifyLabelsForShareTx checks with FOR SHARE, before item_labels is changed, that every id is a label
// of the project, so all item-label writes lock labels -> item_labels (matching DeleteLabel).
func verifyLabelsForShareTx(ctx context.Context, tx *sql.Tx, projectID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM labels WHERE project_id=? AND id IN (`+placeholders(len(ids))+`) FOR SHARE`, append([]any{projectID}, int64Args(ids)...)...)
	if err != nil {
		return err
	}
	found := 0
	for rows.Next() {
		found++
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if found != len(ids) {
		return ErrUnknownLabel
	}
	return nil
}

func insertItemLabelsRowsTx(ctx context.Context, tx *sql.Tx, itemID int64, ids []int64) error {
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO item_labels(item_id, label_id) VALUES(?,?)`, itemID, id); err != nil {
			return dbError(err)
		}
	}
	return nil
}

// insertItemLabelsTx verifies every label is one of the item's project (FOR SHARE) and inserts rows for a newly created item.
// Separating insert from replace avoids an unnecessary DELETE gap lock on concurrent POST /api/items.
func insertItemLabelsTx(ctx context.Context, tx *sql.Tx, itemID, projectID int64, labelIDs []int64) error {
	ids := dedupeInt64s(labelIDs)
	if len(ids) == 0 {
		return nil
	}
	if err := verifyLabelsForShareTx(ctx, tx, projectID, ids); err != nil {
		return err
	}
	return insertItemLabelsRowsTx(ctx, tx, itemID, ids)
}

// replaceItemLabelsTx replaces the item's labels by labels of projectID, the item's project, inside
// tx. The caller has locked the item row. The labels are verified (FOR SHARE) before the DELETE, so
// the lock order stays board_columns -> items -> labels -> item_labels and never deadlocks with
// DeleteLabel.
func replaceItemLabelsTx(ctx context.Context, tx *sql.Tx, itemID, projectID int64, labelIDs []int64) error {
	ids := dedupeInt64s(labelIDs)
	if err := verifyLabelsForShareTx(ctx, tx, projectID, ids); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM item_labels WHERE item_id=?`, itemID); err != nil {
		return err
	}
	return insertItemLabelsRowsTx(ctx, tx, itemID, ids)
}

// moveItemLabelsTx gives an item that has moved to projectID the labels of the same names there, and
// creates those the project lacks. The caller holds the all-columns lock and the item row.
func moveItemLabelsTx(ctx context.Context, tx *sql.Tx, itemID, projectID int64) error {
	// Whatever project they belong to: a label that an older server left on the item is not shown,
	// but dropping it here would lose it.
	attached, err := queryLabels(ctx, tx, `SELECT `+labelCols+`
FROM item_labels il JOIN labels l ON l.id=il.label_id WHERE il.item_id=? ORDER BY l.id`, itemID)
	if err != nil || len(attached) == 0 {
		return err
	}
	there, err := projectLabelsForUpdateTx(ctx, tx, projectID)
	if err != nil {
		return err
	}
	ids, missing, err := planLabelMove(attached, there)
	if err != nil {
		return err
	}
	for _, in := range missing {
		created, err := insertLabelTx(ctx, tx, projectID, in)
		if err != nil {
			return err
		}
		ids = append(ids, created.ID)
	}
	return replaceItemLabelsTx(ctx, tx, itemID, projectID, ids)
}
