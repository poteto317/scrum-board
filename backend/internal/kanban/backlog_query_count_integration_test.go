package kanban

import (
	"context"
	"fmt"
	"testing"
)

func countBacklogReorderMeasured(t *testing.T, r MySQLRepository, order []int64) int {
	t.Helper()
	n := 0
	r.measure.backlog = func() { n++ } // r is this helper's own copy
	if _, err := r.ReorderBacklog(context.Background(), order); err != nil {
		t.Fatal(err)
	}
	return n
}

func seedActiveBacklogCards(t *testing.T, r MySQLRepository, n int) []int64 {
	t.Helper()
	ctx := context.Background()
	cards, err := r.Backlog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
	}
	for len(ids) < n {
		c, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: fmt.Sprintf("backlog-q-%d", len(ids))})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	return ids
}

func reverseCopy(ids []int64) []int64 {
	out := make([]int64, len(ids))
	for i, id := range ids {
		out[len(ids)-1-i] = id
	}
	return out
}

func TestReorderBacklogQueryCountNearConstantMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	if err := r.InitializeItemPositions(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeNumbers(ctx); err != nil {
		t.Fatal(err)
	}

	ids20 := seedActiveBacklogCards(t, r, 20)
	count20 := countBacklogReorderMeasured(t, r, reverseCopy(ids20))

	ids80 := seedActiveBacklogCards(t, r, 80)
	reversed80 := reverseCopy(ids80)
	count80 := countBacklogReorderMeasured(t, r, reversed80)
	assertMeasuredSQLNearConstant(t, count20, count80)

	// A reorder that moves cards runs 5 measured statements: all-columns lock, active project, plain position
	// SELECT, CASE UPDATE, changed-cards read. The row-lock reads of the whole project are gone (card #316).
	const wantChanged = 5
	if count80 != wantChanged || count20 != wantChanged {
		t.Fatalf("changed reorder measured count20=%d count80=%d want %d each", count20, count80, wantChanged)
	}

	// Same order again: nothing to UPDATE and nothing to read back, so only the first 3 statements run.
	const wantNoop = 3
	countSame := countBacklogReorderMeasured(t, r, reversed80)
	if countSame != wantNoop {
		t.Fatalf("noop reorder measured=%d want %d (lock, active project, positions)", countSame, wantNoop)
	}
}
