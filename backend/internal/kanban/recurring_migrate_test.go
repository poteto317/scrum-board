package kanban

import (
	"context"
	"testing"
)

func TestInitializeRecurringRulesIdempotentAndKeepsItemIdentity(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}

	type ident struct {
		id      int64
		created string
	}
	readItems := func() []ident {
		t.Helper()
		rows, err := db.Query(`SELECT id, CAST(created_at AS CHAR) FROM items ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []ident
		for rows.Next() {
			var row ident
			if err = rows.Scan(&row.id, &row.created); err != nil {
				t.Fatal(err)
			}
			out = append(out, row)
		}
		if err = rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := readItems()
	if len(before) == 0 {
		t.Fatal("seed item missing")
	}

	if err := r.InitializeRecurringRules(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeRecurringRules(ctx); err != nil {
		t.Fatal(err)
	}
	assertIndex(t, r, "recurring_rules", "recurring_rules_project_id")
	assertFK(t, r, "recurring_rules", "fk_recurring_rules_project")

	after := readItems()
	if len(after) != len(before) {
		t.Fatalf("item count %d want %d", len(after), len(before))
	}
	for i := range before {
		if after[i].id != before[i].id || after[i].created != before[i].created {
			t.Fatalf("identity changed: before %+v after %+v", before[i], after[i])
		}
	}
}

func TestInitializeRecurringRulesAddsIntervalColumnsToOldTable(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if _, err := db.Exec(`DELETE FROM recurring_rules`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE recurring_rules DROP COLUMN interval_weeks, DROP COLUMN interval_start`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO recurring_rules(project_id, name, title, description, cron, timezone, column_id)
VALUES(1,'old','old','','0 9 * * 6','Asia/Tokyo',1)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := r.InitializeRecurringRules(ctx); err != nil {
			t.Fatal(err)
		}
	}
	list, err := r.ListRecurringRules(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].IntervalWeeks != 1 || list[0].IntervalStart != nil {
		t.Fatalf("list=%+v", list)
	}
	start := "2026-12-21"
	weeks := 2
	updated, err := r.UpdateRecurringRule(ctx, 1, list[0].ID, RecurringRulePatch{
		IntervalWeeks: &weeks, IntervalStartSet: true, IntervalStart: &start,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.IntervalWeeks != 2 || updated.IntervalStart == nil || *updated.IntervalStart != start {
		t.Fatalf("updated=%+v", updated)
	}
}
