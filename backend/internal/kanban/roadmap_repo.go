package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)


const roadmapNodeSelectCols = `id, project_id, title, description, position, canvas_x, canvas_y, parent_id, verified_at, created_at, updated_at`

func scanRoadmapNodeRecord(scanner interface {
	Scan(dest ...any) error
}) (RoadmapNodeRecord, error) {
	var n RoadmapNodeRecord
	var verified sql.NullTime
	var parent sql.NullInt64
	err := scanner.Scan(
		&n.ID, &n.ProjectID, &n.Title, &n.Description, &n.Position,
		&n.CanvasX, &n.CanvasY, &parent, &verified, &n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	if verified.Valid {
		t := verified.Time
		n.VerifiedAt = &t
	}
	if parent.Valid {
		pid := parent.Int64
		n.ParentID = &pid
	}
	return n, nil
}

func (r MySQLRepository) ListRoadmapNodes(ctx context.Context, projectID int64) ([]RoadmapNodeRecord, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT `+roadmapNodeSelectCols+`
FROM roadmap_nodes WHERE project_id=? ORDER BY position ASC, id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []RoadmapNodeRecord
	for rows.Next() {
		n, err := scanRoadmapNodeRecord(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, n)
	}
	return list, rows.Err()
}

func (r MySQLRepository) GetRoadmapNode(ctx context.Context, projectID, id int64) (RoadmapNodeRecord, error) {
	row := r.DB.QueryRowContext(ctx, `
SELECT `+roadmapNodeSelectCols+`
FROM roadmap_nodes WHERE id=? AND project_id=?`, id, projectID)
	n, err := scanRoadmapNodeRecord(row)
	if err != nil {
		return RoadmapNodeRecord{}, dbError(err)
	}
	return n, nil
}

func (r MySQLRepository) CreateRoadmapNode(ctx context.Context, projectID int64, in RoadmapNodeInput) (RoadmapNodeRecord, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	defer tx.Rollback()
	if err = ensureProjectExistsTx(ctx, tx, projectID); err != nil {
		return RoadmapNodeRecord{}, err
	}
	var position int
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(position), -1) + 1 FROM roadmap_nodes WHERE project_id=?", projectID).Scan(&position); err != nil {
		return RoadmapNodeRecord{}, err
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO roadmap_nodes(project_id, title, description, position) VALUES(?,?,?,?)`,
		projectID, in.Title, in.Description, position)
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	if err = tx.Commit(); err != nil {
		return RoadmapNodeRecord{}, err
	}
	return r.GetRoadmapNode(ctx, projectID, id)
}

func (r MySQLRepository) UpdateRoadmapNode(ctx context.Context, projectID, id int64, p RoadmapNodePatch) (RoadmapNodeRecord, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	defer tx.Rollback()
	current, err := scanRoadmapNodeRecord(tx.QueryRowContext(ctx, `
SELECT `+roadmapNodeSelectCols+`
FROM roadmap_nodes WHERE id=? AND project_id=? FOR UPDATE`, id, projectID))
	if err != nil {
		return RoadmapNodeRecord{}, dbError(err)
	}
	changed := false
	if p.Title != nil {
		current.Title = *p.Title
		changed = true
	}
	if p.Description != nil {
		current.Description = *p.Description
		changed = true
	}
	if p.Position != nil {
		current.Position = *p.Position
		changed = true
	}
	if p.CanvasX != nil {
		current.CanvasX = *p.CanvasX
		changed = true
	}
	if p.CanvasY != nil {
		current.CanvasY = *p.CanvasY
		changed = true
	}
	if p.ClearParent {
		current.ParentID = nil
		changed = true
	} else if p.ParentID != nil {
		if err = validateRoadmapParentTx(ctx, tx, projectID, id, *p.ParentID); err != nil {
			return RoadmapNodeRecord{}, err
		}
		pid := *p.ParentID
		current.ParentID = &pid
		changed = true
	}
	if changed {
		var parent sql.NullInt64
		if current.ParentID != nil {
			parent = sql.NullInt64{Int64: *current.ParentID, Valid: true}
		}
		if _, err = tx.ExecContext(ctx, `
UPDATE roadmap_nodes SET title=?, description=?, position=?, canvas_x=?, canvas_y=?, parent_id=? WHERE id=? AND project_id=?`,
			current.Title, current.Description, current.Position, current.CanvasX, current.CanvasY, parent, id, projectID); err != nil {
			return RoadmapNodeRecord{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return RoadmapNodeRecord{}, err
	}
	return r.GetRoadmapNode(ctx, projectID, id)
}

func (r MySQLRepository) DeleteRoadmapNode(ctx context.Context, projectID, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM roadmap_nodes WHERE id=? AND project_id=? FOR UPDATE", id, projectID).Scan(&locked)
	if err != nil {
		return dbError(err)
	}
	if _, err = tx.ExecContext(ctx, "UPDATE roadmap_nodes SET parent_id=NULL WHERE project_id=? AND parent_id=?", projectID, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM roadmap_node_edges WHERE project_id=? AND (from_node_id=? OR to_node_id=?)", projectID, id, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM roadmap_node_items WHERE node_id=?", id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM roadmap_nodes WHERE id=? AND project_id=?", id, projectID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (r MySQLRepository) ListRoadmapItemLinks(ctx context.Context, nodeID int64) ([]RoadmapItemLink, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT i.id, n.item_number, i.title, col.name, i.project_id,
       i.deleted_at IS NOT NULL, i.archived_at IS NOT NULL
FROM roadmap_node_items rni
JOIN items i ON i.id = rni.item_id
JOIN item_numbers n ON n.item_id = i.id AND n.project_id = i.project_id
JOIN board_columns col ON col.id = i.column_id
WHERE rni.node_id=?
ORDER BY n.item_number ASC`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var links []RoadmapItemLink
	for rows.Next() {
		var l RoadmapItemLink
		if err = rows.Scan(&l.ItemID, &l.Number, &l.Title, &l.ColumnName, &l.ProjectID, &l.Deleted, &l.Archived); err != nil {
			return nil, err
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

func (r MySQLRepository) ReplaceRoadmapNodeItems(ctx context.Context, projectID, nodeID int64, itemNumbers []int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var lockedProject int64
	err = tx.QueryRowContext(ctx, "SELECT project_id FROM roadmap_nodes WHERE id=? FOR UPDATE", nodeID).Scan(&lockedProject)
	if err != nil {
		return dbError(err)
	}
	if lockedProject != projectID {
		return ErrNotFound
	}
	itemIDs, err := resolveLivingRoadmapItemIDsTx(ctx, tx, projectID, itemNumbers)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM roadmap_node_items WHERE node_id=?", nodeID); err != nil {
		return err
	}
	for _, itemID := range itemIDs {
		if _, err = tx.ExecContext(ctx, "INSERT INTO roadmap_node_items(node_id, item_id) VALUES(?,?)", nodeID, itemID); err != nil {
			return err
		}
	}
	if err = clearRoadmapVerifiedIfNeededTx(ctx, tx, []int64{nodeID}); err != nil {
		return err
	}
	return tx.Commit()
}

func resolveLivingRoadmapItemIDsTx(ctx context.Context, tx *sql.Tx, projectID int64, numbers []int64) ([]int64, error) {
	if len(numbers) == 0 {
		return []int64{}, nil
	}
	seen := map[int64]struct{}{}
	ids := make([]int64, 0, len(numbers))
	for _, num := range numbers {
		if num <= 0 {
			return nil, ErrRoadmapItem
		}
		if _, dup := seen[num]; dup {
			return nil, ErrRoadmapItem
		}
		seen[num] = struct{}{}
		var itemID int64
		err := tx.QueryRowContext(ctx, `
SELECT i.id FROM items i
JOIN item_numbers n ON n.item_id = i.id AND n.project_id = i.project_id
WHERE n.project_id=? AND n.item_number=?
  AND i.project_id=? AND i.deleted_at IS NULL AND i.archived_at IS NULL`,
			projectID, num, projectID).Scan(&itemID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRoadmapItem
		}
		if err != nil {
			return nil, err
		}
		ids = append(ids, itemID)
	}
	return ids, nil
}

func (r MySQLRepository) SetRoadmapNodeVerified(ctx context.Context, projectID, nodeID int64) (RoadmapNodeRecord, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	defer tx.Rollback()
	if _, err := scanRoadmapNodeRecord(tx.QueryRowContext(ctx, `
SELECT `+roadmapNodeSelectCols+`
FROM roadmap_nodes WHERE id=? AND project_id=? FOR UPDATE`, nodeID, projectID)); err != nil {
		return RoadmapNodeRecord{}, dbError(err)
	}
	links, err := listRoadmapItemLinksTx(ctx, tx, nodeID)
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	if len(links) == 0 || !objectiveRoadmapLinksDone(links) {
		return RoadmapNodeRecord{}, ErrRoadmapVerify
	}
	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, "UPDATE roadmap_nodes SET verified_at=? WHERE id=? AND project_id=?", now, nodeID, projectID); err != nil {
		return RoadmapNodeRecord{}, err
	}
	if err = tx.Commit(); err != nil {
		return RoadmapNodeRecord{}, err
	}
	return r.GetRoadmapNode(ctx, projectID, nodeID)
}

func (r MySQLRepository) ClearRoadmapNodeVerified(ctx context.Context, projectID, nodeID int64) (RoadmapNodeRecord, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	defer tx.Rollback()
	var locked int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM roadmap_nodes WHERE id=? AND project_id=? FOR UPDATE", nodeID, projectID).Scan(&locked)
	if err != nil {
		return RoadmapNodeRecord{}, dbError(err)
	}
	if _, err = tx.ExecContext(ctx, "UPDATE roadmap_nodes SET verified_at=NULL WHERE id=? AND project_id=?", nodeID, projectID); err != nil {
		return RoadmapNodeRecord{}, err
	}
	if err = tx.Commit(); err != nil {
		return RoadmapNodeRecord{}, err
	}
	return r.GetRoadmapNode(ctx, projectID, nodeID)
}

func listRoadmapItemLinksTx(ctx context.Context, tx *sql.Tx, nodeID int64) ([]RoadmapItemLink, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT i.id, n.item_number, i.title, col.name, i.project_id,
       i.deleted_at IS NOT NULL, i.archived_at IS NOT NULL
FROM roadmap_node_items rni
JOIN items i ON i.id = rni.item_id
JOIN item_numbers n ON n.item_id = i.id AND n.project_id = i.project_id
JOIN board_columns col ON col.id = i.column_id
WHERE rni.node_id=?
ORDER BY n.item_number ASC`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var links []RoadmapItemLink
	for rows.Next() {
		var l RoadmapItemLink
		if err = rows.Scan(&l.ItemID, &l.Number, &l.Title, &l.ColumnName, &l.ProjectID, &l.Deleted, &l.Archived); err != nil {
			return nil, err
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

func objectiveRoadmapLinksDone(links []RoadmapItemLink) bool {
	if len(links) == 0 {
		return false
	}
	inputs := make([]RoadmapStatusInput, 0, len(links))
	for _, l := range links {
		inputs = append(inputs, RoadmapStatusInput{
			HasLink:       true,
			Trashed:       l.Deleted,
			Archived:      l.Archived,
			ColumnName:    l.ColumnName,
			CountsForDone: true,
		})
	}
	return ObjectiveRoadmapItemsDone(inputs)
}

func clearRoadmapVerifiedIfNeededTx(ctx context.Context, tx *sql.Tx, nodeIDs []int64) error {
	for _, nodeID := range nodeIDs {
		var verified sql.NullTime
		err := tx.QueryRowContext(ctx, "SELECT verified_at FROM roadmap_nodes WHERE id=? FOR UPDATE", nodeID).Scan(&verified)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if !verified.Valid {
			continue
		}
		links, err := listRoadmapItemLinksTx(ctx, tx, nodeID)
		if err != nil {
			return err
		}
		if !objectiveRoadmapLinksDone(links) {
			if _, err = tx.ExecContext(ctx, "UPDATE roadmap_nodes SET verified_at=NULL WHERE id=?", nodeID); err != nil {
				return err
			}
		}
	}
	return nil
}

func clearRoadmapVerifiedForItemIDsTx(ctx context.Context, tx *sql.Tx, itemIDs []int64) error {
	if len(itemIDs) == 0 {
		return nil
	}
	placeholders := make([]string, len(itemIDs))
	args := make([]any, len(itemIDs))
	for i, id := range itemIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	query := fmt.Sprintf(`SELECT DISTINCT node_id FROM roadmap_node_items WHERE item_id IN (%s)`, joinPlaceholders(placeholders))
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	var nodeIDs []int64
	for rows.Next() {
		var nodeID int64
		if err = rows.Scan(&nodeID); err != nil {
			rows.Close()
			return err
		}
		nodeIDs = append(nodeIDs, nodeID)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	return clearRoadmapVerifiedIfNeededTx(ctx, tx, nodeIDs)
}

func deleteRoadmapLinksForItemIDsTx(ctx context.Context, tx *sql.Tx, itemIDs []int64) error {
	if len(itemIDs) == 0 {
		return nil
	}
	if err := clearRoadmapVerifiedForItemIDsTx(ctx, tx, itemIDs); err != nil {
		return err
	}
	placeholders := make([]string, len(itemIDs))
	args := make([]any, len(itemIDs))
	for i, id := range itemIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	query := fmt.Sprintf("DELETE FROM roadmap_node_items WHERE item_id IN (%s)", joinPlaceholders(placeholders))
	_, err := tx.ExecContext(ctx, query, args...)
	return err
}

func joinPlaceholders(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ","
		}
		out += p
	}
	return out
}

// ClearRoadmapVerifiedIfNeededForItems re-evaluates verified_at for nodes touching these items.
func (r MySQLRepository) ClearRoadmapVerifiedIfNeededForItems(ctx context.Context, itemIDs []int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = clearRoadmapVerifiedForItemIDsTx(ctx, tx, itemIDs); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteRoadmapLinksForItem removes associations when an item is removed; call inside item delete tx when possible.
func deleteRoadmapLinksForItemInTx(ctx context.Context, tx *sql.Tx, itemID int64) error {
	return deleteRoadmapLinksForItemIDsTx(ctx, tx, []int64{itemID})
}

func deleteRoadmapForProjectTx(ctx context.Context, tx *sql.Tx, projectID int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM roadmap_node_edges WHERE project_id=?`, projectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
DELETE rni FROM roadmap_node_items rni
JOIN roadmap_nodes rn ON rn.id = rni.node_id WHERE rn.project_id=?`, projectID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM roadmap_nodes WHERE project_id=?`, projectID)
	return err
}

