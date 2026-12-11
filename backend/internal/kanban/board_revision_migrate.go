package kanban

import (
	"context"
	"fmt"
	"time"
)

// Keep in sync with database/init/001_schema.sql (board_revision).
const boardRevisionDDL = `CREATE TABLE IF NOT EXISTS board_revision (
 id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
 revision BIGINT UNSIGNED NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeBoardRevision creates board_revision with its single row if missing.
// Everything runs on one connection between GET_LOCK and RELEASE_LOCK: a named lock belongs to
// the connection that took it, so releasing on another pooled connection would leave it held.
func (r MySQLRepository) InitializeBoardRevision(ctx context.Context) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("board_revision connection: %w", err)
	}
	defer conn.Close()
	var locked int
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK('scrumboard_board_revision_migrate', 30)").Scan(&locked); err != nil {
		return err
	}
	if locked != 1 {
		return fmt.Errorf("board_revision migrate lock busy")
	}
	defer func() {
		// The caller's context may already be done; release on a fresh one so the lock never lingers.
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(release, "SELECT RELEASE_LOCK('scrumboard_board_revision_migrate')")
	}()
	if _, err := conn.ExecContext(ctx, boardRevisionDDL); err != nil {
		return fmt.Errorf("create board_revision: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT IGNORE INTO board_revision (id, revision) VALUES (1, 0)"); err != nil {
		return fmt.Errorf("seed board_revision: %w", err)
	}
	return nil
}
