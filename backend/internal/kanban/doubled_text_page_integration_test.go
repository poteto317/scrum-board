package kanban

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMySQLListLivingItemsAfter(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	project, err := r.CreateProject(ctx, fmt.Sprintf("living-after-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	label, err := r.CreateLabel(ctx, LabelInput{Name: fmt.Sprintf("living-%d", time.Now().UnixNano()), Color: "#336699"})
	if err != nil {
		t.Fatal(err)
	}
	var created []Item
	for i := range 7 {
		in := ItemInput{ColumnID: 1, ProjectID: &project.ID, Title: fmt.Sprintf("living after %d", i)}
		if i == 2 {
			in.LabelIDs = []int64{label.ID}
		}
		it, err := r.CreateItem(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		created = append(created, it)
	}
	// created[1] is deleted and created[4] archived: neither may come back.
	if err := r.DeleteItem(ctx, created[1].ID); err != nil {
		t.Fatal(err)
	}
	mustExec(t, r.DB, "UPDATE items SET archived_at=UTC_TIMESTAMP(6) WHERE id=?", created[4].ID)
	var living []int64
	for i, it := range created {
		if i != 1 && i != 4 {
			living = append(living, it.ID)
		}
	}
	slices.Sort(living)
	checkLivingItemsAfterContract(t, r, living[0]-1, living)

	items, err := r.ListLivingItemsAfter(ctx, living[0]-1, 100)
	if err != nil {
		t.Fatal(err)
	}
	var labelled int
	for _, it := range items {
		if it.ID == created[2].ID {
			if len(it.Labels) != 1 || it.Labels[0].ID != label.ID {
				t.Fatalf("the label is not attached: %+v", it.Labels)
			}
			labelled++
		}
	}
	if labelled != 1 {
		t.Fatalf("the labelled item came back %d times", labelled)
	}
}

// The page query must read in id order without a sort or a temporary table. The table is filled enough that the
// plan does not depend on what other tests left in it.
func TestMySQLListLivingItemsAfterPlan(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	project, err := r.CreateProject(ctx, fmt.Sprintf("living-plan-%d", stamp))
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := r.CreateUser(ctx, UserCreateInput{LoginName: fmt.Sprintf("living-plan-%d", stamp), Password: "pw-for-test-1", DisplayName: "viewer", Role: RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	insertSearchItems(t, r, project.ID, viewer.ID, 10000)
	seedItemNumbers(t, r, [2]int64{project.ID, project.ID})
	mustExec(t, r.DB, "ALTER TABLE items STATS_SAMPLE_PAGES=200")
	mustExec(t, r.DB, "ANALYZE TABLE items, item_numbers")
	var minID int64
	if err := r.DB.QueryRow("SELECT MIN(id) FROM items WHERE project_id=?", project.ID).Scan(&minID); err != nil {
		t.Fatal(err)
	}
	for _, afterID := range []int64{0, minID + 5000} {
		plan := explainSearch(t, r.DB, livingItemsAfterSQL, []any{afterID, doubledTextPageSize})
		for _, row := range plan {
			if strings.Contains(row["Extra"], "filesort") || strings.Contains(row["Extra"], "Using temporary") {
				t.Fatalf("afterID %d: the plan sorts or uses a temporary table: %v", afterID, plan)
			}
		}
	}
}
