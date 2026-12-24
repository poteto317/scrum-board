package kanban

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

// migrateLockFake is a database/sql driver without a database. GET_LOCK answers lockValue (or
// lockErr), RELEASE_LOCK succeeds, and every other statement fails with errMigrateLockWork.
// It records the statements with their arguments filled in, so SQL with inlined values and SQL
// with placeholders record the same text.
type migrateLockFake struct {
	lockValue driver.Value
	lockErr   error
	onWork    func() // runs when a statement other than the lock ones is executed
	opened    int
	sqls      []string
}

var errMigrateLockWork = errors.New("work failed")

func (f *migrateLockFake) Connect(context.Context) (driver.Conn, error) {
	f.opened++
	return migrateLockFakeConn{f}, nil
}
func (f *migrateLockFake) Driver() driver.Driver { return nil }

func (f *migrateLockFake) record(query string, args []driver.NamedValue) string {
	for _, a := range args {
		v := fmt.Sprint(a.Value)
		if s, ok := a.Value.(string); ok {
			v = "'" + s + "'"
		}
		query = strings.Replace(query, "?", v, 1)
	}
	f.sqls = append(f.sqls, query)
	return query
}

func (f *migrateLockFake) work() error {
	if f.onWork != nil {
		f.onWork()
	}
	return errMigrateLockWork
}

type migrateLockFakeConn struct{ f *migrateLockFake }

func (c migrateLockFakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not supported")
}
func (c migrateLockFakeConn) Begin() (driver.Tx, error) { return nil, errors.New("not supported") }
func (c migrateLockFakeConn) Close() error              { return nil }

func (c migrateLockFakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if strings.HasPrefix(c.f.record(query, args), "SELECT GET_LOCK(") {
		if c.f.lockErr != nil {
			return nil, c.f.lockErr
		}
		return &migrateLockFakeRows{val: c.f.lockValue}, nil
	}
	return nil, c.f.work()
}

func (c migrateLockFakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if strings.HasPrefix(c.f.record(query, args), "SELECT RELEASE_LOCK(") {
		return driver.RowsAffected(0), nil
	}
	return nil, c.f.work()
}

// migrateLockFakeRows is one row with one value; a nil val is NULL.
type migrateLockFakeRows struct {
	val  driver.Value
	done bool
}

func (r *migrateLockFakeRows) Columns() []string { return []string{"v"} }
func (r *migrateLockFakeRows) Close() error      { return nil }
func (r *migrateLockFakeRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.val
	return nil
}

