package kanban

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

// twoProjects has the default columns in project 1 and in p2, and no items.
func twoProjects(t *testing.T) (r MySQLRepository, p2 int64) {
	t.Helper()
	db := mysqlTestDB(t, "")
	mustExec(t, db, `DELETE FROM items`)
	r = MySQLRepository{DB: db}
	mustInit(t, r)
	return r, must(r.CreateProject(t.Context(), "second"))(t).ID
}

func columnNames(cols []Column) []string {
	out := []string{}
	for _, c := range cols {
		out = append(out, c.Name)
	}
	return out
}

func TestColumnsBelongToOneProjectMySQL(t *testing.T) {
	r, p2 := twoProjects(t)
	ctx := t.Context()
	order := func(project int64) []string { return columnNames(must(r.BoardMetaForProject(ctx, project))(t).Columns) }
	if got := order(p2); !slices.Equal(got, defaultColumnNames) {
		t.Fatalf("a new project has %v, want %v", got, defaultColumnNames)
	}
	mine, theirs := must(r.CreateColumn(ctx, 1, "QA"))(t), must(r.CreateColumn(ctx, p2, "QA"))(t)
	if mine.Position != 5 || theirs.Position != 5 || theirs.ProjectID != p2 {
		t.Errorf("added %+v and %+v, want both at the end of their project", mine, theirs)
	}
	if _, err := r.CreateColumn(ctx, p2, "qa"); !errors.Is(err, ErrDuplicate) {
		t.Errorf("the same name twice = %v, want ErrDuplicate", err)
	}
	ids := columnIDs(must(r.BoardMetaForProject(ctx, p2))(t).Columns)
	slices.Reverse(ids)
	mixed := slices.Clone(ids)
	mixed[0] = mine.ID
	if _, err := r.ReorderColumns(ctx, p2, mixed); !errors.Is(err, ErrColumnMismatch) {
		t.Errorf("a column of another project = %v, want ErrColumnMismatch", err)
	}
	if got := must(r.ReorderColumns(ctx, p2, ids))(t); !slices.Equal(columnIDs(got), ids) {
		t.Errorf("reordered = %+v, want %v", got, ids)
	}
	if got := order(1); !slices.Equal(got, append(slices.Clone(defaultColumnNames), "QA")) {
		t.Errorf("project 1 = %v: its order changed too", got)
	}

	stranger := withProjectAccess(ctx, someProjects([]int64{1}))
	if got := columnIDs(must(r.Columns(stranger))(t)); slices.Contains(got, theirs.ID) || !slices.Contains(got, mine.ID) {
		t.Errorf("columns of a member of project 1 = %v", got)
	}
	for name, err := range map[string]error{
		"create":  second(r.CreateColumn(stranger, p2, "New")),
		"reorder": second(r.ReorderColumns(stranger, p2, ids)),
		"missing": second(r.CreateColumn(ctx, 9999, "New")),
	} {
		if !errors.Is(err, ErrProject) {
			t.Errorf("%s = %v, want ErrProject", name, err)
		}
	}

	if _, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{CardLayout: new(CardLayoutFree)}, p2); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteProject(ctx, p2); err != nil {
		t.Fatal(err)
	}
	wantLines(t, "left of the deleted project", queryLines(t, r.DB, `SELECT CONCAT('column ', name) FROM board_columns WHERE project_id=? UNION ALL SELECT 'settings' FROM project_board_settings WHERE project_id=?`, p2, p2))
	if len(order(1)) != 6 {
		t.Error("deleting a project took columns of another one")
	}
}

func second[T any](_ T, err error) error { return err }

