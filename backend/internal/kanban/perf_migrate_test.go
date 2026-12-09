package kanban

import (
	"context"
	"testing"
)

func TestInitializePerfRecordsIdempotent(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializePerfRecords(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializePerfRecords(ctx); err != nil {
		t.Fatal(err)
	}
	assertIndex(t, r, "perf_records", "perf_records_project_created")
	assertFK(t, r, "perf_records", "fk_perf_records_project")
}
