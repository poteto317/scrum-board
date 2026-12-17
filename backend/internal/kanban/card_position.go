package kanban

import (
	"context"
	"database/sql"
	"fmt"
)

// InitializeItemPositions adds cards.position when missing and backfills only columns
// that still have identical positions (so restart never wipes DnD order).
func (r MySQLRepository) InitializeItemPositions(ctx context.Context) error {
	var count int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'items' AND COLUMN_NAME = 'position'`).Scan(&count)
	if err != nil {
		return fmt.Errorf("check cards.position: %w", err)
	}
	if count == 0 {
		if _, err = r.DB.ExecContext(ctx, "ALTER TABLE items ADD COLUMN position INT NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("add cards.position: %w", err)
		}
	}
	if err = backfillIdenticalColumnPositions(ctx, r.DB); err != nil {
		return err
	}
	var idx int
	err = r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'items' AND INDEX_NAME = 'items_column_position'`).Scan(&idx)
	if err != nil {
		return fmt.Errorf("check items_column_position: %w", err)
	}
	if idx == 0 {
		if _, err = r.DB.ExecContext(ctx, "ALTER TABLE items ADD INDEX items_column_position (column_id, position, id)"); err != nil {
			return fmt.Errorf("add items_column_position: %w", err)
		}
	}
	return nil
}

func backfillIdenticalColumnPositions(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `
SELECT column_id FROM items
 GROUP BY column_id
HAVING COUNT(*) >= 2 AND COUNT(DISTINCT position) = 1`)
	if err != nil {
		return fmt.Errorf("list columns needing position backfill: %w", err)
	}
	defer rows.Close()
	var columnIDs []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return err
		}
		columnIDs = append(columnIDs, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, columnID := range columnIDs {
		if err = backfillColumnByCreatedAt(ctx, db, columnID); err != nil {
			return err
		}
	}
	return nil
}

// backfillColumnByCreatedAt renumbers one column by (created_at, id). The caller picked the column before this
// transaction began, so the decision is made again here, after the rows are locked: a column whose positions
// differ now (another process reordered it in between) keeps its order.
func backfillColumnByCreatedAt(ctx context.Context, db *sql.DB, columnID int64) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	cardRows, err := tx.QueryContext(ctx, "SELECT id,position FROM items WHERE column_id=? ORDER BY created_at,id FOR UPDATE", columnID)
	if err != nil {
		return err
	}
	var ids []int64
	positions := map[int]struct{}{}
	for cardRows.Next() {
		var id int64
		var position int
		if err = cardRows.Scan(&id, &position); err != nil {
			cardRows.Close()
			return err
		}
		ids = append(ids, id)
		positions[position] = struct{}{}
	}
	if err = cardRows.Err(); err != nil {
		cardRows.Close()
		return err
	}
	cardRows.Close()
	if len(ids) < 2 || len(positions) != 1 {
		return tx.Commit()
	}
	for pos, id := range ids {
		if _, err = tx.ExecContext(ctx, "UPDATE items SET position=?, updated_at=updated_at WHERE id=?", pos, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// lockExistingColumn takes the same all-columns X lock that ReorderItems takes, so every path that
// changes card membership/position (create, status move, reorder, delete) serializes on board_columns
// before touching cards.
func lockExistingColumn(ctx context.Context, tx *sql.Tx, columnID int64) error {
	cols, err := lockColumnRows(ctx, tx)
	if err != nil {
		return err
	}
	for _, c := range cols {
		if c.ID == columnID {
			return nil
		}
	}
	return ErrColumn
}

func nextCardPosition(ctx context.Context, tx *sql.Tx, columnID, projectID int64) (int, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,position FROM items WHERE column_id=? AND project_id=? AND deleted_at IS NULL AND archived_at IS NULL ORDER BY id FOR UPDATE", columnID, projectID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	maxPos := -1
	for rows.Next() {
		var id int64
		var pos int
		if err = rows.Scan(&id, &pos); err != nil {
			return 0, err
		}
		if pos > maxPos {
			maxPos = pos
		}
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	return maxPos + 1, nil
}

// nextFreeOffsetY places a new/moved card below the current max offset in a free layout.
// Empty column: 0. Non-empty: max(offset_y)+freePlacementStepY.
func nextFreeOffsetY(ctx context.Context, tx *sql.Tx, columnID, projectID int64) (int, error) {
	var max sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT MAX(offset_y) FROM items WHERE column_id=? AND project_id=? AND deleted_at IS NULL AND archived_at IS NULL", columnID, projectID).Scan(&max); err != nil {
		return 0, err
	}
	if !max.Valid {
		return 0, nil
	}
	next := int(max.Int64) + freePlacementStepY
	if next > MaxOffsetY {
		return MaxOffsetY, nil
	}
	return next, nil
}

// reassignPositionsByOffsetY renumbers positions by (offset_y, position, id)
// within each (project_id, column_id) group. Used when switching free → pack so
// pack order matches the free visual order without mixing projects (L-460).
func reassignPositionsByOffsetY(ctx context.Context, tx *sql.Tx) error {
	cols, err := listOrderedColumns(ctx, tx)
	if err != nil {
		return err
	}
	projects, err := listProjects(ctx, tx)
	if err != nil {
		return err
	}
	for _, project := range projects {
		for _, col := range cols {
			rows, err := tx.QueryContext(ctx, `
SELECT id FROM items WHERE column_id=? AND project_id=? AND deleted_at IS NULL AND archived_at IS NULL
 ORDER BY offset_y, position, id FOR UPDATE`, col.ID, project.ID)
			if err != nil {
				return err
			}
			var ids []int64
			for rows.Next() {
				var id int64
				if err = rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
			for pos, id := range ids {
				if _, err = tx.ExecContext(ctx, "UPDATE items SET position=?, updated_at=updated_at WHERE id=? AND position<>?", pos, id, pos); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func compactColumnPositions(ctx context.Context, tx *sql.Tx, columnID, projectID int64, measure func()) error {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM items WHERE column_id=? AND project_id=? AND deleted_at IS NULL AND archived_at IS NULL ORDER BY position,id FOR UPDATE", columnID, projectID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	noteMeasured(measure)
	// Closing a gap is not an edit of the remaining cards, so their updated_at stays as it was.
	return execCompactPositionBatch(ctx, tx, ids, measure)
}

func execCompactPositionBatch(ctx context.Context, tx *sql.Tx, ids []int64, measure func()) error {
	if len(ids) == 0 {
		return nil
	}
	query, args := buildCompactPositionBatchSQL(ids)
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	noteMeasured(measure)
	return nil
}

// buildCompactPositionBatchSQL densifies positions to 0..n-1 in scan order (CASE + updated_at=updated_at).
// Scan order alone defines targets, so current position need not be read (unlike backlog change-only CASE).
func buildCompactPositionBatchSQL(ids []int64) (string, []any) {
	values := make([]int, len(ids))
	for i := range ids {
		values[i] = i
	}
	return buildIntCaseColumnUpdateSQL("position", ids, values)
}

// listOrderedCards は一覧の形（説明を切り、ソリューションを空にしたもの。cardListFields）で返す。
// 応答にだけ使い、書き戻しには使わない。
func listOrderedCards(ctx context.Context, tx *sql.Tx, projectID int64) ([]Item, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+cardListFields+numberedCards+" WHERE c.project_id=? AND c.deleted_at IS NULL AND c.archived_at IS NULL ORDER BY c.position,c.id", projectID)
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
	rows.Close()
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
