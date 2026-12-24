package kanban

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
)

type labelProjects struct {
	r  MySQLRepository
	p2 int64
}

func newLabelProjects(t *testing.T) labelProjects {
	t.Helper()
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	return labelProjects{r: r, p2: must(r.CreateProject(t.Context(), "second"))(t).ID}
}

func (f labelProjects) label(t *testing.T, project int64, name, color string) Label {
	t.Helper()
	return must(f.r.CreateLabel(t.Context(), project, LabelInput{Name: name, Color: color}))(t)
}

func (f labelProjects) item(t *testing.T, project int64, labels ...Label) Item {
	t.Helper()
	ids := []int64{}
	for _, l := range labels {
		ids = append(ids, l.ID)
	}
	return must(f.r.CreateItem(t.Context(), ItemInput{ColumnID: columnIn(t, f.r, project, "Todo"), ProjectID: &project, Title: "x", LabelIDs: ids}))(t)
}

func (f labelProjects) fill(t *testing.T, project int64, from, to int) {
	t.Helper()
	for i := from; i < to; i++ {
		name := fmt.Sprintf("full-%d", i)
		mustExec(t, f.r.DB, `INSERT INTO labels(project_id,name,name_key,color) VALUES(?,?,?,'#64748b')`, project, name, name)
	}
}

func (f labelProjects) attached(t *testing.T, item int64) []string {
	t.Helper()
	return queryStrings(t, f.r.DB, `SELECT CONCAT_WS('/', l.project_id, l.name, l.color) s FROM item_labels il JOIN labels l ON l.id=il.label_id WHERE il.item_id=? ORDER BY s`, item)
}

