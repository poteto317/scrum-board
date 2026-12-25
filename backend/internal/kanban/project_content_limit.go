package kanban

import (
	"context"
	"database/sql"
	"errors"
)

// What a project may hold, disabled rules and items in the archive and the trash included. An admin, and
// everyone in a project of an admin, may add more (see limitsApply).
const (
	maxItemsPerProject          = 2000
	maxRecurringRulesPerProject = 20
)

var (
	ErrItemLimit          = errors.New("item limit")
	ErrRecurringRuleLimit = errors.New("recurring rule limit")
)

const (
	msgItemLimit          = "アイテムは、1つのプロジェクトに2,000件までです（アーカイブとゴミ箱を含みます）。要らないアイテムを削除し、ゴミ箱からも完全に削除してください。アーカイブしたアイテムは、戻してから削除します。"
	msgRecurringRuleLimit = "繰り返しルールは、1つのプロジェクトに20件までです（止めているルールを含みます）。要らないルールを削除してください。"
)

// roomForOne returns full when there is no room for one more than count.
func roomForOne(count, max int, full error) error {
	if count >= max {
		return full
	}
	return nil
}

// checkItemRoom returns ErrItemLimit when the project can take no more items. The caller holds
// lockColumnRows, which keeps out the others that add items, and has not read in tx without a lock
// before that: such a read fixes what tx sees, and the count would miss what was added during the wait for
// the lock. The same holds for checkRecurringRuleRoom.
func checkItemRoom(ctx context.Context, tx *sql.Tx, projectID int64) error {
	return checkRoom(ctx, tx, "items", projectID, maxItemsPerProject, ErrItemLimit)
}

func checkRecurringRuleRoom(ctx context.Context, tx *sql.Tx, projectID int64) error {
	return checkRoom(ctx, tx, "recurring_rules", projectID, maxRecurringRulesPerProject, ErrRecurringRuleLimit)
}

func checkRoom(ctx context.Context, tx *sql.Tx, table string, projectID int64, max int, full error) error {
	limited, err := limitsApply(ctx, tx, projectID)
	if err != nil || !limited {
		return err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE project_id = ?`, projectID).Scan(&count); err != nil {
		return err
	}
	return roomForOne(count, max, full)
}
