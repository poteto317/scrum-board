package kanban

import (
	"context"
	"strings"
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
		in := PreparedCoverageInput{Percent: float64(50 + i), Branch: spec.branch}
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
		in := PreparedCoverageInput{Percent: 10, Branch: "b"}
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

func TestCoverageListPackageCountWithoutPayload(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializeCoverageRecords(ctx); err != nil {
		t.Fatal(err)
	}
	created, err := r.CreateCoverageRecord(ctx, 1, 1, PreparedCoverageInput{
		Percent: 70, Branch: "main",
		Packages: []CoveragePackage{{Name: "a", Percent: 1, Kind: "directory"}, {Name: "b", Percent: 2, Kind: "file"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := r.ListCoverageRecords(ctx, 1)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v err=%v", list, err)
	}
	if len(list[0].Packages) != 0 || list[0].PackageCount != 2 {
		t.Fatalf("list row %+v", list[0])
	}
	got, err := r.GetCoverageRecord(ctx, 1, created.ID)
	if err != nil || len(got.Packages) != 2 || got.PackageCount != 2 {
		t.Fatalf("get %+v err=%v", got, err)
	}
}

func TestDecodeCoveragePackagesRejectsMalformedJSON(t *testing.T) {
	if _, err := decodeCoveragePackagesJSON(sqlNullString("{")); err == nil {
		t.Fatal("malformed JSON should fail decoding")
	}
}

func TestCoverageListPackageCountEmptyShapes(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializeCoverageRecords(ctx); err != nil {
		t.Fatal(err)
	}
	created, err := r.CreateCoverageRecord(ctx, 1, 1, PreparedCoverageInput{Percent: 1, Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []any{nil, "[]", "null", `""`, `{"a":1}`, "1"} {
		if _, err := db.Exec(`UPDATE coverage_records SET packages_json=? WHERE id=?`, raw, created.ID); err != nil {
			t.Fatal(err)
		}
		list, err := r.ListCoverageRecords(ctx, 1)
		if err != nil || len(list) != 1 || list[0].PackageCount != 0 || len(list[0].Packages) != 0 {
			t.Fatalf("raw=%v list=%+v err=%v", raw, list, err)
		}
	}
	// MySQL JSON columns reject malformed JSON. Store a valid JSON string with the wrong shape.
	if _, err := db.Exec(`UPDATE coverage_records SET packages_json=? WHERE id=?`, `"{"`, created.ID); err != nil {
		t.Fatal(err)
	}
	list, err := r.ListCoverageRecords(ctx, 1)
	if err != nil || len(list) != 1 || list[0].PackageCount != 0 {
		t.Fatalf("non-array JSON list=%+v err=%v", list, err)
	}
	if _, err := r.GetCoverageRecord(ctx, 1, created.ID); err == nil {
		t.Fatal("non-array JSON detail want error")
	}
}

func TestCoverageListSQLOmitsPackagesJSONColumn(t *testing.T) {
	// packages_json may appear inside JSON_LENGTH(...), but must not be a selected result column.
	if !strings.Contains(coverageListSQL, "JSON_LENGTH(cr.packages_json)") {
		t.Fatal("expected JSON_LENGTH on packages_json")
	}
	for _, bad := range []string{
		"cr.packages_json,",
		"cr.packages_json\n",
		", cr.packages_json",
		"SELECT cr.packages_json",
	} {
		if strings.Contains(coverageListSQL, bad) {
			t.Fatalf("list SQL must not select packages_json blob; found %q", bad)
		}
	}
}
