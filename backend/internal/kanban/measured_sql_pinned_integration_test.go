package kanban

import (
	"context"
	"testing"
)

// The near-constant tests only cap the measured SQL count, so a hook call that silently disappears
// (or moves to another path) keeps them green. This pins the exact count of every measured path on
// a fresh schema, so each hook call site has a test that fails when it is removed.
func TestMeasuredSQLCountPerPathMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	if err := r.InitializeItemPositions(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeNumbers(ctx); err != nil {
		t.Fatal(err)
	}
	seedColumnCards(t, r, 1, 20)
	seedColumnCards(t, r, 2, 3)

	check := func(name string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s: measured SQL = %d, want %d", name, got, want)
		}
	}
	check("reorder within one column",
		countReorderMeasured(t, r, []ItemColumnOrder{{ColumnID: 1, ItemIDs: reverseIDs(t, r, 1)}}), 4)

	ids1, ids2 := reverseIDs(t, r, 1), reverseIDs(t, r, 2)
	check("reorder moving a card to another column",
		countReorderMeasured(t, r, []ItemColumnOrder{
			{ColumnID: 1, ItemIDs: ids1[1:]},
			{ColumnID: 2, ItemIDs: append([]int64{ids1[0]}, ids2...)},
		}), 5)

	check("backlog reorder", countBacklogReorderMeasured(t, r, reverseCopy(seedActiveBacklogCards(t, r, 20))), 5)

	ids := seedColumnCardsExact(t, r, 3, 5)
	check("compact after a column change", countCompactMeasured(t, r, ids[0], 2), 2)
}
