package kanban

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// countFullItemRepo counts heavy vs light paths for content GET (#188).
type countFullItemRepo struct {
	*memoryRepo
	fullN     int
	aclN      int
	listProjN int
	existsN   int
}

func (r *countFullItemRepo) GetItemByNumber(ctx context.Context, number, projectID int64) (Item, error) {
	r.fullN++
	return r.memoryRepo.GetItemByNumber(ctx, number, projectID)
}

func (r *countFullItemRepo) GetItemACLByNumber(ctx context.Context, number, projectID int64) (Item, error) {
	r.aclN++
	return r.memoryRepo.GetItemACLByNumber(ctx, number, projectID)
}

func (r *countFullItemRepo) ListProjects(ctx context.Context) ([]Project, error) {
	r.listProjN++
	return r.memoryRepo.ListProjects(ctx)
}

func (r *countFullItemRepo) ProjectExists(ctx context.Context, id int64) (bool, error) {
	r.existsN++
	return r.memoryRepo.ProjectExists(ctx, id)
}

func TestAttachmentContentUsesACLByNumberNotFullItem(t *testing.T) {
	base := fresh()
	blobs := NewMemoryBlobStorage()
	repo := &countFullItemRepo{memoryRepo: base}
	h := NewHandler(repo, WithBlobStorage(blobs))
	card, err := repo.CreateItem(t.Context(), ItemInput{
		Title: "img", ColumnID: 1, Description: "huge description body that must not be required for content GET",
	})
	if err != nil {
		t.Fatal(err)
	}
	w := postPNG(t, h, card.Number, "description", "pic.png", pngBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d %s", w.Code, w.Body)
	}
	var att Attachment
	if err = json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	repo.fullN, repo.aclN = 0, 0
	rec := getContent(h, card.Number, att.ID, "", HandlerTestSessionID)
	if rec.Code != http.StatusOK {
		t.Fatalf("content=%d %s", rec.Code, rec.Body)
	}
	if repo.fullN != 0 {
		t.Fatalf("GetItemByNumber called %d times; want 0 on content GET", repo.fullN)
	}
	if repo.aclN == 0 {
		t.Fatalf("GetItemACLByNumber not called")
	}
	// ResponseController Set*Deadline returns ErrNotSupported on httptest; setAttachmentContentDeadlines
	// treats that as OK so Copy still runs (production server supports deadlines).
}

func TestAttachmentContentUsesProjectExistsNotListProjects(t *testing.T) {
	base := fresh()
	blobs := NewMemoryBlobStorage()
	repo := &countFullItemRepo{memoryRepo: base}
	h := NewHandler(repo, WithBlobStorage(blobs))
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "img", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := postPNG(t, h, card.Number, "description", "pic.png", pngBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d %s", w.Code, w.Body)
	}
	var att Attachment
	if err = json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	repo.listProjN, repo.existsN = 0, 0
	path := "/api/items/by-number/" + strconv.FormatInt(card.Number, 10) +
		"/attachments/" + strconv.FormatInt(att.ID, 10) + "/content?projectId=1"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("content=%d %s", rec.Code, rec.Body)
	}
	if repo.listProjN != 0 {
		t.Fatalf("ListProjects called %d times; want 0 on content GET", repo.listProjN)
	}
	if repo.existsN == 0 {
		t.Fatalf("ProjectExists not called")
	}
}
