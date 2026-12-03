package kanban

import (
	"context"
	"strings"
	"testing"
)

// Backlog / Archive / ordered は説明を先頭 listDescriptionRunes（500）文字に切る。
// Board（loadBoard）は boardListDescriptionRunes（160）。いずれもソリューションは空。
// 詳細（GetItem）は全文のまま。
func TestListReadsTrimDescriptionAndDropSolutionMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()

	long := strings.Repeat("あ", listDescriptionRunes+50)
	created, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "trim-seed", Description: long, Solution: "sol"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, items []Item, wantRunes int) {
		t.Helper()
		for _, it := range items {
			if it.ID != created.ID {
				continue
			}
			if want := strings.Repeat("あ", wantRunes); it.Description != want {
				t.Fatalf("%s: description runes=%d want=%d", name, len([]rune(it.Description)), wantRunes)
			}
			if it.Solution != "" {
				t.Fatalf("%s: solution=%q", name, it.Solution)
			}
			return
		}
		t.Fatalf("%s: item %d missing", name, created.ID)
	}
	board, err := r.Board(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("board", board.Items, boardListDescriptionRunes)
	backlog, err := r.Backlog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("backlog", backlog, listDescriptionRunes)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ordered, err := listOrderedCards(ctx, tx, created.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	check("ordered", ordered, listDescriptionRunes)
	full, err := r.GetItem(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if full.Description != long || full.Solution != "sol" {
		t.Fatalf("detail is trimmed: runes=%d solution=%q", len([]rune(full.Description)), full.Solution)
	}
}

func TestListReadsTrimArchivedItemsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()

	long := strings.Repeat("あ", listDescriptionRunes+50)
	created, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "archive-trim-seed", Description: long, Solution: "sol"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE items SET archived_at=UTC_TIMESTAMP(6) WHERE id=?", created.ID); err != nil {
		t.Fatal(err)
	}
	items, _, err := r.ListArchivedItems(ctx, created.ProjectID, maxArchiveListLimit, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got *Item
	for i := range items {
		if items[i].ID == created.ID {
			got = &items[i]
		}
	}
	if got == nil {
		t.Fatalf("archived item %d missing", created.ID)
	}
	if want := strings.Repeat("あ", listDescriptionRunes); got.Description != want {
		t.Fatalf("archive list: description runes=%d", len([]rune(got.Description)))
	}
	if got.Solution != "" {
		t.Fatalf("archive list: solution=%q", got.Solution)
	}
	full, err := r.GetItem(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if full.Description != long || full.Solution != "sol" {
		t.Fatalf("detail is trimmed: runes=%d solution=%q", len([]rune(full.Description)), full.Solution)
	}
}
