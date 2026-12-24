package kanban

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

var errNamedLockBusy = errors.New("named lock busy")

// acquireNamedLock takes the MySQL named lock on conn, waiting up to waitSeconds. It returns the
// func that releases it on the same connection (it also runs when ctx is already cancelled). A
// lock that is not free in time is errNamedLockBusy.
func acquireNamedLock(ctx context.Context, conn *sql.Conn, name string, waitSeconds int) (func(), error) {
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(?, ?)`, name, waitSeconds).Scan(&got); err != nil {
		return nil, fmt.Errorf("get lock: %w", err)
	}
	if !got.Valid || got.Int64 != 1 {
		return nil, errNamedLockBusy
	}
	return func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		var released sql.NullInt64
		if err := conn.QueryRowContext(releaseCtx, `SELECT RELEASE_LOCK(?)`, name).Scan(&released); err != nil || !released.Valid || released.Int64 != 1 {
			slog.Error("release named lock", "name", name, "error", err)
			// The lock may still be held by this session: a connection returned to the pool
			// would carry it to the next user (and block whoever wants the lock until it ends). Mark
			// the connection bad so database/sql closes it (which frees the lock) instead.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}, nil
}

// withNamedLockTx runs fn in a transaction while it holds the named lock, and commits when fn returns
// nil. It returns errNamedLockBusy when the lock stays taken. The transaction uses the connection of the
// lock: waiting for a second one could take them all.
func withNamedLockTx(ctx context.Context, db *sql.DB, name string, waitSeconds int, fn func(*sql.Tx) error) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	release, err := acquireNamedLock(ctx, conn, name, waitSeconds)
	if err != nil {
		return err
	}
	defer release()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
