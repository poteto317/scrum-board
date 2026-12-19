package kanban

import (
	"errors"
	"slices"
	"testing"
)

func TestMySQLColumnScope(t *testing.T) {
	ctx := t.Context()
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustInit(t, r)
	p, err := r.CreateProject(ctx, "daily-routine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("ALTER TABLE board_columns DROP COLUMN project_ids"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO board_columns(id,name,position) VALUES(12,'受付',5)"); err != nil {
		t.Fatal(err)
	}
	if err = r.InitializeColumnScopes(ctx); err != nil {
		t.Fatal(err)
	}
	if err = r.InitializeColumnScopes(ctx); err != nil {
		t.Fatal(err)
	}
	other := int64(1)
	b, err := r.BoardForProject(ctx, other)
	if err != nil || len(b.Columns) != 3 {
		t.Fatal(b.Columns, err)
	}
	b, err = r.BoardForProject(ctx, p.ID)
	if err != nil || len(b.Columns) != 4 || !slices.Equal(b.Columns[3].ProjectIDs, []int64{p.ID}) {
		t.Fatal(b.Columns, err)
	}
	if err = r.DeleteProject(ctx, p.ID); !errors.Is(err, errProjectInScope) {
		t.Fatal(err)
	}
	if _, err = r.SetColumnProjects(ctx, 1, []int64{p.ID}); !errors.Is(err, errColumnScope) {
		t.Fatal(err)
	}
	if _, err = r.SetColumnProjects(ctx, 12, []int64{9999}); !errors.Is(err, ErrProject) {
		t.Fatal(err)
	}
	if _, err = r.ReorderProjectColumns(ctx, other, []int64{3, 1, 2}); err != nil {
		t.Fatal(err)
	}
	cols, err := r.Columns(ctx)
	if err != nil || len(cols) != 4 || cols[3].ID != 12 || cols[0].ID != 3 {
		t.Fatal(cols, err)
	}
	if _, err = r.CreateItem(ctx, ItemInput{ColumnID: 12, ProjectID: &other, Title: "blocked"}); !errors.Is(err, errColumnScope) {
		t.Fatal(err)
	}
	card, err := r.CreateItem(ctx, ItemInput{ColumnID: 12, ProjectID: &p.ID, Title: "report"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.UpdateItem(ctx, card.ID, ItemPatch{ProjectID: &other}); !errors.Is(err, errColumnScope) {
		t.Fatal(err)
	}
	if _, err = r.ReorderItems(ctx, []ItemColumnOrder{{ColumnID: 12, ItemIDs: []int64{1}}}); !errors.Is(err, errColumnScope) {
		t.Fatal(err)
	}
	if _, err = r.SetColumnProjects(ctx, 12, []int64{other}); !errors.Is(err, errColumnInUse) {
		t.Fatal(err)
	}
	todo := int64(1)
	if _, err = r.UpdateItem(ctx, card.ID, ItemPatch{ProjectID: &other, ColumnID: &todo}); err != nil {
		t.Fatal(err)
	}
	intake := int64(12)
	if _, err = r.UpdateItem(ctx, card.ID, ItemPatch{ColumnID: &intake}); !errors.Is(err, errColumnScope) {
		t.Fatal(err)
	}
	in := RecurringRuleInput{Name: "test", Title: "test", Cron: "0 9 * * *", ColumnID: 12}
	if _, err = r.CreateRecurringRule(ctx, other, in); !errors.Is(err, errColumnScope) {
		t.Fatal(err)
	}
	if _, err = r.CreateRecurringRule(ctx, p.ID, in); err != nil {
		t.Fatal(err)
	}
	if _, err = r.SetColumnProjects(ctx, 12, []int64{other}); !errors.Is(err, errColumnInUse) {
		t.Fatal(err)
	}
	if _, err = r.SetColumnProjects(ctx, 12, []int64{}); err != nil {
		t.Fatal(err)
	}
	if err = r.InitializeColumnScopes(ctx); err != nil {
		t.Fatal(err)
	}
	b, err = r.BoardForProject(ctx, other)
	if err != nil || len(b.Columns) != 4 {
		t.Fatal(b.Columns, err)
	}
}

func TestMySQLColumnScopeMigrationPreservesExistingUse(t *testing.T) {
	ctx := t.Context()
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustInit(t, r)
	if _, err := r.CreateProject(ctx, "daily-routine"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO board_columns(id,name,position) VALUES(12,'受付',5)"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateItem(ctx, ItemInput{ColumnID: 12, Title: "existing"}); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeColumnScopes(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := r.BoardForProject(ctx, 1)
	if err != nil || len(b.Columns) != 4 {
		t.Fatal(b.Columns, err)
	}
}

func TestMySQLColumnScopeAmbiguousIntakeProject(t *testing.T) {
	ctx := t.Context()
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustInit(t, r)
	for range 2 {
		if _, err := r.CreateProject(ctx, "daily-routine"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("INSERT INTO board_columns(id,name,position) VALUES(12,'受付',5)"); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeColumnScopes(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := r.BoardForProject(ctx, 1)
	if err != nil || len(b.Columns) != 4 || len(b.Columns[3].ProjectIDs) != 0 {
		t.Fatal(b.Columns, err)
	}
}
