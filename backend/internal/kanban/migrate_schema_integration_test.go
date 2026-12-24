package kanban

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

// テストから information_schema を直接引く（テスト対象の columnExists / indexExists に頼らない）。
func hasColumnForTest(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	return scalar[int](t, db, `SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, table, column) > 0
}

func hasIndexForTest(t *testing.T, db *sql.DB, table, index string) bool {
	t.Helper()
	return indexColumnsForTest(t, db, table, index) > 0
}

// indexColumnsForTest は索引の列数（索引が無ければ 0）。
func indexColumnsForTest(t *testing.T, db *sql.DB, table, index string) int {
	t.Helper()
	return scalar[int](t, db, `SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND INDEX_NAME = ?`, table, index)
}

func TestAddColumnAndIndexIfMissing(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	const table = "migrate_schema_helper_test"
	if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS "+table); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "CREATE TABLE "+table+" (id BIGINT NOT NULL PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table) })

	t.Run("column is added once", func(t *testing.T) {
		const ddl = "ALTER TABLE " + table + " ADD COLUMN note VARCHAR(10) NULL"
		added, err := r.addColumnIfMissing(ctx, table, "note", ddl)
		if err != nil || !added {
			t.Fatalf("first add: added=%v err=%v", added, err)
		}
		added, err = r.addColumnIfMissing(ctx, table, "note", ddl)
		if err != nil || added {
			t.Fatalf("second add must be a no-op: added=%v err=%v", added, err)
		}
		if !hasColumnForTest(t, db, table, "note") {
			t.Fatal("note column missing")
		}
	})

	t.Run("index is added once", func(t *testing.T) {
		for i := 0; i < 2; i++ {
			if err := r.addIndexIfMissing(ctx, table, "idx_id", "ALTER TABLE "+table+" ADD INDEX idx_id (id)"); err != nil {
				t.Fatalf("add index #%d: %v", i+1, err)
			}
		}
		if !hasIndexForTest(t, db, table, "idx_id") {
			t.Fatal("idx_id missing")
		}
	})

	t.Run("failed ddl is wrapped with the target name", func(t *testing.T) {
		_, err := r.addColumnIfMissing(ctx, table, "broken", "ALTER TABLE "+table+" ADD COLUMN")
		if err == nil || !strings.HasPrefix(err.Error(), "add "+table+".broken: ") {
			t.Errorf("broken column ddl: %v", err)
		}
		err = r.addIndexIfMissing(ctx, table, "idx_broken", "ALTER TABLE "+table+" ADD INDEX")
		if err == nil || !strings.HasPrefix(err.Error(), "add idx_broken: ") {
			t.Errorf("broken index ddl: %v", err)
		}
	})
}
