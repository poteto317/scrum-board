package kanban

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

func TestCommentCascadeAndHistoryUnchangedMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	repo := MySQLRepository{DB: db}
	h := NewHandler(repo)

	created := request(h, "POST", "/api/items", `{"title":"c","description":"d","columnId":1}`)
	if created.Code != 201 {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var card Item
	if err := json.Unmarshal(created.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	base := "/api/items/by-number/" + strconv.FormatInt(card.Number, 10) + "/comments"
	histPath := "/api/items/by-number/" + strconv.FormatInt(card.Number, 10) + "/history"

	beforeHist := request(h, "GET", histPath, "")
	if beforeHist.Code != 200 {
		t.Fatalf("history before: %d", beforeHist.Code)
	}
	var hist struct {
		Events []json.RawMessage `json:"events"`
	}
	if err := json.Unmarshal(beforeHist.Body.Bytes(), &hist); err != nil {
		t.Fatal(err)
	}
	beforeCount := len(hist.Events)

	post := request(h, "POST", base, `{"author":"A","body":"hello"}`)
	if post.Code != 201 {
		t.Fatalf("post: %d %s", post.Code, post.Body.String())
	}
	var c Comment
	if err := json.Unmarshal(post.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	patch := request(h, "PATCH", base+"/"+strconv.FormatInt(c.ID, 10), `{"body":"hello2"}`)
	if patch.Code != 200 {
		t.Fatalf("patch: %d", patch.Code)
	}
	del := request(h, "DELETE", base+"/"+strconv.FormatInt(c.ID, 10), "")
	if del.Code != 204 {
		t.Fatalf("delete: %d", del.Code)
	}

	afterHist := request(h, "GET", histPath, "")
	if err := json.Unmarshal(afterHist.Body.Bytes(), &hist); err != nil {
		t.Fatal(err)
	}
	if len(hist.Events) != beforeCount {
		t.Fatalf("history changed: before=%d after=%d", beforeCount, len(hist.Events))
	}

	post2 := request(h, "POST", base, `{"body":"cascade-me"}`)
	if post2.Code != 201 {
		t.Fatalf("post2: %d", post2.Code)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM item_comments WHERE item_id=?`, card.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("want 1 comment, got %d", n)
	}
	if w := request(h, "DELETE", "/api/items/"+strconv.FormatInt(card.ID, 10), ""); w.Code != 204 {
		t.Fatalf("delete item: %d", w.Code)
	}
	// Soft delete keeps the row; comments remain until hard delete / purge CASCADE.
	if err := db.QueryRow(`SELECT COUNT(*) FROM item_comments WHERE item_id=?`, card.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("soft delete should keep comments, got %d", n)
	}
	if err := (MySQLRepository{DB: db}).HardDeleteItem(t.Context(), card.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM item_comments WHERE item_id=?`, card.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("hard delete cascade want 0, got %d", n)
	}
}

func TestMySQLListCommentsPageKeyset(t *testing.T) {
	db := mysqlTestDB(t, "")
	repo := MySQLRepository{DB: db}
	ctx := context.Background()
	card, err := repo.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "comment-page"})
	if err != nil {
		t.Fatal(err)
	}
	baseTime := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	var ids []int64
	for i := 0; i < commentListPageSize+2; i++ {
		c, err := repo.CreateComment(ctx, card.ID, "A", "b"+strconv.Itoa(i), 1)
		if err != nil {
			t.Fatal(err)
		}
		at := baseTime.Add(time.Duration(i) * time.Second)
		if _, err := db.ExecContext(ctx, `UPDATE item_comments SET created_at=?, updated_at=? WHERE id=?`, at, at, c.ID); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}

	page, err := repo.ListCommentsPage(ctx, card.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Comments) != commentListPageSize {
		t.Fatalf("newest len=%d", len(page.Comments))
	}
	wantOldest := ids[len(ids)-commentListPageSize]
	wantNewest := ids[len(ids)-1]
	if page.Comments[0].ID != wantOldest || page.Comments[len(page.Comments)-1].ID != wantNewest {
		t.Fatalf("newest bounds first=%d last=%d want %d..%d", page.Comments[0].ID, page.Comments[len(page.Comments)-1].ID, wantOldest, wantNewest)
	}
	if page.NextBefore != wantOldest {
		t.Fatalf("nextBefore=%d want %d", page.NextBefore, wantOldest)
	}

	older, err := repo.ListCommentsPage(ctx, card.ID, page.NextBefore)
	if err != nil {
		t.Fatal(err)
	}
	if len(older.Comments) != 2 || older.NextBefore != 0 {
		t.Fatalf("older len=%d nextBefore=%d", len(older.Comments), older.NextBefore)
	}
	if older.Comments[0].ID != ids[0] || older.Comments[1].ID != ids[1] {
		t.Fatalf("older ids=%v,%v want %d,%d", older.Comments[0].ID, older.Comments[1].ID, ids[0], ids[1])
	}

	listed, err := repo.ListComments(ctx, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != commentListPageSize || listed[0].ID != wantOldest || listed[len(listed)-1].ID != wantNewest {
		t.Fatalf("ListComments len=%d first=%v last=%v", len(listed), listed[0].ID, listed[len(listed)-1].ID)
	}
}
