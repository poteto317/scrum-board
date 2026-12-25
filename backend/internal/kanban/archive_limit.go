package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// doneColumnLimit is how many items a project's Done column keeps. Older ones are archived, whatever
// their age. Close has no such limit.
const doneColumnLimit = 30

// activeInColumn is the condition for the items a column shows on the board.
const activeInColumn = "project_id=? AND column_id=? AND deleted_at IS NULL AND archived_at IS NULL"

// archiveDoneOverflowTx archives the oldest items of a Done column beyond doneColumnLimit, at most
// archiveBatchSize of them, and returns how many it archived. Other columns are left alone.
//
// entered are the items this transaction put into the column. They count as the newest whatever
// done_at they brought along (a Close item keeps its own), so that they do not vanish on arrival.
//
// The caller holds lockColumnRows: every writer that changes which items a column has takes it first,
// so the count stays true until the commit.
func archiveDoneOverflowTx(ctx context.Context, tx *sql.Tx, column Column, entered []int64, now time.Time) (int, error) {
	if column.role() != ColumnRoleDone {
		return 0, nil
	}
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM items WHERE "+activeInColumn, column.ProjectID, column.ID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count the items of Done column %d: %w", column.ID, err)
	}
	if count <= doneColumnLimit {
		return 0, nil
	}
	ids, err := oldestDoneItems(ctx, tx, column, entered, min(count-doneColumnLimit, archiveBatchSize))
	if err != nil {
		return 0, fmt.Errorf("pick the oldest items of Done column %d: %w", column.ID, err)
	}
	if err = archiveItemsTx(ctx, tx, ids, now); err != nil {
		return 0, fmt.Errorf("archive the oldest items of Done column %d: %w", column.ID, err)
	}
	return len(ids), nil
}

// oldestDoneItems picks n items by finish time, unknown times first and entered last.
func oldestDoneItems(ctx context.Context, tx *sql.Tx, column Column, entered []int64, n int) ([]int64, error) {
	args := []any{column.ProjectID, column.ID}
	enteredLast := ""
	if len(entered) > 0 {
		enteredLast = "id IN (" + placeholders(len(entered)) + "), "
		args = append(args, int64Args(entered)...)
	}
	return queryIDs(ctx, tx, "SELECT id FROM items WHERE "+activeInColumn+
		" ORDER BY "+enteredLast+"done_at IS NOT NULL, done_at, id LIMIT ?", append(args, n)...)
}

// ArchiveDoneOverflow brings every Done column down to doneColumnLimit, one batch per transaction, and
// returns how many items it archived. A column that fails does not keep the others from their turn; its
// error is returned at the end. It is for the items that were there before the limit: a write
// that puts an item into Done applies the limit by itself.
func (r MySQLRepository) ArchiveDoneOverflow(ctx context.Context) (int, error) {
	columnIDs, err := r.overfullDoneColumns(ctx)
	if err != nil {
		return 0, fmt.Errorf("find Done columns over the limit: %w", err)
	}
	archived := 0
	var failures []error
	for _, columnID := range columnIDs {
		for {
			n, err := r.archiveDoneOverflowBatch(ctx, columnID)
			archived += n
			if err != nil {
				failures = append(failures, err)
			}
			if err != nil || n == 0 {
				break
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return archived, errors.Join(failures...)
}

func (r MySQLRepository) overfullDoneColumns(ctx context.Context) ([]int64, error) {
	return queryIDs(ctx, r.DB, `SELECT i.column_id
FROM items i JOIN board_columns c ON c.id=i.column_id
WHERE i.deleted_at IS NULL AND i.archived_at IS NULL AND `+doneColumnCondition+`
GROUP BY i.column_id HAVING COUNT(*)>? ORDER BY i.column_id`, doneColumnLimit)
}

func (r MySQLRepository) archiveDoneOverflowBatch(ctx context.Context, columnID int64) (int, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	columns, err := lockColumnRows(ctx, tx)
	if err != nil {
		return 0, err
	}
	for _, column := range columns {
		if column.ID != columnID {
			continue
		}
		n, err := archiveDoneOverflowTx(ctx, tx, column, nil, time.Now().UTC())
		if err != nil {
			return 0, err
		}
		if err = tx.Commit(); err != nil {
			return 0, err
		}
		return n, nil
	}
	return 0, nil // deleted since it was listed
}

// ArchiveDoneOverflowBestEffort runs ArchiveDoneOverflow when the server starts. A failure is logged and
// never returned: the board works with a longer Done column, and the daily job and the next items that
// enter Done go on from there.
func ArchiveDoneOverflowBestEffort(ctx context.Context, r interface {
	ArchiveDoneOverflow(context.Context) (int, error)
}) {
	archived, err := r.ArchiveDoneOverflow(ctx)
	if err != nil {
		slog.Error("archiving the items over the limit of Done failed", "archived", archived, "err", err)
		return
	}
	if archived > 0 {
		slog.Info("archived the items over the limit of Done", "archived", archived)
	}
}
