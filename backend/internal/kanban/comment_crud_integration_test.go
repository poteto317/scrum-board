package kanban

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

// seedCommentBody is the body of the comment that seedItemWithComment creates.
const seedCommentBody = "first"

// seedItemWithComment creates a card in column 1 (the seeded first column) with one comment on it.
func seedItemWithComment(t *testing.T, r MySQLRepository, title string) (Item, Comment) {
	t.Helper()
	ctx := context.Background()
	item, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	c, err := r.CreateComment(ctx, item.ID, "tester", seedCommentBody, 0)
	if err != nil {
		t.Fatal(err)
	}
	return item, c
}

// storedCommentBody reads the body straight from item_comments; ok is false when the row does not exist.
func storedCommentBody(t *testing.T, r MySQLRepository, id int64) (string, bool) {
	t.Helper()
	var body string
	err := r.DB.QueryRow(`SELECT body FROM item_comments WHERE id=?`, id).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return body, true
}

// inactiveComment is a comment on a card that can no longer be written to.
type inactiveComment struct {
	name    string
	item    Item
	comment Comment
}

// commentsOnInactiveCards seeds two cards with a comment each and returns them: one archived, one soft-deleted.
func commentsOnInactiveCards(t *testing.T, r MySQLRepository) []inactiveComment {
	t.Helper()
	archivedItem, archived := seedItemWithComment(t, r, "archived-card")
	deletedItem, deleted := seedItemWithComment(t, r, "deleted-card")
	if _, err := r.DB.Exec(`UPDATE items SET archived_at=UTC_TIMESTAMP(3) WHERE id=?`, archivedItem.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteItem(context.Background(), deletedItem.ID); err != nil {
		t.Fatal(err)
	}
	return []inactiveComment{{"archived", archivedItem, archived}, {"deleted", deletedItem, deleted}}
}

func TestMySQLGetComment(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	item, c := seedItemWithComment(t, r, "get-a")
	other, _ := seedItemWithComment(t, r, "get-b")

	got, err := r.GetComment(ctx, item.ID, c.ID)
	if err != nil || got.ID != c.ID || got.Body != seedCommentBody || got.ItemID != item.ID {
		t.Fatalf("get = %+v %v", got, err)
	}
	if _, err := r.GetComment(ctx, other.ID, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("comment of another item: want ErrNotFound, got %v", err)
	}
	if _, err := r.GetComment(ctx, item.ID, c.ID+100000); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown comment: want ErrNotFound, got %v", err)
	}
}

func TestMySQLUpdateComment(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	item, c := seedItemWithComment(t, r, "upd-a")
	other, _ := seedItemWithComment(t, r, "upd-b")

	// A different body is saved. A nil or identical body makes RowsAffected 0 and yields ErrNotFound (a known bug,
	// listed in docs/verification.md), so that behavior is deliberately not asserted.
	next := "second"
	got, err := r.UpdateComment(ctx, item.ID, c.ID, &next)
	if err != nil || got.Body != "second" {
		t.Fatalf("update = %+v %v", got, err)
	}
	if body, _ := storedCommentBody(t, r, c.ID); body != "second" {
		t.Fatalf("stored body %q", body)
	}

	hijack := "hijack"
	if _, err := r.UpdateComment(ctx, other.ID, c.ID, &hijack); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another item's id: want ErrNotFound, got %v", err)
	}
	if _, err := r.UpdateComment(ctx, item.ID, c.ID+100000, &hijack); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown comment: want ErrNotFound, got %v", err)
	}
	if body, _ := storedCommentBody(t, r, c.ID); body != "second" {
		t.Fatalf("a rejected update changed the body to %q", body)
	}
}

func TestMySQLUpdateCommentRejectsInactiveCards(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	for _, ic := range commentsOnInactiveCards(t, r) {
		t.Run(ic.name, func(t *testing.T) {
			body := "hijack"
			if _, err := r.UpdateComment(context.Background(), ic.item.ID, ic.comment.ID, &body); !errors.Is(err, ErrNotFound) {
				t.Errorf("want ErrNotFound, got %v", err)
			}
			if got, _ := storedCommentBody(t, r, ic.comment.ID); got != seedCommentBody {
				t.Errorf("body changed to %q", got)
			}
		})
	}
}

func TestMySQLDeleteComment(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	item, c := seedItemWithComment(t, r, "del-a")
	_, otherComment := seedItemWithComment(t, r, "del-b")

	if err := r.DeleteComment(ctx, item.ID, otherComment.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another item's comment: want ErrNotFound, got %v", err)
	}
	if _, ok := storedCommentBody(t, r, otherComment.ID); !ok {
		t.Fatal("another item's comment must remain")
	}

	if err := r.DeleteComment(ctx, item.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := storedCommentBody(t, r, c.ID); ok {
		t.Fatal("comment must be deleted")
	}
	if err := r.DeleteComment(ctx, item.ID, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: want ErrNotFound, got %v", err)
	}
}

func TestMySQLDeleteCommentRejectsInactiveCards(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	for _, ic := range commentsOnInactiveCards(t, r) {
		t.Run(ic.name, func(t *testing.T) {
			if err := r.DeleteComment(context.Background(), ic.item.ID, ic.comment.ID); !errors.Is(err, ErrNotFound) {
				t.Errorf("want ErrNotFound, got %v", err)
			}
			if _, ok := storedCommentBody(t, r, ic.comment.ID); !ok {
				t.Error("comment must remain")
			}
		})
	}
}
