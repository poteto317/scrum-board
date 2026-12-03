package kanban

import (
	"encoding/json"
	"strconv"
	"testing"
)

func TestCreateAttachmentsFromAIChatImages(t *testing.T) {
	repo := fresh()
	blobs := NewMemoryBlobStorage()
	h := NewHandler(repo, WithBlobStorage(blobs))
	png := pngBytes()
	img, err := repo.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", png)
	if err != nil {
		t.Fatal(err)
	}
	pid := int64(1)
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &pid, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"imageIds":[` + strconv.FormatInt(img.ID, 10) + `]}`
	w := request(h, "POST", "/api/items/by-number/"+strconv.FormatInt(item.Number, 10)+"/attachments/from-ai-chat-images?projectId=1", body)
	if w.Code != 200 {
		t.Fatalf("status %d %s", w.Code, w.Body.String())
	}
	var res struct {
		Attached int `json:"attached"`
		Failed   int `json:"failed"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Attached != 1 || res.Failed != 0 {
		t.Fatalf("%+v", res)
	}
	list, err := repo.ListAttachments(t.Context(), item.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
}

func TestCreateAttachmentsFromAIChatImagesEmptyIDs(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithBlobStorage(NewMemoryBlobStorage()))
	pid := int64(1)
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &pid, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	w := request(h, "POST", "/api/items/by-number/"+strconv.FormatInt(item.Number, 10)+"/attachments/from-ai-chat-images?projectId=1", `{"imageIds":[]}`)
	if w.Code != 400 {
		t.Fatalf("status %d %s", w.Code, w.Body.String())
	}
}

func TestCreateAttachmentsFromAIChatImagesStorageUnavailable(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithBlobStorage(UnavailableBlobStorage{}))
	png := pngBytes()
	img, err := repo.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", png)
	if err != nil {
		t.Fatal(err)
	}
	pid := int64(1)
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &pid, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"imageIds":[` + strconv.FormatInt(img.ID, 10) + `]}`
	w := request(h, "POST", "/api/items/by-number/"+strconv.FormatInt(item.Number, 10)+"/attachments/from-ai-chat-images?projectId=1", body)
	if w.Code != 503 {
		t.Fatalf("status %d %s", w.Code, w.Body.String())
	}
}

func TestCreateAttachmentsFromAIChatImagesPartialFail(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithBlobStorage(NewMemoryBlobStorage()))
	png := pngBytes()
	img, err := repo.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", png)
	if err != nil {
		t.Fatal(err)
	}
	pid := int64(1)
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &pid, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"imageIds":[` + strconv.FormatInt(img.ID, 10) + `,999999]}`
	w := request(h, "POST", "/api/items/by-number/"+strconv.FormatInt(item.Number, 10)+"/attachments/from-ai-chat-images?projectId=1", body)
	if w.Code != 200 {
		t.Fatalf("status %d %s", w.Code, w.Body.String())
	}
	var res struct {
		Attached int `json:"attached"`
		Failed   int `json:"failed"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Attached != 1 || res.Failed != 1 {
		t.Fatalf("%+v", res)
	}
}
