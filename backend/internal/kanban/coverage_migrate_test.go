package kanban

import (
	"context"
	"testing"
)

func TestInitializeCoverageRecordsIdempotent(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializeCoverageRecords(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeCoverageRecords(ctx); err != nil {
		t.Fatal(err)
	}
	assertIndex(t, r, "coverage_records", "coverage_records_project_created")
	assertFK(t, r, "coverage_records", "fk_coverage_records_project")
}
