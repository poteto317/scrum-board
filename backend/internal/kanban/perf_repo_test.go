package kanban

import (
	"context"
	"testing"
)

func TestPerfRecordsListLimit200(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializePerfRecords(ctx); err != nil {
		t.Fatal(err)
	}
	sample := []PerfSample{{Path: "/x", MedianMs: 1}}
	for i := 0; i < 205; i++ {
		in := PreparedPerfInput{Label: "r", Samples: sample}
		if _, err := r.CreatePerfRecord(ctx, 1, 1, in); err != nil {
			t.Fatal(err)
		}
	}
	list, err := r.ListPerfRecords(ctx, 1)
	if err != nil || len(list) != perfListLimit {
		t.Fatalf("len=%d err=%v", len(list), err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM perf_records WHERE project_id=1`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 205 {
		t.Fatalf("stored=%d", count)
	}
}