func TestCreatingProjectsAndColumnsTogetherMySQL(t *testing.T) {
	r, p2 := twoProjects(t)
	var wg sync.WaitGroup
	errs := make([]error, 12)
	for i := range errs {
		wg.Go(func() {
			if i%2 == 0 {
				_, errs[i] = r.CreateProject(t.Context(), fmt.Sprintf("p%d", i))
			} else {
				_, errs[i] = r.CreateColumn(t.Context(), p2, fmt.Sprintf("c%d", i))
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func TestBoardSettingsBelongToOneProjectMySQL(t *testing.T) {
	r, p2 := twoProjects(t)
	ctx := t.Context()
	doing2 := columnIn(t, r, p2, "Doing")
	free, pack := CardLayoutFree, CardLayoutPack
	settings := func(project int64) string {
		s := must(r.BoardMetaForProject(ctx, project))(t).Settings
		return fmt.Sprint(s.CardLayout, " ", s.MobileBoardColumnID)
	}
	todo1, todo2 := columnIn(t, r, 1, "Todo"), columnIn(t, r, p2, "Todo")

	// projectId says whose layout it is, even when the active project changes in the same request.
	got, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{CardLayout: &free, MobileBoardColumnID: &doing2, ActiveProjectID: new(int64(1))}, p2)
	if err != nil || got.CardLayout != free || got.MobileBoardColumnID != doing2 || got.ActiveProjectID != 1 {
		t.Fatalf("patch = %+v, %v", got, err)
	}
	if a, b := settings(1), settings(p2); a != fmt.Sprint(pack, " ", todo1) || b != fmt.Sprint(free, " ", doing2) {
		t.Errorf("project 1 = %s, project 2 = %s", a, b)
	}
	for _, column := range []int64{doing2, 9999} {
		if _, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{MobileBoardColumnID: &column}, 1); !errors.Is(err, ErrBoardSettings) {
			t.Errorf("mobile column %d in project 1 = %v, want ErrBoardSettings", column, err)
		}
	}

	// Packing renumbers the cards of that project only, whichever project is in use.
	if _, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{CardLayout: &free}, 1); err != nil {
		t.Fatal(err)
	}
	for _, project := range []int64{1, p2} {
		for i := range 2 {
			it := must(r.CreateItem(ctx, ItemInput{ProjectID: &project, ColumnID: map[int64]int64{1: todo1, p2: todo2}[project], Title: fmt.Sprint(project, "-", i)}))(t)
			mustExec(t, r.DB, `UPDATE items SET position=?, offset_y=? WHERE id=?`, 5+i, 300-100*i, it.ID)
		}
	}
	_, items, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{CardLayout: &pack}, p2)
	if err != nil || len(items) != 2 || items[0].ProjectID != p2 || items[0].Title != fmt.Sprint(p2, "-1") {
		t.Fatalf("pack = %+v, %v", items, err)
	}
	wantLines(t, "positions", queryLines(t, r.DB, `SELECT CONCAT(title, ' ', position) FROM items ORDER BY id`),
		"1-0 5", "1-1 6", fmt.Sprint(p2, "-0 1"), fmt.Sprint(p2, "-1 0"))

	// An admin without a project may still change what is not about one.
	nobody := withProjectAccess(ctx, someProjects(nil))
	if _, _, err := r.PatchBoardSettings(nobody, BoardSettingsPatch{PasswordMaxAgeDays: new(30)}, 0); err != nil {
		t.Errorf("password age without a project = %v", err)
	}
	for name, err := range map[string]error{
		"layout": func() error {
			_, _, err := r.PatchBoardSettings(nobody, BoardSettingsPatch{CardLayout: &free}, 0)
			return err
		}(),
		"layout of others": func() error {
			_, _, err := r.PatchBoardSettings(nobody, BoardSettingsPatch{CardLayout: &free}, p2)
			return err
		}(),
	} {
		if !errors.Is(err, ErrProject) {
			t.Errorf("%s without a project = %v, want ErrProject", name, err)
		}
	}
	if b, err := r.Board(nobody); err != nil || len(b.Columns) != 0 || b.Settings.MobileBoardColumnID != 0 {
		t.Errorf("board without a project = %+v, %v", b, err)
	}
}

func TestMovingAnItemToAnotherProjectFindsItsColumnMySQL(t *testing.T) {
	r, p2 := twoProjects(t)
	ctx := t.Context()
	must(r.CreateColumn(ctx, 1, "QA"))(t)
	must(r.CreateColumn(ctx, 1, "Only here"))(t)
	must(r.CreateColumn(ctx, p2, "qa"))(t)
	column := func(name string) int64 { return columnIn(t, r, 1, name) }
	for _, tc := range []struct{ from, to string }{{"Doing", "Doing"}, {"QA", "qa"}, {"Only here", "Todo"}, {"Done", "Done"}} {
		it := must(r.CreateItem(ctx, ItemInput{ColumnID: column(tc.from), Title: tc.from}))(t)
		mustExec(t, r.DB, `INSERT INTO roadmap_nodes(id, project_id, title, description, verified_at) VALUES(?, 1, 'node', '', NOW(6))`, it.ID)
		mustExec(t, r.DB, `INSERT INTO roadmap_node_items(node_id, item_id) VALUES(?, ?)`, it.ID, it.ID)
		progress := func(column string, table string) string {
			return strings.Join(queryLines(t, r.DB, `SELECT COALESCE(`+column+`, 'none') FROM `+table+` WHERE id=?`, it.ID), "")
		}
		before := progress("done_at", "items")
		moved, err := r.UpdateItem(ctx, it.ID, ItemPatch{ProjectID: &p2})
		if err != nil || moved.ColumnID != columnIn(t, r, p2, tc.to) {
			t.Errorf("from %s to column %d, %v, want %s", tc.from, moved.ColumnID, err, tc.to)
			continue
		}
		if after := progress("done_at", "items"); after != before {
			t.Errorf("from %s: done_at %s, was %s", tc.from, after, before)
		}
		if cleared := progress("verified_at", "roadmap_nodes") == "none"; cleared != (tc.from != tc.to) {
			t.Errorf("from %s to %s: the roadmap node lost its check = %v", tc.from, tc.to, cleared)
		}
		page := must(r.History(ctx, moved.Number, p2, 0))(t)
		status := slices.ContainsFunc(page.Events, func(e HistoryEvent) bool {
			return e.Kind != "created" && slices.ContainsFunc(e.Changes, func(c HistoryChange) bool { return c.Field == "status" })
		})
		if status != (tc.from != tc.to) {
			t.Errorf("from %s to %s: the history tells a new status = %v", tc.from, tc.to, status)
		}
	}

	// From a finished column to Todo the work starts again.
	mustExec(t, r.DB, `DELETE FROM items WHERE project_id=?`, p2)
	mustExec(t, r.DB, `DELETE FROM board_columns WHERE project_id=? AND name='Close'`, p2)
	closed := must(r.CreateItem(ctx, ItemInput{ColumnID: column("Close"), Title: "closed"}))(t)
	if moved := must(r.UpdateItem(ctx, closed.ID, ItemPatch{ProjectID: &p2}))(t); moved.ColumnID != columnIn(t, r, p2, "Todo") || moved.DoneAt != nil {
		t.Errorf("from Close = column %d, done %v, want Todo and not done", moved.ColumnID, moved.DoneAt)
	}

	it := must(r.CreateItem(ctx, ItemInput{ColumnID: column("Doing"), Title: "explicit"}))(t)
	if _, err := r.UpdateItem(ctx, it.ID, ItemPatch{ProjectID: &p2, ColumnID: new(column("Done"))}); !errors.Is(err, ErrColumn) {
		t.Errorf("a column of the old project = %v, want ErrColumn", err)
	}
	review := columnIn(t, r, p2, "Review")
	if moved := must(r.UpdateItem(ctx, it.ID, ItemPatch{ProjectID: &p2, ColumnID: &review}))(t); moved.ColumnID != review {
		t.Errorf("with a column = %d, want %d", moved.ColumnID, review)
	}
}

// Every way to name a column by its id answers for one of another project as for a missing one.
func TestAColumnOfAnotherProjectIsMissingMySQL(t *testing.T) {
	r, p2 := twoProjects(t)
	ctx := t.Context()
	theirs := columnIn(t, r, p2, "Todo")
	it := must(r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "x"}))(t)
	rule := must(r.CreateRecurringRule(ctx, 1, RecurringRuleInput{Name: "r", Title: "t", Cron: "0 9 * * *", Timezone: "UTC", ColumnID: 1}))(t)
	for name, try := range map[string]func(column int64) error{
		"create": func(c int64) error { return second(r.CreateItem(ctx, ItemInput{ColumnID: c, Title: "y"})) },
		"move":   func(c int64) error { return second(r.UpdateItem(ctx, it.ID, ItemPatch{ColumnID: &c})) },
		"reorder": func(c int64) error {
			return second(r.ReorderItems(ctx, []ItemColumnOrder{{ColumnID: 1, ItemIDs: []int64{}}, {ColumnID: c, ItemIDs: []int64{it.ID}}}))
		},
		"recurring create": func(c int64) error {
			return second(r.CreateRecurringRule(ctx, 1, RecurringRuleInput{Name: "s", Title: "t", Cron: "0 9 * * *", Timezone: "UTC", ColumnID: c}))
		},
		"recurring update": func(c int64) error {
			return second(r.UpdateRecurringRule(ctx, 1, rule.ID, RecurringRulePatch{ColumnID: &c}))
		},
	} {
		got, missing := try(theirs), try(9999)
		if got == nil || !errors.Is(got, missing) {
			t.Errorf("%s = %v, want %v as for a missing column", name, got, missing)
		}
	}
}

func TestRestoringAnItemStaysInItsProjectMySQL(t *testing.T) {
	r, p2 := twoProjects(t)
	ctx := t.Context()
	extra := must(r.CreateColumn(ctx, 1, "Gone"))(t)
	create := func() Item {
		return must(r.CreateItem(ctx, ItemInput{ProjectID: &p2, ColumnID: columnIn(t, r, p2, "Doing"), Title: "x"}))(t)
	}
	trashed, archived := create(), create()
	mustExec(t, r.DB, `UPDATE items SET column_id=?, deleted_at=NOW(6) WHERE id=?`, extra.ID, trashed.ID)
	mustExec(t, r.DB, `UPDATE items SET column_id=?, archived_at=NOW(6) WHERE id=?`, extra.ID, archived.ID)
	if got := must(r.RestoreItem(ctx, trashed.ID, p2))(t); got.ColumnID != columnIn(t, r, p2, "Todo") {
		t.Errorf("from the trash to column %d, want Todo of its project", got.ColumnID)
	}
	if got := must(r.RestoreArchivedItem(ctx, archived.ID, p2))(t); got.ColumnID != columnIn(t, r, p2, "Done") {
		t.Errorf("from the archive to column %d, want Done of its project", got.ColumnID)
	}
}
