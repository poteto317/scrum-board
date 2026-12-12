package kanban

import (
	"context"
	"slices"
	"testing"
	"time"
)

// checkLivingItemsAfterContract is the contract of ListLivingItemsAfter, run against the in-memory and the MySQL
// repository. living are the ascending ids of the live items the test created; base is smaller than all of them
// (other rows may exist below it). Deleted and archived items the test created must not be among the answers.
func checkLivingItemsAfterContract(t *testing.T, repo Repository, base int64, living []int64) {
	t.Helper()
	ctx := context.Background()
	idsOf := func(items []Item) []int64 {
		out := []int64{}
		for _, it := range items {
			out = append(out, it.ID)
		}
		return out
	}
	for _, tc := range []struct {
		name    string
		afterID int64
		limit   int
		want    []int64
	}{
		{"all", base, 100, living},
		{"first two", base, 2, living[:2]},
		{"next two", living[1], 2, living[2:4]},
		{"limit one", living[0], 1, living[1:2]},
		{"after the last", living[len(living)-1], 5, []int64{}},
	} {
		items, err := repo.ListLivingItemsAfter(ctx, tc.afterID, tc.limit)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := idsOf(items); !slices.Equal(got, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	for _, limit := range []int{0, -1} {
		if _, err := repo.ListLivingItemsAfter(ctx, base, limit); err == nil {
			t.Fatalf("limit %d must be an error", limit)
		}
	}
}

func TestMemoryListLivingItemsAfterContract(t *testing.T) {
	repo := fresh()
	now := time.Now().UTC()
	for _, id := range []int64{21, 5, 12, 9, 20} {
		repo.cards[id] = Item{ID: id, Number: id, ColumnID: 1, ProjectID: 1, Title: "live"}
	}
	repo.cards[7] = Item{ID: 7, Number: 7, ColumnID: 1, ProjectID: 1, Title: "deleted", DeletedAt: &now}
	repo.cards[10] = Item{ID: 10, Number: 10, ColumnID: 1, ProjectID: 1, Title: "archived", ArchivedAt: &now}
	checkLivingItemsAfterContract(t, repo, 4, []int64{5, 9, 12, 20, 21})
}
