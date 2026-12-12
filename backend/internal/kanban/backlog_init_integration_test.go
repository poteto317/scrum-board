package kanban

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"
)

type backlogRow struct {
	ID        int64
	Position  int
	UpdatedAt time.Time
}

func snapshotBacklogRows(t *testing.T, db *sql.DB) []backlogRow {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "SELECT id, backlog_position, updated_at FROM items ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []backlogRow
	for rows.Next() {
		var r backlogRow
		if err = rows.Scan(&r.ID, &r.Position, &r.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// Waits used by these tests: a startup init that must not block gets a generous bound that only a regression
// reaches; one that is expected to block is cut short so the test stays fast.
const (
	backlogInitMustNotBlock = 3 * time.Second
	backlogInitMustBlock    = time.Second
	backlogInitMayBlock     = 30 * time.Second
)

// holdRowLock opens another transaction that keeps an X lock on items.id=1. The caller ends it with Rollback or
// Commit; if the test ends first, a cleanup rolls it back.
func holdRowLock(t *testing.T, db *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	var id int64
	if err = tx.QueryRowContext(context.Background(), "SELECT id FROM items WHERE id=1 FOR UPDATE").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return tx
}

// seedIdenticalBacklog leaves two or more cards that all share backlog_position 0, the state that needs a backfill.
func seedIdenticalBacklog(t *testing.T, r MySQLRepository, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	mustInit(t, r)
	if err := r.InitializeBacklogPositions(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "identical"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE items SET backlog_position=0, updated_at=updated_at"); err != nil {
		t.Fatal(err)
	}
}

func initBacklogWithin(r MySQLRepository, d time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return r.InitializeBacklogPositions(ctx)
}

func TestMySQLBacklogInitSkipsRowLocksWhenNoBackfillNeeded(t *testing.T) {
	cases := []struct {
		name  string
		extra int // cards created on top of the seeded card
		cards int // expected row count
	}{
		{"several cards with distinct positions", 2, 3},
		{"single seeded card", 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := mysqlTestDB(t, "")
			r := MySQLRepository{DB: db}
			ctx := context.Background()
			mustInit(t, r)
			if err := r.InitializeBacklogPositions(ctx); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < tc.extra; i++ {
				if _, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "lock-free"}); err != nil {
					t.Fatal(err)
				}
			}
			var n, distinct int
			if err := db.QueryRowContext(ctx, backlogPositionCountSQL).Scan(&n, &distinct); err != nil {
				t.Fatal(err)
			}
			if n != tc.cards || backlogPositionsNeedBackfill(n, distinct) {
				t.Fatalf("setup: n=%d distinct=%d, want n=%d and no backfill needed", n, distinct, tc.cards)
			}
			before := snapshotBacklogRows(t, db)

			holdRowLock(t, db)
			if err := initBacklogWithin(r, backlogInitMustNotBlock); err != nil {
				t.Fatalf("startup init waited for a row lock (deadline exceeded=%v): %v", errors.Is(err, context.DeadlineExceeded), err)
			}
			if after := snapshotBacklogRows(t, db); !reflect.DeepEqual(before, after) {
				t.Fatalf("rows changed: before=%+v after=%+v", before, after)
			}
		})
	}
}

func TestMySQLBacklogInitLocksWhenBackfillNeeded(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	seedIdenticalBacklog(t, r, db)
	before := snapshotBacklogRows(t, db)
	if len(before) < 2 {
		t.Fatalf("need >=2 cards, got %d", len(before))
	}

	holder := holdRowLock(t, db)
	err := initBacklogWithin(r, backlogInitMustBlock)
	if rbErr := holder.Rollback(); rbErr != nil {
		t.Fatal(rbErr)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("backfill must wait for the row lock, got err=%v", err)
	}
	if after := snapshotBacklogRows(t, db); !reflect.DeepEqual(before, after) {
		t.Fatalf("rows changed while the init was blocked: before=%+v after=%+v", before, after)
	}
}

func TestMySQLBacklogInitWithNoCards(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	mustInit(t, r)
	if err := r.InitializeBacklogPositions(ctx); err != nil {
		t.Fatal(err)
	}
	// FOREIGN_KEY_CHECKS is a session variable: use one dedicated connection for set, delete and restore.
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range []string{"SET FOREIGN_KEY_CHECKS=0", "DELETE FROM items", "SET FOREIGN_KEY_CHECKS=1"} {
		if _, err = conn.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err = r.InitializeBacklogPositions(ctx); err != nil {
		t.Fatal(err)
	}
	if rows := snapshotBacklogRows(t, db); len(rows) != 0 {
		t.Fatalf("items must stay empty, got %+v", rows)
	}
}

// The first look says "needed" (every card at 0), then another instance commits distinct positions while this one
// waits for the locks. The look after the lock must see that commit and leave the positions alone.
// waitForRowLockWaits (SHOW GLOBAL STATUS) tells that the init is waiting: this suite runs on a disposable database
// where nothing else waits on a row lock, and the holder already owns the row, so any wait is the init's.
func TestMySQLBacklogInitRechecksAfterWaitingForLocks(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	seedIdenticalBacklog(t, r, db)

	other := holdRowLock(t, db)
	done := make(chan error, 1)
	go func() { done <- initBacklogWithin(r, backlogInitMayBlock) }()
	waitForRowLockWaits(t, db, 1)

	// The "other instance" reorders (distinct positions) and commits while the init waits.
	if _, err := other.ExecContext(context.Background(), "UPDATE items SET backlog_position=id*10, updated_at=updated_at"); err != nil {
		t.Fatal(err)
	}
	if err := other.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, row := range snapshotBacklogRows(t, db) {
		if row.Position != int(row.ID)*10 {
			t.Fatalf("init renumbered over a commit it should have seen: %+v", row)
		}
	}
}
