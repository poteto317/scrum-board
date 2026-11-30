package kanban

import (
	"context"
	"testing"
	"time"
)

func TestWeeklyReportMySQLPutGet(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	weekStart := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	out, err := r.PutWeeklyReport(ctx, 1, weekStart, WeeklyReportFields{
		Accomplishments: "a",
		NextWeek:        "b",
		Blockers:        "c",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Fields.Accomplishments != "a" || out.WeekStart != "2026-11-23" {
		t.Fatalf("%+v", out)
	}
	got, err := r.GetWeeklyReport(ctx, 1, weekStart)
	if err != nil {
		t.Fatal(err)
	}
	if got.Fields.Blockers != "c" {
		t.Fatalf("%+v", got.Fields)
	}
	other, err := r.GetWeeklyReport(ctx, 2, weekStart)
	if err != nil {
		t.Fatal(err)
	}
	if other.Fields.Accomplishments != "" {
		t.Fatalf("per-user isolation %+v", other.Fields)
	}
}