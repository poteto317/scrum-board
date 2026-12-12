package kanban

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

// The two indexes the item search needs, spelled out here on purpose (not read from the migration) so a typo in
// the schema SQL or in the migration shows up as a difference from the design.
const (
	projectUpdatedIndex = "idx_items_project_updated"
	updatedIndex        = "idx_items_updated"
)

var wantItemSearchIndexes = map[string][]string{
	projectUpdatedIndex: {"project_id", "deleted_at", "updated_at", "id"},
	updatedIndex:        {"deleted_at", "updated_at", "id"},
}

// itemSearchIndexByName finds the migration's entry for an index by name (not by its position in the list).
func itemSearchIndexByName(t *testing.T, name string) (ddl string) {
	t.Helper()
	for _, index := range itemSearchIndexes {
		if index.name == name {
			return index.ddl
		}
	}
	t.Fatalf("the migration has no index %q", name)
	return ""
}

// itemSearchIndexColumns returns the column order of the wanted indexes (the keys of wantItemSearchIndexes) as the
// database has them now.
func itemSearchIndexColumns(t *testing.T, db *sql.DB) map[string][]string {
	t.Helper()
	var names []any
	for name := range wantItemSearchIndexes {
		names = append(names, name)
	}
	rows, err := db.Query(`SELECT INDEX_NAME, COLUMN_NAME FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='items' AND INDEX_NAME IN (?`+strings.Repeat(",?", len(names)-1)+`)
ORDER BY INDEX_NAME, SEQ_IN_INDEX`, names...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string][]string{}
	for rows.Next() {
		var index, column string
		if err = rows.Scan(&index, &column); err != nil {
			t.Fatal(err)
		}
		got[index] = append(got[index], column)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

func equalIndexColumns(a, b map[string][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for name, columns := range a {
		if !slices.Equal(columns, b[name]) {
			return false
		}
	}
	return true
}

// dropItemSearchIndexes removes the indexes that exist, so the migration has something to create. It asks
// information_schema directly (not the migration's own indexExists) so the set-up does not depend on the code under test.
func dropItemSearchIndexes(t *testing.T, r MySQLRepository) {
	t.Helper()
	for name := range itemSearchIndexColumns(t, r.DB) {
		mustExec(t, r.DB, "ALTER TABLE items DROP INDEX "+name)
	}
}

func TestMySQLItemSearchIndexSchemaMatchesDesign(t *testing.T) {
	db := mysqlTestDB(t, "") // built from database/init/001_schema.sql, no migration run
	if got := itemSearchIndexColumns(t, db); !equalIndexColumns(got, wantItemSearchIndexes) {
		t.Fatalf("001_schema.sql has %v, want %v", got, wantItemSearchIndexes)
	}
}

func TestMySQLItemSearchIndexMigrationCreatesAndIsIdempotent(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	dropItemSearchIndexes(t, r)
	for call := 1; call <= 2; call++ {
		if err := r.InitializeItemSearchIndexes(context.Background()); err != nil {
			t.Fatalf("call %d: %v", call, err)
		}
		if got := itemSearchIndexColumns(t, r.DB); !equalIndexColumns(got, wantItemSearchIndexes) {
			t.Fatalf("after call %d the items indexes are %v, want %v", call, got, wantItemSearchIndexes)
		}
	}
}

// The index exists already (another instance created it between the check and the ALTER): that is done, not an error.
func TestMySQLItemSearchIndexAddTreatsAnExistingIndexAsDone(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	dropItemSearchIndexes(t, r)
	ctx := context.Background()
	name, ddl := updatedIndex, itemSearchIndexByName(t, updatedIndex)
	if err := r.addItemSearchIndex(ctx, name, ddl); err != nil {
		t.Fatalf("creating: %v", err)
	}
	if got := itemSearchIndexColumns(t, r.DB)[name]; !slices.Equal(got, wantItemSearchIndexes[name]) {
		t.Fatalf("index not created: %v", got)
	}
	if err := r.addItemSearchIndex(ctx, name, ddl); err != nil {
		t.Fatalf("adding an index that exists must succeed: %v", err)
	}
}

// A long transaction on items makes the ALTER wait for the metadata lock; the wait must end with an error (MySQL
// error 1205), not hang for MySQL's default of a year, and must not be mistaken for "the index exists".
func TestMySQLItemSearchIndexAddGivesUpWaitingForTheLock(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	dropItemSearchIndexes(t, r)
	holder, err := r.DB.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	var n int
	if err = holder.QueryRow("SELECT COUNT(*) FROM items").Scan(&n); err != nil { // holds a shared metadata lock on items
		t.Fatal(err)
	}
	previous := itemSearchIndexLockWaitSeconds
	itemSearchIndexLockWaitSeconds = 1
	defer func() { itemSearchIndexLockWaitSeconds = previous }()

	// The deadline only keeps a broken cap from hanging the test; the cap itself is what ends the wait.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	started := time.Now()
	err = r.addItemSearchIndex(ctx, updatedIndex, itemSearchIndexByName(t, updatedIndex))
	var mysqlErr *mysql.MySQLError
	if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1205 {
		t.Fatalf("want a lock wait timeout (1205), got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 20*time.Second {
		t.Fatalf("waited %v, the lock wait was not capped", elapsed)
	}
}

// Only "Duplicate key name" counts as done; any other failure of the ALTER must surface.
func TestMySQLItemSearchIndexAddReportsOtherErrors(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	err := r.addItemSearchIndex(context.Background(), "idx_nowhere", "ALTER TABLE no_such_table ADD INDEX idx_nowhere (id)")
	if err == nil {
		t.Fatal("an ALTER that fails for another reason must return an error")
	}
}

func TestMySQLItemSearchIndexMigrationSurvivesConcurrentCalls(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	dropItemSearchIndexes(t, r)
	const callers = 4
	errs := make(chan error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- r.InitializeItemSearchIndexes(context.Background())
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a concurrent call failed: %v", err)
		}
	}
	if got := itemSearchIndexColumns(t, r.DB); !equalIndexColumns(got, wantItemSearchIndexes) {
		t.Fatalf("after concurrent calls the items indexes are %v, want %v", got, wantItemSearchIndexes)
	}
}
