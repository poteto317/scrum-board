package kanban

import (
	"context"
	"sync"
	"testing"
)

func TestBoardRevisionMySQLInitializeIsIdempotent(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	if err := r.BumpBoardRevision(ctx); err != nil {
		t.Fatal(err)
	}
	before, err := r.BoardRevision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := r.InitializeBoardRevision(ctx); err != nil {
			t.Fatal(err)
		}
	}
	after, err := r.BoardRevision(ctx)
	if err != nil || after != before {
		t.Fatalf("a second initialize must keep the counter: before=%d after=%d err=%v", before, after, err)
	}
	if rows := scalar[int](t, db, "SELECT COUNT(*) FROM board_revision"); rows != 1 {
		t.Fatalf("rows=%d, want exactly one", rows)
	}
}

func TestBoardRevisionMySQLBumpAddsOne(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	before, err := r.BoardRevision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.BumpBoardRevision(ctx); err != nil {
		t.Fatal(err)
	}
	if after, _ := r.BoardRevision(ctx); after != before+1 {
		t.Fatalf("before=%d after=%d, want +1", before, after)
	}
}

func TestBoardRevisionMySQLConcurrentBumpsAreNotLost(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	before, err := r.BoardRevision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const n = 100
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- r.BumpBoardRevision(ctx)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if after, _ := r.BoardRevision(ctx); after != before+n {
		t.Fatalf("before=%d after=%d, want +%d", before, after, n)
	}
}

// The table that 001_schema.sql creates must have the same shape as the one the startup
// migration creates on a database that never ran 001_schema.sql.
func TestBoardRevisionMySQLDDLMatchesSchemaFile(t *testing.T) {
	db := mysqlTestDB(t, "")
	fromSchema := tableShape(t, db, "board_revision")
	if _, err := db.Exec("DROP TABLE board_revision"); err != nil {
		t.Fatal(err)
	}
	if err := (MySQLRepository{DB: db}).InitializeBoardRevision(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fromMigration := tableShape(t, db, "board_revision"); fromMigration != fromSchema {
		t.Fatalf("schema file and migration differ:\n%s\n---\n%s", fromSchema, fromMigration)
	}
}
