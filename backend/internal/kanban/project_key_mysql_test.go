package kanban

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestMySQLProjectKeyAfterMove(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	ctx := t.Context()
	c, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "move"})
	if err != nil {
		t.Fatal(err)
	}
	old := context.WithValue(ctx, keyProject, c.ProjectID)
	p, err := r.CreateProject(ctx, "destination")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.UpdateItem(ctx, c.ID, ItemPatch{ProjectID: &p.ID}); err != nil {
		t.Fatal(err)
	}
	user := apiKeyTestUser(t, r, "commenter", RoleMember)
	comment, err := r.CreateComment(ctx, c.ID, "author", "private", user.ID)
	if err != nil {
		t.Fatal(err)
	}
	blobs := NewMemoryBlobStorage()
	a, err := r.CreateAttachment(ctx, blobs, c.ID, "description", nil, "a.png", "image/png", 0, bytes.NewReader(pngBytes()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if list, err := r.ListComments(old, c.ID); err != nil || len(list) != 0 {
		t.Fatalf("comments: %v %v", list, err)
	}
	if _, err := r.GetComment(old, c.ID, comment.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if list, err := r.ListAttachments(old, c.ID); err != nil || len(list) != 0 {
		t.Fatalf("attachments: %v %v", list, err)
	}
	if _, err := r.GetAttachment(old, c.ID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, _, err := r.OpenAttachmentContent(old, blobs, c.ID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := r.DeleteComment(old, c.ID, comment.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := r.DeleteItem(old, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	now := context.WithValue(ctx, keyProject, p.ID)
	if _, err := r.GetAttachment(now, c.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetComment(now, c.ID, comment.ID); err != nil {
		t.Fatal(err)
	}
}