// Every migration that takes its named lock through the pool keeps its lock name, wait time,
// busy message and release behavior.
func TestMigrateLock(t *testing.T) {
	migrations := []struct {
		name string
		run  func(MySQLRepository, context.Context) error
		lock string
		wait int
		busy string
	}{
		{"InitializeCoverageRecords", MySQLRepository.InitializeCoverageRecords, "scrumboard_coverage_records_migrate", 30, "coverage_records migrate lock busy"},
		{"InitializePerfRecords", MySQLRepository.InitializePerfRecords, "scrumboard_perf_records_migrate", 30, "perf_records migrate lock busy"},
		{"InitializeRecurringRules", MySQLRepository.InitializeRecurringRules, "scrumboard_recurring_rules_migrate", 30, "recurring_rules migrate lock busy"},
		{"InitializeSprints", MySQLRepository.InitializeSprints, "scrumboard_sprints_migrate", 30, "sprints migrate lock busy"},
		{"InitializeHeaderMenu", MySQLRepository.InitializeHeaderMenu, "scrumboard_workspace_header_menu_migrate", 30, "workspace_header_menu migrate lock busy"},
		{"InitializeRelatedItems", MySQLRepository.InitializeRelatedItems, "scrumboard_item_related_items_migrate", 30, "item_related_items migrate lock busy"},
		{"RenameCardTablesToItems", MySQLRepository.RenameCardTablesToItems, "scrumboard_rename_card_tables_to_items", 30, "rename card tables lock busy"},
		{"InitializeListFilter", MySQLRepository.InitializeListFilter, "scrumboard_workspace_list_filter_migrate", 30, "workspace_list_filter migrate lock busy"},
		{"InitializePRLinks", MySQLRepository.InitializePRLinks, "scrumboard_item_pr_links_migrate", 30, "item_pr_links migrate lock busy"},
		{"RenameCardColumnsToItems", MySQLRepository.RenameCardColumnsToItems, "scrumboard_rename_card_columns_to_items", 120, "rename card columns lock busy"},
	}
	for _, m := range migrations {
		getLock := fmt.Sprintf("SELECT GET_LOCK('%s', %d)", m.lock, m.wait)
		releaseLock := fmt.Sprintf("SELECT RELEASE_LOCK('%s')", m.lock)
		// run calls the migration against fake; cancelOnWork cancels its context when the work fails.
		run := func(t *testing.T, fake *migrateLockFake, cancelOnWork bool) error {
			t.Helper()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if cancelOnWork {
				fake.onWork = cancel
			}
			db := sql.OpenDB(fake)
			defer db.Close()
			err := m.run(MySQLRepository{DB: db}, ctx)
			// One connection: nothing keeps a connection to itself while the work runs.
			if fake.opened != 1 {
				t.Fatalf("opened %d connections, want 1", fake.opened)
			}
			return err
		}
		t.Run(m.name+"/busy", func(t *testing.T) {
			fake := &migrateLockFake{lockValue: int64(0)}
			err := run(t, fake, false)
			if err == nil || err.Error() != m.busy {
				t.Fatalf("err = %v, want %q", err, m.busy)
			}
			if want := []string{getLock}; !slices.Equal(fake.sqls, want) {
				t.Fatalf("statements = %q, want %q", fake.sqls, want)
			}
		})
		t.Run(m.name+"/get lock error", func(t *testing.T) {
			fake := &migrateLockFake{lockErr: errors.New("connection lost")}
			err := run(t, fake, false)
			if err == nil || err.Error() != "connection lost" {
				t.Fatalf("err = %v, want the driver's error unwrapped", err)
			}
			if want := []string{getLock}; !slices.Equal(fake.sqls, want) {
				t.Fatalf("statements = %q, want %q", fake.sqls, want)
			}
		})
		t.Run(m.name+"/get lock null", func(t *testing.T) {
			fake := &migrateLockFake{lockValue: nil}
			err := run(t, fake, false)
			if err == nil || !strings.Contains(err.Error(), "converting NULL to int") {
				t.Fatalf("err = %v, want a scan error", err)
			}
			if want := []string{getLock}; !slices.Equal(fake.sqls, want) {
				t.Fatalf("statements = %q, want %q", fake.sqls, want)
			}
		})
		t.Run(m.name+"/released after the work", func(t *testing.T) {
			fake := &migrateLockFake{lockValue: int64(1)}
			if err := run(t, fake, false); !errors.Is(err, errMigrateLockWork) {
				t.Fatalf("err = %v, want %v", err, errMigrateLockWork)
			}
			if len(fake.sqls) != 3 || fake.sqls[0] != getLock || fake.sqls[2] != releaseLock {
				t.Fatalf("statements = %q, want %q, the work, %q", fake.sqls, getLock, releaseLock)
			}
		})
		t.Run(m.name+"/release uses the caller's context", func(t *testing.T) {
			fake := &migrateLockFake{lockValue: int64(1)}
			if err := run(t, fake, true); !errors.Is(err, errMigrateLockWork) {
				t.Fatalf("err = %v, want %v", err, errMigrateLockWork)
			}
			// database/sql does not hand a statement with a done context to the driver.
			if len(fake.sqls) != 2 || fake.sqls[0] != getLock {
				t.Fatalf("statements = %q, want %q and the work only", fake.sqls, getLock)
			}
		})
	}
}
