package kanban

import (
	"context"
	"fmt"
)

// BoardRevisioner is implemented by repositories that keep one shared change counter.
// Handlers reach it through a type assertion (like ArchiveRepository), so a repository
// without it keeps the plain "read the body, then compare the ETag" path.
type BoardRevisioner interface {
	BoardRevision(ctx context.Context) (int64, error)
	BumpBoardRevision(ctx context.Context) error
}

// Value receivers on purpose: cmd/server passes MySQLRepository{DB: db} by value, and a
// pointer receiver would make h.repo.(BoardRevisioner) fail silently in production.
var _ BoardRevisioner = MySQLRepository{}

// BoardRevision returns the current change counter (one primary-key read).
func (r MySQLRepository) BoardRevision(ctx context.Context) (int64, error) {
	var rev int64
	if err := r.DB.QueryRowContext(ctx, "SELECT revision FROM board_revision WHERE id = 1").Scan(&rev); err != nil {
		return 0, fmt.Errorf("read board_revision: %w", err)
	}
	return rev, nil
}

// BumpBoardRevision increments the change counter. It is one statement outside any
// transaction, so it never takes a lock inside another lock's critical section.
func (r MySQLRepository) BumpBoardRevision(ctx context.Context) error {
	res, err := r.DB.ExecContext(ctx, "UPDATE board_revision SET revision = revision + 1 WHERE id = 1")
	if err != nil {
		return fmt.Errorf("bump board_revision: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("bump board_revision: %d rows affected (err=%v)", n, err)
	}
	return nil
}