func validateRoadmapParentTx(ctx context.Context, tx *sql.Tx, projectID, nodeID, parentID int64) error {
	if parentID == nodeID {
		return ErrRoadmapParent
	}
	parent, err := scanRoadmapNodeRecord(tx.QueryRowContext(ctx, `
SELECT `+roadmapNodeSelectCols+`
FROM roadmap_nodes WHERE id=? AND project_id=? FOR UPDATE`, parentID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRoadmapParent
	}
	if err != nil {
		return err
	}
	if parent.ParentID != nil {
		return ErrRoadmapParent
	}
	var childCount int
	if err = tx.QueryRowContext(ctx, `
SELECT COUNT(*) FROM roadmap_nodes WHERE project_id=? AND parent_id=?`, projectID, nodeID).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return ErrRoadmapParent
	}
	return nil
}

func (r MySQLRepository) ListRoadmapEdges(ctx context.Context, projectID int64) ([]RoadmapNodeEdge, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT id, from_node_id, to_node_id FROM roadmap_node_edges
WHERE project_id=? ORDER BY id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []RoadmapNodeEdge
	for rows.Next() {
		var e RoadmapNodeEdge
		if err = rows.Scan(&e.ID, &e.FromNodeID, &e.ToNodeID); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func (r MySQLRepository) ReplaceRoadmapEdges(ctx context.Context, projectID int64, inputs []RoadmapEdgeInput) ([]RoadmapNodeEdge, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = ensureProjectExistsTx(ctx, tx, projectID); err != nil {
		return nil, err
	}
	nodeIDs, err := roadmapNodeIDsForProjectTx(ctx, tx, projectID)
	if err != nil {
		return nil, err
	}
	if err = validateRoadmapEdgeInputs(inputs, nodeIDs); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM roadmap_node_edges WHERE project_id=?`, projectID); err != nil {
		return nil, err
	}
	for _, in := range inputs {
		if _, err = tx.ExecContext(ctx, `
INSERT INTO roadmap_node_edges(project_id, from_node_id, to_node_id) VALUES(?,?,?)`,
			projectID, in.FromNodeID, in.ToNodeID); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return r.ListRoadmapEdges(ctx, projectID)
}

func roadmapNodeIDsForProjectTx(ctx context.Context, tx *sql.Tx, projectID int64) (map[int64]struct{}, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM roadmap_nodes WHERE project_id=? FOR UPDATE`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[int64]struct{}{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = struct{}{}
	}
	return ids, rows.Err()
}

func validateRoadmapEdgeInputs(inputs []RoadmapEdgeInput, nodeIDs map[int64]struct{}) error {
	seen := map[string]struct{}{}
	for _, in := range inputs {
		if in.FromNodeID <= 0 || in.ToNodeID <= 0 {
			return ErrRoadmapEdge
		}
		if in.FromNodeID == in.ToNodeID {
			return ErrRoadmapEdge
		}
		if _, ok := nodeIDs[in.FromNodeID]; !ok {
			return ErrRoadmapEdge
		}
		if _, ok := nodeIDs[in.ToNodeID]; !ok {
			return ErrRoadmapEdge
		}
		key := fmt.Sprintf("%d:%d", in.FromNodeID, in.ToNodeID)
		if _, dup := seen[key]; dup {
			return ErrRoadmapEdge
		}
		seen[key] = struct{}{}
	}
	return nil
}

// ListRoadmapItemLinksForNodes is ListRoadmapItemLinks for many nodes at once, keyed by node id.
// Node ids are de-duplicated and read relatedPeerBatchSize at a time; a node without links has no key.
// Each node's links keep ListRoadmapItemLinks' order (item_number ascending).
func (r MySQLRepository) ListRoadmapItemLinksForNodes(ctx context.Context, nodeIDs []int64) (map[int64][]RoadmapItemLink, error) {
	out := make(map[int64][]RoadmapItemLink)
	ids := sortedUniqueIDs(nodeIDs)
	for start := 0; start < len(ids); start += relatedPeerBatchSize {
		end := min(start+relatedPeerBatchSize, len(ids))
		if err := r.readRoadmapItemLinkChunk(ctx, ids[start:end], out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// readRoadmapItemLinkChunk reads one chunk to the end and closes its rows before the caller starts the next one.
func (r MySQLRepository) readRoadmapItemLinkChunk(ctx context.Context, nodeIDs []int64, out map[int64][]RoadmapItemLink) error {
	placeholders := make([]string, len(nodeIDs))
	args := make([]any, len(nodeIDs))
	for i, id := range nodeIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	rows, err := r.DB.QueryContext(ctx, `
SELECT rni.node_id, i.id, n.item_number, i.title, col.name, i.project_id,
       i.deleted_at IS NOT NULL, i.archived_at IS NOT NULL
FROM roadmap_node_items rni
JOIN items i ON i.id = rni.item_id
JOIN item_numbers n ON n.item_id = i.id AND n.project_id = i.project_id
JOIN board_columns col ON col.id = i.column_id
WHERE rni.node_id IN (`+strings.Join(placeholders, ",")+`)
ORDER BY n.item_number ASC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var nodeID int64
		var l RoadmapItemLink
		if err = rows.Scan(&nodeID, &l.ItemID, &l.Number, &l.Title, &l.ColumnName, &l.ProjectID, &l.Deleted, &l.Archived); err != nil {
			return err
		}
		out[nodeID] = append(out[nodeID], l)
	}
	return rows.Err()
}
