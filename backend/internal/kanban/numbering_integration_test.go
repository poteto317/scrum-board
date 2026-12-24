package kanban

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"
)

func mustInit(t *testing.T, r MySQLRepository) {
	t.Helper()
	if err := r.InitializeNumbers(context.Background()); err != nil {
		t.Fatal(err)
	}
}
func TestMySQLNumberingFresh(t *testing.T) {
	db := mysqlTestDB(t, "_fresh")
	r := MySQLRepository{DB: db}
	mustInit(t, r)
	c, err := r.CreateItem(context.Background(), ItemInput{ColumnID: 1, Title: "first user task"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Number != 2 {
		t.Fatalf("first user card number=%d, want 2", c.Number)
	}
	mustInit(t, r)
	c2, err := r.GetItem(context.Background(), c.ID)
	if err != nil || c2.Number != 2 {
		t.Fatalf("restart changed number: %+v %v", c2, err)
	}
}
func TestMySQLNumberingBackfillsPartiallyNumberedCards(t *testing.T) {
	db := mysqlTestDB(t, "_fresh")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	mustInit(t, r)
	// Cards left unnumbered by a rollback to the old version: ID order is the reverse of creation order.
	for _, c := range []struct {
		id      int64
		minutes int
	}{{40, 3}, {50, 1}, {51, 1}} {
		if _, err := db.Exec(`INSERT INTO items(id,column_id,title,description,created_at,updated_at,project_id)
 SELECT ?,1,'unnumbered','',DATE_ADD(created_at,INTERVAL ? MINUTE),DATE_ADD(created_at,INTERVAL ? MINUTE),1 FROM items WHERE id=1`, c.id, c.minutes, c.minutes); err != nil {
			t.Fatal(err)
		}
	}
	mustInit(t, r)
	for id, want := range map[int64]int64{1: 1, 50: 2, 51: 3, 40: 4} {
		if c, err := r.GetItem(ctx, id); err != nil || c.Number != want {
			t.Fatalf("id %d: number %+v, want %d (%v)", id, c, want, err)
		}
	}
	created, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "after backfill"})
	if err != nil || created.Number != 5 {
		t.Fatalf("number after backfill: %+v %v", created, err)
	}
	// A counter behind the highest issued number must never hand out an issued number again.
	if _, err = db.Exec("UPDATE item_number_sequence SET next_number=2 WHERE project_id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO items(id,column_id,title,description,created_at,updated_at,project_id)
 SELECT 60,1,'behind counter','',created_at,updated_at,1 FROM items WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	mustInit(t, r)
	if c, err := r.GetItem(ctx, 60); err != nil || c.Number != 6 {
		t.Fatalf("stale counter reused a number: %+v %v", c, err)
	}
	if _, err = db.Exec("UPDATE item_number_sequence SET next_number=1 WHERE project_id=1"); err != nil {
		t.Fatal(err)
	}
	mustInit(t, r)
	var next int64
	if err = db.QueryRow("SELECT next_number FROM item_number_sequence WHERE project_id=1").Scan(&next); err != nil || next != 7 {
		t.Fatalf("counter not repaired: %d %v", next, err)
	}
}
func TestMySQLNumberingLegacyAndConcurrency(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	for _, id := range []int64{17, 18} {
		_, err := db.Exec(`INSERT INTO items(id,column_id,title,description,created_at,updated_at,project_id)
 SELECT ?,1,?, 'keep description',DATE_ADD(created_at,INTERVAL 1 MINUTE),DATE_ADD(created_at,INTERVAL 1 MINUTE),1 FROM items WHERE id=1`, id, "legacy title")
		if err != nil {
			t.Fatal(err)
		}
	}
	type original struct {
		ID, ColumnID         int64
		Title, Description   string
		CreatedAt, UpdatedAt time.Time
	}
	before := map[int64]original{}
	rows, err := db.Query("SELECT id,column_id,title,description,created_at,updated_at FROM items")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var c original
		if err = rows.Scan(&c.ID, &c.ColumnID, &c.Title, &c.Description, &c.CreatedAt, &c.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		before[c.ID] = c
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	mustInit(t, r)
	for index, id := range []int64{1, 17, 18} {
		c, err := r.GetItem(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if c.Number != int64(index+1) {
			t.Fatalf("id %d number %d", id, c.Number)
		}
		got := original{c.ID, c.ColumnID, c.Title, c.Description, c.CreatedAt, c.UpdatedAt}
		if !reflect.DeepEqual(got, before[id]) {
			t.Fatalf("migration changed original card: %+v", got)
		}
	}
	// The public number, not the internal ID, selects the card; unissued numbers never fall back to an ID.
	for number, id := range map[int64]int64{1: 1, 2: 17, 3: 18} {
		c, err := r.GetItemByNumber(ctx, number, 1)
		if err != nil || c.ID != id || c.Number != number {
			t.Fatalf("by-number %d: %+v %v", number, c, err)
		}
	}
	if _, err = r.GetItemByNumber(ctx, 18, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("number 18 must not resolve to internal ID 18: %v", err)
	}
	mustInit(t, r)
	if _, err = r.CreateItem(ctx, ItemInput{ColumnID: 999999, Title: "invalid column"}); !errors.Is(err, ErrColumn) {
		t.Fatalf("wrong failure %v", err)
	}
	// A failure after the cards INSERT must roll the card and number back together.
	if _, err = db.Exec(`ALTER TABLE item_numbers ADD CONSTRAINT reject_new_number CHECK (item_number <= 3)`); err != nil {
		t.Fatal(err)
	}
	if _, err = r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "must roll back"}); err == nil {
		t.Fatal("expected check constraint failure")
	}
	if _, err = db.Exec("ALTER TABLE item_numbers DROP CHECK reject_new_number"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow("SELECT COUNT(*) FROM items").Scan(&count); err != nil || count != 3 {
		t.Fatalf("failed create left card: %d %v", count, err)
	}
	c, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "number four"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Number != 4 || c.ID <= 4 {
		t.Fatalf("number is tied to internal ID: %+v", c)
	}
	const writers = 20
	result := make(chan Item, writers)
	errs := make(chan error, writers+4)
	var wg sync.WaitGroup
	for range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			card, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "parallel"})
			if err != nil {
				errs <- err
				return
			}
			result <- card
		}()
	}
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := r.InitializeNumbers(ctx); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(result)
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if t.Failed() {
		return
	}
	numbers := []int{}
	var highest Item
	for card := range result {
		numbers = append(numbers, int(card.Number))
		if card.Number > highest.Number {
			highest = card
		}
	}
	sort.Ints(numbers)
	if len(numbers) != writers {
		t.Fatal(numbers)
	}
	for i, n := range numbers {
		if n != i+5 {
			t.Fatalf("non-consecutive numbers %v", numbers)
		}
	}
	if err = r.DeleteItem(ctx, highest.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = r.GetItemByNumber(ctx, highest.Number, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted number still resolves: %v", err)
	}
	mustInit(t, r)
	next, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "after deletion"})
	if err != nil || next.Number != 25 {
		t.Fatalf("deleted number reused: %+v %v", next, err)
	}
	if byNumber, err := r.GetItemByNumber(ctx, 25, 1); err != nil || byNumber.ID != next.ID {
		t.Fatalf("by-number 25: %+v %v", byNumber, err)
	}
	doing := int64(2)
	updated, err := r.UpdateItem(ctx, 17, ItemPatch{ColumnID: &doing})
	if err != nil || updated.Number != 2 || updated.ID != 17 {
		t.Fatalf("update changed identity: %+v %v", updated, err)
	}
	board, err := r.Board(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, card := range board.Items {
		if card.Number < 1 {
			t.Fatal("board omits number", card)
		}
	}
}

