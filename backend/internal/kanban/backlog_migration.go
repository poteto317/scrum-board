package kanban

import (
	"context"
	"database/sql"
	"fmt"
)

// InitializeBacklogPositions adds cards.backlog_position when missing and backfills once.
func (r MySQLRepository) InitializeBacklogPositions(ctx context.Context) error {
	var count int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'items' AND COLUMN_NAME = 'backlog_position'`).Scan(&count)
	if err != nil {
		return fmt.Errorf("check cards.backlog_position: %w", err)
	}
	if count == 0 {
		if _, err = r.DB.ExecContext(ctx, "ALTER TABLE items ADD COLUMN backlog_position INT NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("add cards.backlog_position: %w", err)
		}
	}
	if err = backfillIdenticalBacklogPositions(ctx, r.DB); err != nil {
		return err
	}
	var idx int
	err = r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'items' AND INDEX_NAME = 'items_backlog_position'`).Scan(&idx)
	if err != nil {
		return fmt.Errorf("check items_backlog_position: %w", err)
	}
	if idx == 0 {
		if _, err = r.DB.ExecContext(ctx, "ALTER TABLE items ADD INDEX items_backlog_position (backlog_position, id)"); err != nil {
			return fmt.Errorf("add items_backlog_position: %w", err)
		}
	}
	return nil
}

const backlogPositionCountSQL = "SELECT COUNT(*), COUNT(DISTINCT backlog_position) FROM items"

// backlogPositionsNeedBackfill reports whether every card shares one backlog_position. That is only true right
// after the column was added with DEFAULT 0 (or when cards of different projects each hold 0), and only then the
// positions are renumbered by (created_at, id).
func backlogPositionsNeedBackfill(n, distinct int) bool {
	return n >= 2 && distinct == 1
}

// backlogRowQuerier is what both *sql.DB (the lock-free first look) and *sql.Tx (the look after locking) offer.
type backlogRowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// backlogNeedsBackfill reads the card count and the number of distinct positions through q and decides.
func backlogNeedsBackfill(ctx context.Context, q backlogRowQuerier) (bool, error) {
	var n, distinct int
	if err := q.QueryRowContext(ctx, backlogPositionCountSQL).Scan(&n, &distinct); err != nil {
		return false, err
	}
	return backlogPositionsNeedBackfill(n, distinct), nil
}

// backfillIdenticalBacklogPositions renumbers the backlog only when every card shares one position. Almost every
// startup finds nothing to do, so the decision is made twice. The first look is a plain read outside any
// transaction: it takes no row locks and blocks no writer, and if it says "not needed" we return at once.
// Only when it says "needed" do we open a transaction, lock every row, and decide again; we renumber only if
// the second look still says "needed".
// The second look must stay the first plain SELECT after lockAllCards: REPEATABLE READ takes its snapshot at the
// first plain read, so reading after the lock wait sees what another instance committed meanwhile. Do not carry the
// first look's numbers over.
func backfillIdenticalBacklogPositions(ctx context.Context, db *sql.DB) error {
	if need, err := backlogNeedsBackfill(ctx, db); err != nil || !need {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Lock by primary key order first (same as CreateItem / ReorderBacklog), then decide.
	if _, err = lockAllCards(ctx, tx); err != nil {
		return err
	}
	if need, err := backlogNeedsBackfill(ctx, tx); err != nil || !need {
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	rows, err := tx.QueryContext(ctx, "SELECT id FROM items ORDER BY created_at,id")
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
		if _, err = tx.ExecContext(ctx, "UPDATE items SET backlog_position=?, updated_at=updated_at WHERE id=?", pos, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
