package kanban

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestMySQLCommandTemplatesCRUDAndLimit(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	for _, table := range []string{"item_command_templates", "command_template_defaults", "command_templates"} {
		if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS "+table); err != nil {
			t.Fatal(err)
		}
	}
	r := MySQLRepository{DB: db}
	if err := r.InitializeCommandTemplates(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeCommandTemplates(ctx); err != nil {
		t.Fatal(err)
	}

	created, err := r.CreateCommandTemplate(ctx, CommandTemplateInput{Name: "co'py", Template: "  open {{url}}  "})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.Position != 0 || created.Name != "co'py" || created.Template != "  open {{url}}  " {
		t.Fatalf("created=%+v", created)
	}
	second, err := r.CreateCommandTemplate(ctx, CommandTemplateInput{Name: strings.Repeat("あ", 60), Template: "echo"})
	if err != nil {
		t.Fatal(err)
	}
	if second.Position != 1 || second.ID <= created.ID {
		t.Fatalf("second=%+v first=%+v", second, created)
	}

	list, err := r.ListCommandTemplates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != created.ID || list[1].ID != second.ID {
		t.Fatalf("list=%+v", list)
	}

	renamed := "renamed"
	updated, err := r.UpdateCommandTemplate(ctx, created.ID, CommandTemplatePatch{Name: &renamed})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "renamed" || updated.Template != "  open {{url}}  " || updated.Position != 0 {
		t.Fatalf("name patch=%+v", updated)
	}
	body := "printf {{url}}"
	updated, err = r.UpdateCommandTemplate(ctx, second.ID, CommandTemplatePatch{Template: &body})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != strings.Repeat("あ", 60) || updated.Template != body || updated.Position != 1 {
		t.Fatalf("template patch=%+v", updated)
	}

	if err = r.DeleteCommandTemplate(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	third, err := r.CreateCommandTemplate(ctx, CommandTemplateInput{Name: "third", Template: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if third.Position != second.Position+1 {
		t.Fatalf("position after deleting smaller: got %d want remaining max+1 %d", third.Position, second.Position+1)
	}
	if err = r.DeleteCommandTemplate(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err = r.UpdateCommandTemplate(ctx, created.ID, CommandTemplatePatch{Name: &renamed}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing update: %v", err)
	}

	if err = r.DeleteCommandTemplate(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if err = r.DeleteCommandTemplate(ctx, third.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < MaxCommandTemplates; i++ {
		row, err := r.CreateCommandTemplate(ctx, CommandTemplateInput{Name: fmt.Sprintf("n%d", i), Template: "t"})
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
		if row.Position != i {
			t.Fatalf("position %d: %+v", i, row)
		}
	}
	if _, err = r.CreateCommandTemplate(ctx, CommandTemplateInput{Name: "overflow", Template: "t"}); !errors.Is(err, ErrCommandTemplateLimit) {
		t.Fatalf("limit: %v", err)
	}
	list, err = r.ListCommandTemplates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != MaxCommandTemplates {
		t.Fatalf("len=%d", len(list))
	}
	for i := 1; i < len(list); i++ {
		if list[i].Position < list[i-1].Position || (list[i].Position == list[i-1].Position && list[i].ID < list[i-1].ID) {
			t.Fatalf("order broken at %d: %+v %+v", i, list[i-1], list[i])
		}
	}
}

func TestMySQLApplyCommandTemplatesToAllItems(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	if err := r.InitializeCommandTemplates(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeItemCommandTemplates(ctx); err != nil {
		t.Fatal(err)
	}
	tmpl, err := r.CreateCommandTemplate(ctx, CommandTemplateInput{Name: "bulk", Template: "echo {{url}}"})
	if err != nil {
		t.Fatal(err)
	}
	tmpl2, err := r.CreateCommandTemplate(ctx, CommandTemplateInput{Name: "bulk2", Template: "open {{url}}"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "A"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "B"})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "Arch"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE items SET archived_at=UTC_TIMESTAMP(6) WHERE id=?`, archived.ID); err != nil {
		t.Fatal(err)
	}
	if err = r.ApplyCommandTemplatesToAllItems(ctx, []int64{tmpl.ID, tmpl2.ID}); err != nil {
		t.Fatal(err)
	}
	for _, card := range []Item{a, b} {
		list, err := r.ListItemCommandTemplates(ctx, card.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 2 || list[0].ID != tmpl.ID || list[1].ID != tmpl2.ID {
			t.Fatalf("card %d: %+v", card.ID, list)
		}
	}
	archLinks, err := r.ListItemCommandTemplates(ctx, archived.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(archLinks) != 0 {
		t.Fatalf("archived should stay unlinked: %+v", archLinks)
	}
	var n int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM item_command_templates`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	var active int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE archived_at IS NULL AND deleted_at IS NULL`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if n != 2*active {
		t.Fatalf("link rows=%d want %d", n, 2*active)
	}
	if err = r.ApplyCommandTemplatesToAllItems(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM item_command_templates`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("after clear rows=%d", n)
	}
}