func TestMySQLPerProjectNumbers(t *testing.T) {
	db := mysqlTestDB(t, "_fresh")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	mustInit(t, r)
	mainID := int64(1)
	other, err := r.CreateProject(ctx, "other")
	if err != nil {
		t.Fatal(err)
	}
	// Schema seed already has ITEM-001 in main; next main card is 2. Other project starts at 1.
	mainCard, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "main one", ProjectID: &mainID})
	if err != nil || mainCard.Number != 2 {
		t.Fatalf("main create: %+v %v", mainCard, err)
	}
	otherCard, err := r.CreateItem(ctx, ItemInput{ColumnID: columnIn(t, r, other.ID, "Todo"), Title: "other one", ProjectID: &other.ID})
	if err != nil || otherCard.Number != 1 {
		t.Fatalf("other create: %+v %v", otherCard, err)
	}
	assertItemNumbersProjectIDSync(t, db)
	moved, err := r.UpdateItem(ctx, mainCard.ID, ItemPatch{ProjectID: &other.ID})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Number != 2 {
		t.Fatalf("moved number=%d want 2", moved.Number)
	}
	gotMain, err := r.GetItem(ctx, mainCard.ID)
	if err != nil || gotMain.Number != 2 || gotMain.ProjectID != other.ID {
		t.Fatalf("moved item: %+v %v", gotMain, err)
	}
	if otherCard.Number != 1 {
		t.Fatalf("other card renumbered: %+v", otherCard)
	}
	if by, err := r.GetItemByNumber(ctx, 2, mainID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("source gap filled? %+v %v", by, err)
	}
	if by, err := r.GetItemByNumber(ctx, 1, other.ID); err != nil || by.ID != otherCard.ID {
		t.Fatalf("other still #1: %+v %v", by, err)
	}
	if by, err := r.GetItemByNumber(ctx, 2, other.ID); err != nil || by.ID != mainCard.ID {
		t.Fatalf("moved resolves as #2: %+v %v", by, err)
	}
	idBefore := gotMain.ID
	numBefore := gotMain.Number
	mustInit(t, r)
	after, err := r.GetItem(ctx, mainCard.ID)
	if err != nil || after.ID != idBefore || after.Number != numBefore {
		t.Fatalf("second init moved numbers: %+v %v", after, err)
	}
	assertItemNumbersProjectIDSync(t, db)
}

func assertItemNumbersProjectIDSync(t *testing.T, db *sql.DB) {
	t.Helper()
	var bad int
	err := db.QueryRow(`SELECT COUNT(*) FROM item_numbers n
JOIN items c ON c.id=n.item_id WHERE n.project_id <> c.project_id`).Scan(&bad)
	if err != nil {
		t.Fatal(err)
	}
	if bad != 0 {
		t.Fatalf("%d item_numbers rows out of sync with items.project_id", bad)
	}
}
