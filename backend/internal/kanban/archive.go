package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// archiveAfterDone is how long an item stays on the board after it became Done or Close. In Done it can
// go sooner: see doneColumnLimit.
const archiveAfterDone = 10 * 24 * time.Hour
const archiveBatchSize = 100
const defaultArchiveListLimit = 50
const maxArchiveListLimit = 200

type ArchiveRepository interface {
	ListArchivedItems(ctx context.Context, projectID int64, limit int, before int64) (items []Item, nextBefore int64, err error)
	ArchiveDoneItems(context.Context) (int, error)
	RestoreArchivedItem(context.Context, int64, int64) (Item, error)
}

func ensureActiveItemForWrite(ctx context.Context, tx *sql.Tx, itemID int64) error {
	var projectID int64
	err := tx.QueryRowContext(ctx, `SELECT project_id FROM items
WHERE id=? AND deleted_at IS NULL AND archived_at IS NULL FOR UPDATE`, itemID).Scan(&projectID)
	if pid := scopedProjectID(ctx); err == nil && pid != 0 && pid != projectID {
		return ErrNotFound
	}
	if err == sql.ErrNoRows {
		return ErrNotFound
	}
	return err
}

// ListArchivedItems returns list-shaped archived cards (trimmed description, empty solution).
// limit is the page size (caller should clamp); before is the previous page's last item id (0 = first page).
// nextBefore is the last returned item's id when more rows exist, else 0.
func (r MySQLRepository) ListArchivedItems(ctx context.Context, projectID int64, limit int, before int64) ([]Item, int64, error) {
	if projectID <= 0 {
		return nil, 0, ErrProject
	}
	if limit < 1 {
		limit = defaultArchiveListLimit
	}
	exists, err := r.ProjectExists(ctx, projectID)
	if err != nil {
		return nil, 0, err
	}
	if !exists {
		return nil, 0, ErrProject
	}
	args := []any{projectID}
	keyset := ""
	if before > 0 {
		var at sql.NullTime
		var id int64
		err := r.DB.QueryRowContext(ctx, `
SELECT archived_at, id FROM items
WHERE id=? AND project_id=? AND deleted_at IS NULL AND archived_at IS NOT NULL`, before, projectID).Scan(&at, &id)
		if err == sql.ErrNoRows || (err == nil && !at.Valid) {
			return nil, 0, errArchiveListBefore
		}
		if err != nil {
			return nil, 0, err
		}
		keyset = " AND (c.archived_at < ? OR (c.archived_at = ? AND c.id < ?))"
		args = append(args, at.Time, at.Time, id)
	}
	args = append(args, limit+1)
	rows, err := r.DB.QueryContext(ctx, "SELECT "+cardListFields+numberedCards+`
 WHERE c.project_id=? AND c.deleted_at IS NULL AND c.archived_at IS NOT NULL`+keyset+`
 ORDER BY c.archived_at DESC,c.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		item, scanErr := scanCard(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	nextBefore := int64(0)
	if len(items) > limit {
		items = items[:limit]
		nextBefore = items[len(items)-1].ID
	}
	if err = attachPRURLs(ctx, r.DB, items); err != nil {
		return nil, 0, err
	}
	if err = attachRelatedItems(ctx, r.DB, items); err != nil {
		return nil, 0, err
	}
	if err = attachLabels(ctx, r.DB, items); err != nil {
		return nil, 0, err
	}
	return items, nextBefore, nil
}

// ArchiveDoneItems is the daily job: it archives the items finished archiveAfterDone ago, then what
// Done columns hold beyond doneColumnLimit. The second runs even if the first fails. It returns how
// many items it archived in all.
func (r MySQLRepository) ArchiveDoneItems(ctx context.Context) (int, error) {
	due, dueErr := r.archiveDueItems(ctx)
	overflow, overflowErr := r.ArchiveDoneOverflow(ctx)
	return due + overflow, errors.Join(dueErr, overflowErr)
}

func (r MySQLRepository) archiveDueItems(ctx context.Context) (int, error) {
	now := time.Now().UTC()
	cutoff := now.Add(-archiveAfterDone)
	var archived int
	var cursor int64
	for {
		tx, err := r.DB.BeginTx(ctx, nil)
		if err != nil {
			return archived, err
		}
		if _, err = lockColumnRows(ctx, tx); err != nil {
			tx.Rollback()
			return archived, err
		}
		rows, err := tx.QueryContext(ctx, `SELECT i.id, i.done_at
FROM items i JOIN board_columns c ON c.id=i.column_id
WHERE i.id>? AND i.deleted_at IS NULL AND i.archived_at IS NULL
  AND `+finishedColumnCondition+`
  AND (i.done_at IS NULL OR i.done_at<=?)
ORDER BY i.id LIMIT ? FOR UPDATE`, cursor, cutoff, archiveBatchSize)
		if err != nil {
			tx.Rollback()
			return archived, err
		}
		type candidate struct {
			id     int64
			doneAt sql.NullTime
		}
		batch := make([]candidate, 0, archiveBatchSize)
		for rows.Next() {
			var item candidate
			if err = rows.Scan(&item.id, &item.doneAt); err != nil {
				rows.Close()
				tx.Rollback()
				return archived, err
			}
			batch = append(batch, item)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			tx.Rollback()
			return archived, err
		}
		rows.Close()
		if len(batch) == 0 {
			if err = tx.Commit(); err != nil {
				return archived, err
			}
			return archived, nil
		}
		cursor = batch[len(batch)-1].id
		for _, candidate := range batch {
			archivedItem, archiveErr := archiveDoneCandidate(ctx, tx, candidate.id, candidate.doneAt, now, cutoff)
			if archiveErr != nil {
				tx.Rollback()
				return archived, archiveErr
			}
			if archivedItem {
				archived++
			}
		}
		if err = tx.Commit(); err != nil {
			return archived, err
		}
	}
}

func archiveDoneCandidate(ctx context.Context, tx *sql.Tx, id int64, doneAt sql.NullTime, now, cutoff time.Time) (bool, error) {
	var doneAtTime *time.Time
	if doneAt.Valid {
		t := doneAt.Time
		doneAtTime = &t
	}
	latestDoneAt, err := latestFinishedTransitionAt(ctx, tx, id)
	if err != nil {
		return false, fmt.Errorf("read Done/Close transition history for item %d: %w", id, err)
	}
	effective := effectiveDoneAt(doneAtTime, latestDoneAt)
	if effective == nil {
		slog.WarnContext(ctx, "archive item has no effective Done/Close time", "item_id", id)
		return false, nil
	}
	if !isArchiveDue(effective, cutoff) {
		return false, nil
	}
	before, err := loadCard(ctx, tx, "SELECT "+cardFields+numberedCards+" WHERE c.id=? AND c.deleted_at IS NULL AND c.archived_at IS NULL", id)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, "UPDATE items SET archived_at=? WHERE id=? AND deleted_at IS NULL AND archived_at IS NULL", now, id)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if changed != 1 {
		return false, nil
	}
	after := before
	after.ArchivedAt = &now
	after.UpdatedAt = now
	if err = appendHistory(ctx, tx, &before, after, "updated"); err != nil {
		return false, err
	}
	if err = clearRoadmapVerifiedForItemIDsTx(ctx, tx, []int64{id}); err != nil {
		return false, err
	}
	return true, nil
}

// archiveItemsTx archives active items in a fixed number of statements, apart from the roadmap nodes
// they are linked to. Unlike archiveDoneCandidate it keeps updated_at: that is the edit time, and the
// weekly report goes by it.
func archiveItemsTx(ctx context.Context, tx *sql.Tx, ids []int64, now time.Time) error {
	now = now.Truncate(time.Microsecond) // what the column holds, so that the history says the same
	result, err := tx.ExecContext(ctx, `UPDATE items SET archived_at=?, updated_at=updated_at
WHERE id IN (`+placeholders(len(ids))+`) AND deleted_at IS NULL AND archived_at IS NULL`, append([]any{now}, int64Args(ids)...)...)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != int64(len(ids)) {
		return fmt.Errorf("archived %d items, want %d", changed, len(ids))
	}
	if err = insertArchivedHistory(ctx, tx, ids, now); err != nil {
		return err
	}
	return clearRoadmapVerifiedForItemIDsTx(ctx, tx, ids)
}

// latestFinishedTransitionAt is when the item last entered Done or Close from another column, from
// its history. A Done<->Close move is not an entry: it keeps the finish time, so it must not restart
// the archive timer.
func latestFinishedTransitionAt(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, itemID int64) (*time.Time, error) {
	rows, err := q.QueryContext(ctx, `SELECT occurred_at, changes
FROM item_history
WHERE item_id=? AND kind='updated'
ORDER BY occurred_at DESC, id DESC`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var occurredAt time.Time
		var payload []byte
		if err = rows.Scan(&occurredAt, &payload); err != nil {
			return nil, err
		}
		var changes []HistoryChange
		if err = json.Unmarshal(payload, &changes); err != nil {
			return nil, fmt.Errorf("decode item %d history changes: %w", itemID, err)
		}
		for _, change := range changes {
			if change.Field == "status" && isFinishedColumnName(change.After) && !isFinishedColumnName(change.Before) {
				at := occurredAt
				return &at, nil
			}
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return nil, nil
}

func (r MySQLRepository) RestoreArchivedItem(ctx context.Context, id, projectID int64) (Item, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	cols, err := lockColumnRows(ctx, tx)
	if err != nil {
		return Item{}, err
	}
	before, err := loadCard(ctx, tx, "SELECT "+cardFields+numberedCards+" WHERE c.id=? AND c.project_id=? AND c.deleted_at IS NULL AND c.archived_at IS NOT NULL FOR UPDATE", id, projectID)
	if err != nil {
		return Item{}, dbError(err)
	}
	restoreColumn, err := findRestoreColumn(columnsOf(cols, projectID), before.ColumnID)
	if err != nil {
		return Item{}, err
	}
	position, err := nextCardPosition(ctx, tx, restoreColumn.ID, projectID)
	if err != nil {
		return Item{}, err
	}
	offsetY, _, err := placedOffsetY(ctx, tx, restoreColumn.ID, projectID)
	if err != nil {
		return Item{}, err
	}
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, `UPDATE items
SET column_id=?, position=?, offset_y=?, archived_at=NULL, done_at=?
WHERE id=? AND project_id=? AND deleted_at IS NULL AND archived_at IS NOT NULL`, restoreColumn.ID, position, offsetY,
		// An archived item is outside the board, so restoring it enters its finished column anew.
		transitionDoneAt(before.DoneAt, false, restoreColumn.role().Finished(), now), id, projectID)
	if err != nil {
		return Item{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return Item{}, err
	}
	if changed != 1 {
		return Item{}, ErrNotFound
	}
	after, err := loadCard(ctx, tx, "SELECT "+cardFields+numberedCards+" WHERE c.id=?", id)
	if err != nil {
		return Item{}, err
	}
	after.UpdatedAt = now
	if err = appendHistory(ctx, tx, &before, after, "updated"); err != nil {
		return Item{}, err
	}
	if err = clearRoadmapVerifiedForItemIDsTx(ctx, tx, []int64{id}); err != nil {
		return Item{}, err
	}
	if _, err = archiveDoneOverflowTx(ctx, tx, restoreColumn, []int64{id}, now); err != nil {
		return Item{}, err
	}
	if err = tx.Commit(); err != nil {
		return Item{}, err
	}
	return after, nil
}

// findRestoreColumn is the column an archived item goes back to: the one it was archived in (Done or
// Close). If it is no longer finished, the project must have Done.
func findRestoreColumn(cols projectColumns, itemColumnID int64) (Column, error) {
	if column, err := cols.byID(itemColumnID); err == nil && column.role().Finished() {
		return column, nil
	}
	for _, column := range cols {
		if column.role() == ColumnRoleDone {
			return column, nil
		}
	}
	return Column{}, ErrColumn
}

var _ ArchiveRepository = MySQLRepository{}
