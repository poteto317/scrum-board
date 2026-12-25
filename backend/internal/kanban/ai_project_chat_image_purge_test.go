package kanban

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPurgeExpiredPendingProjectAIChatImagesMemory(t *testing.T) {
	r := fresh()
	now := time.Now().UTC()
	old, err := r.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", []byte("old"))
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := r.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", []byte("boundary"))
	if err != nil {
		t.Fatal(err)
	}
	freshImg, err := r.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", []byte("fresh"))
	if err != nil {
		t.Fatal(err)
	}
	linked, err := r.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", []byte("linked"))
	if err != nil {
		t.Fatal(err)
	}
	// Only now: creating an image drops the expired ones of the user.
	row := r.projectAIChatImages[old.ID]
	row.meta.CreatedAt = now.Add(-25 * time.Hour)
	r.projectAIChatImages[old.ID] = row
	row = r.projectAIChatImages[boundary.ID]
	row.meta.CreatedAt = now.Add(-24 * time.Hour)
	r.projectAIChatImages[boundary.ID] = row
	row = r.projectAIChatImages[linked.ID]
	mid := int64(99)
	row.meta.MessageID = &mid
	row.meta.CreatedAt = now.Add(-48 * time.Hour)
	r.projectAIChatImages[linked.ID] = row

	cutoff := now.Add(-projectAIChatImagePendingTTL)
	n, err := r.PurgeExpiredPendingProjectAIChatImages(t.Context(), cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("purged=%d want 2", n)
	}
	if _, ok := r.projectAIChatImages[old.ID]; ok {
		t.Fatal("old pending should be gone")
	}
	if _, ok := r.projectAIChatImages[boundary.ID]; ok {
		t.Fatal("boundary pending should be gone")
	}
	if _, ok := r.projectAIChatImages[freshImg.ID]; !ok {
		t.Fatal("fresh pending should remain")
	}
	if _, ok := r.projectAIChatImages[linked.ID]; !ok {
		t.Fatal("linked should remain")
	}
}

func TestPurgeAIChatImagesHTTP(t *testing.T) {
	r := fresh()
	now := time.Now().UTC()
	img, err := r.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	row := r.projectAIChatImages[img.ID]
	row.meta.CreatedAt = now.Add(-30 * time.Hour)
	r.projectAIChatImages[img.ID] = row
	h := NewHandler(r)
	if w := requestAnon(h, "POST", "/api/ai-chat-images/purge", "{}"); w.Code != 403 {
		t.Fatalf("anon: %d", w.Code)
	}
	w := requestScheduler(h, "POST", "/api/ai-chat-images/purge", "{}")
	if w.Code != 200 {
		t.Fatalf("scheduler: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Purged int64 `json:"purged"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Purged != 1 {
		t.Fatalf("purged=%d", body.Purged)
	}
}
