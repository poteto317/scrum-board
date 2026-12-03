package kanban

import (
	"context"
	"testing"
	"time"
)

func TestCoverageRecordsProjectIsolationAndOrder(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializeCoverageRecords(ctx); err != nil {
		t.Fatal(err)
	}
	p2, err := r.CreateProject(ctx, "coverage-other")
	if err != nil {
		t.Fatal(err)
	}
	userID := int64(1)
	base := time.Now().UTC().Add(-time.Hour)
	for i, spec := range []struct {
		project int64
		branch  string
		at      time.Time
	}{
		{1, "old", base},
		{1, "new", base.Add(10 * time.Minute)},
		{p2.ID, "other", base.Add(20 * time.Minute)},
	} {
		in := preparedCoverageInput{Percent: float64(50 + i), Branch: spec.branch}
		if _, err := r.CreateCoverageRecord(ctx, spec.project, userID, in); err != nil {
			t.Fatal(err)
		}
	}
	list1, err := r.ListCoverageRecords(ctx, 1)
	if err != nil || len(list1) != 2 {
		t.Fatalf("p1 n=%d err=%v", len(list1), err)
	}
	if list1[0].Branch != "new" || list1[1].Branch != "old" {
		t.Fatalf("order %+v", list1)
	}
	list2, err := r.ListCoverageRecords(ctx, p2.ID)
	if err != nil || len(list2) != 1 || list2[0].Branch != "other" {
		t.Fatalf("p2 %+v err=%v", list2, err)
	}
}

func TestCoverageRecordsListLimit200(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializeCoverageRecords(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 205; i++ {
		in := preparedCoverageInput{Percent: 10, Branch: "b"}
		if _, err := r.CreateCoverageRecord(ctx, 1, 1, in); err != nil {
			t.Fatal(err)
		}
	}
	list, err := r.ListCoverageRecords(ctx, 1)
	if err != nil || len(list) != coverageListLimit {
		t.Fatalf("len=%d err=%v", len(list), err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM coverage_records WHERE project_id=1`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 205 {
		t.Fatalf("stored=%d", count)
	}
}
