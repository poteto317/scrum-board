package kanban

import (
	"context"
	"database/sql"
	"testing"
)

func TestInitializeSprintsIdempotent(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializeSprints(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeSprints(ctx); err != nil {
		t.Fatal(err)
	}
	assertIndex(t, r, "sprints", "sprints_project_status")
	assertIndex(t, r, "sprints", "sprints_project_start")
	assertIndex(t, r, "sprint_items", "sprint_items_item")
	assertFK(t, r, "sprints", "fk_sprints_project")
	assertFK(t, r, "sprint_items", "fk_sprint_items_sprint")
	assertFK(t, r, "sprint_items", "fk_sprint_items_item")
	assertFK(t, r, "sprint_weekly_rules", "fk_sprint_weekly_rules_project")
	assertIndex(t, r, "sprint_weekly_rules", "uq_sprint_weekly_rules_project")
}

func TestSprintMigratePreservesRowsAndAllowsNullEndDate(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializeSprints(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := db.ExecContext(ctx, `
INSERT INTO sprints(project_id, name, goal, start_date, end_date, status)
VALUES(1,'keep','', '2026-06-01','2026-06-14','planned')`)
	if err != nil {
		t.Fatal(err)
	}
	idBefore, _ := res.LastInsertId()
	var startBefore, endBefore string
	if err := db.QueryRowContext(ctx, `SELECT start_date, end_date FROM sprints WHERE id=?`, idBefore).
		Scan(&startBefore, &endBefore); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeSprints(ctx); err != nil {
		t.Fatal(err)
	}
	var startAfter, endAfter sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT start_date, end_date FROM sprints WHERE id=?`, idBefore).
		Scan(&startAfter, &endAfter); err != nil {
		t.Fatal(err)
	}
	if startAfter.String != startBefore || endAfter.String != endBefore {
		t.Fatalf("existing row changed: %s/%s -> %s/%v", startBefore, endBefore, startAfter.String, endAfter)
	}
	res, err = db.ExecContext(ctx, `
INSERT INTO sprints(project_id, name, goal, start_date, end_date, status)
VALUES(1,'open','', '2026-07-01',NULL,'planned')`)
	if err != nil {
		t.Fatalf("null end insert: %v", err)
	}
	if res == nil {
		t.Fatal("no insert id")
	}
}