func TestLabelsBelongToOneProjectMySQL(t *testing.T) {
	f := newLabelProjects(t)
	ctx := t.Context()
	a, b := f.label(t, 1, "Bug", "#000001"), f.label(t, f.p2, "bug", "#000002")
	inB := f.item(t, f.p2, b)
	if _, err := f.r.CreateLabel(ctx, 1, LabelInput{Name: "BUG", Color: "#000003"}); !errors.Is(err, ErrLabelDuplicate) {
		t.Errorf("the same name twice in a project = %v, want ErrLabelDuplicate", err)
	}
	if _, err := f.r.CreateLabel(ctx, 9999, LabelInput{Name: "x", Color: "#000003"}); !errors.Is(err, ErrProject) {
		t.Errorf("unknown project = %v, want ErrProject", err)
	}
	if got := must(f.r.ListLabels(ctx, 1))(t); !slices.Equal(got, []Label{a}) {
		t.Errorf("labels of project 1 = %+v", got)
	}
	if got := must(f.r.ListUsableLabels(ctx))(t); !slices.Equal(got, []Label{a, b}) {
		t.Errorf("labels of all projects = %+v", got)
	}

	outside := withProjectAccess(ctx, someProjects([]int64{1}))
	name := "renamed"
	_, createErr := f.r.CreateLabel(outside, f.p2, LabelInput{Name: "x", Color: "#000003"})
	_, updateErr := f.r.UpdateLabel(outside, b.ID, LabelPatch{Name: &name})
	if deleteErr := f.r.DeleteLabel(outside, b.ID); !errors.Is(createErr, ErrProject) || !errors.Is(updateErr, ErrNotFound) || !errors.Is(deleteErr, ErrNotFound) {
		t.Errorf("outsider: create = %v, update = %v, delete = %v", createErr, updateErr, deleteErr)
	}
	if got := must(f.r.ListLabels(outside, f.p2))(t); len(got) != 0 {
		t.Errorf("outsider lists %+v", got)
	}
	if got := must(f.r.ListUsableLabels(outside))(t); !slices.Equal(got, []Label{a}) {
		t.Errorf("outsider's usable labels = %+v", got)
	}

	f.fill(t, 1, 1, MaxProjectLabels)
	if _, err := f.r.CreateLabel(ctx, 1, LabelInput{Name: "over", Color: "#000003"}); !errors.Is(err, ErrLabelLimit) {
		t.Errorf("label 201 = %v, want ErrLabelLimit", err)
	}
	f.label(t, f.p2, "still room", "#000003")

	must(f.r.UpdateLabel(ctx, a.ID, LabelPatch{Name: &name}))(t)
	if err := f.r.DeleteLabel(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if got, want := f.attached(t, inB.ID), []string{fmt.Sprintf("%d/bug/#000002", f.p2)}; !slices.Equal(got, want) {
		t.Errorf("the label of project 2 = %q, want %q", got, want)
	}
}

// Both projects are usable here: only the project of the label can refuse.
func TestItemsTakeOnlyLabelsOfTheirProjectMySQL(t *testing.T) {
	f := newLabelProjects(t)
	ctx := t.Context()
	own, other := f.label(t, 1, "own", "#000001"), f.label(t, f.p2, "other", "#000002")
	it := f.item(t, 1, own)
	one := int64(1)
	if _, err := f.r.CreateItem(ctx, ItemInput{ColumnID: columnIn(t, f.r, one, "Todo"), ProjectID: &one, Title: "x", LabelIDs: []int64{other.ID}}); !errors.Is(err, ErrUnknownLabel) {
		t.Errorf("create = %v, want ErrUnknownLabel", err)
	}
	if _, err := f.r.UpdateItem(ctx, it.ID, ItemPatch{LabelIDs: &[]int64{own.ID, other.ID}}); !errors.Is(err, ErrUnknownLabel) {
		t.Errorf("update = %v, want ErrUnknownLabel", err)
	}
	if _, err := f.r.UpdateItem(ctx, it.ID, ItemPatch{ProjectID: &f.p2, LabelIDs: &[]int64{own.ID}}); !errors.Is(err, ErrUnknownLabel) {
		t.Errorf("move with labels of the source = %v, want ErrUnknownLabel", err)
	}
	if got := must(f.r.GetItem(ctx, it.ID))(t); got.ProjectID != 1 || !slices.Equal(got.Labels, []Label{own}) {
		t.Errorf("a refused update changed the item: %+v", got)
	}
	if got := must(f.r.UpdateItem(ctx, it.ID, ItemPatch{ProjectID: &f.p2, LabelIDs: &[]int64{other.ID}}))(t); !slices.Equal(got.Labels, []Label{other}) {
		t.Errorf("move with labels of the target = %+v", got.Labels)
	}
}

func TestForeignLabelRowsAreNotShownMySQL(t *testing.T) {
	f := newLabelProjects(t)
	ctx := t.Context()
	other := f.label(t, f.p2, "other", "#000002")
	it, archived := f.item(t, 1), f.item(t, 1)
	for _, id := range []int64{it.ID, archived.ID} {
		mustExec(t, f.r.DB, `INSERT INTO item_labels(item_id,label_id) VALUES(?,?)`, id, other.ID)
	}
	mustExec(t, f.r.DB, `UPDATE items SET archived_at=UTC_TIMESTAMP(6), done_at=UTC_TIMESTAMP(6) WHERE id=?`, archived.ID)
	items := []Item{must(f.r.GetItem(ctx, it.ID))(t)}
	items = append(items, must(f.r.Board(ctx))(t).Items...)
	items = append(items, must(f.r.Backlog(ctx))(t)...)
	archive, _, err := f.r.ListArchivedItems(ctx, 1, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	items = append(items, archive...)
	seen := map[int64]int{}
	for _, got := range items {
		seen[got.ID]++
		if len(got.Labels) != 0 {
			t.Errorf("item %d shows %+v", got.ID, got.Labels)
		}
	}
	if seen[it.ID] != 3 || seen[archived.ID] != 1 {
		t.Fatalf("the items were not read: %v", seen)
	}
	found := must(f.r.SearchProjectItems(ctx, 1, ItemSearch{LabelKeys: []string{"other"}, Viewer: ItemSearchViewer{Admin: true, Projects: allProjects()}}))(t)
	if len(found) != 0 {
		t.Errorf("the search finds %+v", found)
	}
}

func TestSearchByLabelNameAcrossProjectsMySQL(t *testing.T) {
	f := newLabelProjects(t)
	a, b := f.item(t, 1, f.label(t, 1, "Bug", "#000001")), f.item(t, f.p2, f.label(t, f.p2, "bug", "#000002"))
	f.item(t, 1)
	bug := ItemSearch{LabelKeys: []string{"bug"}, Viewer: ItemSearchViewer{Admin: true, Projects: allProjects()}}
	for project, want := range map[int64][]int64{0: {a.ID, b.ID}, 1: {a.ID}, f.p2: {b.ID}} {
		found := must(f.r.SearchViewableItems(t.Context(), bug))(t)
		if project != 0 {
			found = must(f.r.SearchProjectItems(t.Context(), project, bug))(t)
		}
		got := []int64{}
		for _, it := range found {
			got = append(got, it.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("project %d: %v, want %v", project, got, want)
		}
	}
}

func TestMovedItemTakesTheLabelsOfTheTargetMySQL(t *testing.T) {
	f := newLabelProjects(t)
	ctx := t.Context()
	// In p2 the ids come in the opposite order of the names.
	z2 := f.label(t, f.p2, "z", "#0000aa")
	a := f.label(t, 1, "a", "#000001")
	z := f.label(t, 1, "z", "#000002")
	cased := f.label(t, 1, "Cased", "#000003")
	f.label(t, f.p2, "cased", "#0000bb")
	p2 := fmt.Sprint(f.p2)

	same, other, none := f.item(t, 1, a, z), f.item(t, 1, cased), f.item(t, 1)
	stale := f.item(t, 1, a)
	mustExec(t, f.r.DB, `INSERT INTO item_labels(item_id,label_id) VALUES(?,?)`, stale.ID, f.label(t, must(f.r.CreateProject(ctx, "third"))(t).ID, "left behind", "#0000cc").ID)
	for _, tc := range []struct {
		name    string
		item    Item
		want    []string
		history bool
	}{
		{"created or already there", same, []string{p2 + "/a/#000001", p2 + "/z/#0000aa"}, false},
		{"another spelling", other, []string{p2 + "/cased/#0000bb"}, true},
		{"no labels", none, []string{}, false},
		{"a hidden label of an older server", stale, []string{p2 + "/a/#000001", p2 + "/left behind/#0000cc"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			moved := must(f.r.UpdateItem(ctx, tc.item.ID, ItemPatch{ProjectID: &f.p2}))(t)
			if got := f.attached(t, tc.item.ID); !slices.Equal(got, tc.want) || len(moved.Labels) != len(tc.want) {
				t.Errorf("labels = %q, response %+v, want %q", got, moved.Labels, tc.want)
			}
			changed := scalar[int](t, f.r.DB, `SELECT COUNT(*) FROM item_history WHERE item_id=? AND kind<>'created' AND JSON_SEARCH(changes,'one','labels') IS NOT NULL`, tc.item.ID)
			if (changed > 0) != tc.history {
				t.Errorf("%d history entries about labels, want any: %v", changed, tc.history)
			}
		})
	}
	if got := must(f.r.ListLabels(ctx, 1))(t); !slices.Equal(got, []Label{a, z, cased}) {
		t.Errorf("the labels of the source = %+v", got)
	}
	if got := must(f.r.ListLabels(ctx, f.p2))(t); len(got) != 4 || got[0] != z2 {
		t.Errorf("the labels of the target = %+v", got)
	}
}

func TestMoveIntoAFullProjectMySQL(t *testing.T) {
	f := newLabelProjects(t)
	ctx := t.Context()
	a, b, c := f.label(t, 1, "a", "#000001"), f.label(t, 1, "b", "#000002"), f.label(t, 1, "c", "#000003")
	two, one, another := f.item(t, 1, a, b), f.item(t, 1, a), f.item(t, 1, c)
	f.fill(t, f.p2, 0, MaxProjectLabels-1)
	refused := func(it Item) {
		t.Helper()
		labels := must(f.r.ListLabels(ctx, f.p2))(t)
		if _, err := f.r.UpdateItem(ctx, it.ID, ItemPatch{ProjectID: &f.p2}); !errors.Is(err, ErrLabelMoveLimit) {
			t.Fatalf("= %v, want ErrLabelMoveLimit", err)
		}
		got := must(f.r.GetItem(ctx, it.ID))(t)
		if got.ProjectID != 1 || got.Number != it.Number || !slices.Equal(got.Labels, it.Labels) {
			t.Errorf("a refused move changed the item: %+v", got)
		}
		if after := must(f.r.ListLabels(ctx, f.p2))(t); !slices.Equal(after, labels) {
			t.Errorf("a refused move changed the labels of the target")
		}
	}
	refused(two) // 199 + 2
	must(f.r.UpdateItem(ctx, one.ID, ItemPatch{ProjectID: &f.p2}))(t)
	refused(another) // 200 + 1
	f.fill(t, f.p2, MaxProjectLabels, MaxProjectLabels+1)
	third := f.item(t, 1, a) // "a" is in the target now, which is over the limit
	must(f.r.UpdateItem(ctx, third.ID, ItemPatch{ProjectID: &f.p2}))(t)
}

// Moves race with every other writer of the target's labels: no deadlock, and each name stays unique.
func TestMovesRaceWithLabelWritersMySQL(t *testing.T) {
	f := newLabelProjects(t)
	ctx := context.Background()
	const n = 12
	var items []Item
	var doomed, renamed []Label
	for i := range n {
		name := fmt.Sprintf("race-%d", i)
		items = append(items, f.item(t, 1, f.label(t, 1, name, "#000001")))
		if i%2 == 0 {
			doomed = append(doomed, f.label(t, f.p2, name, "#000002"))
		} else {
			renamed = append(renamed, f.label(t, f.p2, "old-"+name, "#000002"))
		}
	}
	errs := make(chan error, 4*n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			_, err := f.r.UpdateItem(ctx, items[i].ID, ItemPatch{ProjectID: &f.p2})
			errs <- err
		})
		wg.Go(func() {
			_, err := f.r.CreateLabel(ctx, f.p2, LabelInput{Name: fmt.Sprintf("race-%d", i), Color: "#000003"})
			if errors.Is(err, ErrLabelDuplicate) {
				err = nil
			}
			errs <- err
		})
	}
	for _, l := range doomed {
		wg.Go(func() { errs <- f.r.DeleteLabel(ctx, l.ID) })
	}
	for i, l := range renamed {
		wg.Go(func() {
			name := fmt.Sprintf("race-%d", 2*i+1)
			_, err := f.r.UpdateLabel(ctx, l.ID, LabelPatch{Name: &name})
			if errors.Is(err, ErrLabelDuplicate) {
				err = nil
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if n := scalar[int](t, f.r.DB, foreignLabelsCount); n != 0 {
		t.Errorf("%d items carry a label of another project", n)
	}
}
