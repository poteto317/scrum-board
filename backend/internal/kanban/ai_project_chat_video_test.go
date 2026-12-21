package kanban

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func uploadChatMedia(t *testing.T, h http.Handler, filename, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", filename, contentType, body, HandlerTestSessionID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestProjectAIChatImageVideoUploadAndRange(t *testing.T) {
	h := NewHandler(fresh())
	data := mp4Bytes(500)
	for i := 100; i < 500; i++ {
		data[i] = byte(i)
	}
	rec := uploadChatMedia(t, h, "a.mp4", "video/mp4", data)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload=%d %s", rec.Code, rec.Body)
	}
	var created ProjectAIChatImage
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ContentType != "video/mp4" {
		t.Fatalf("%+v %v", created, err)
	}
	get := func(rng string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, created.ContentURL, nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	if w := get(""); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("full: %d %v", w.Code, w.Header())
	}
	w := get("bytes=100-109")
	if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), data[100:110]) {
		t.Fatalf("range: %d", w.Code)
	}
	if w := get("bytes=9000-"); w.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("out of range: %d", w.Code)
	}
}

func TestProjectAIChatImageVideoSizeAndTypeRules(t *testing.T) {
	h := NewHandler(fresh())
	if rec := uploadChatMedia(t, h, "a.mp4", "video/mp4", mp4Bytes(6<<20)); rec.Code != http.StatusCreated {
		t.Fatalf("6MiB video=%d %s", rec.Code, rec.Body)
	}
	rec := uploadChatMedia(t, h, "a.png", "image/png", paddedPNG(5<<20+1))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "画像・PDFは5MiB以下") {
		t.Fatalf("6MiB image=%d %s", rec.Code, rec.Body)
	}
	rec = uploadChatMedia(t, h, "a.mp4", "video/mp4", mp4Bytes(25<<20+1))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("25MiB+1 video=%d", rec.Code)
	}
	rec = uploadChatMedia(t, h, "a.mp4", "video/mp4", mp4Bytes(25<<20-200))
	if rec.Code != http.StatusCreated {
		t.Fatalf("just under 25MiB=%d %s", rec.Code, rec.Body)
	}
	// Mismatch and PDF stay rejected.
	for name, c := range map[string]struct {
		ct   string
		data []byte
	}{
		"mov as mp4": {"video/mp4", movBytes(64)},
		"heic brand": {"video/mp4", videoFtyp("heic", 64)},
		"pdf":        {"application/pdf", []byte("%PDF-1.4")},
	} {
		if rec := uploadChatMedia(t, h, "a", c.ct, c.data); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	// The error wording names videos too.
	rec = uploadChatMedia(t, h, "a.pdf", "application/pdf", []byte("%PDF-1.4"))
	if !strings.Contains(rec.Body.String(), "動画") {
		t.Fatalf("wording: %s", rec.Body)
	}
}

func TestProjectAIChatImagePendingBytesQuota(t *testing.T) {
	h := NewHandler(fresh())
	for i := 0; i < 4; i++ {
		if rec := uploadChatMedia(t, h, "a.mp4", "video/mp4", mp4Bytes(25<<20)); rec.Code != http.StatusCreated {
			t.Fatalf("video %d=%d %s", i, rec.Code, rec.Body)
		}
	}
	rec := uploadChatMedia(t, h, "a.png", "image/png", pngBytes())
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "100MiB") {
		t.Fatalf("over quota=%d %s", rec.Code, rec.Body)
	}
}

// countingChatImages counts the reads of image bytes.
type countingChatImages struct {
	*memoryRepo
	byteReads int
}

func (c *countingChatImages) GetProjectAIChatImage(ctx context.Context, p, u, id int64) (ProjectAIChatImage, []byte, error) {
	c.byteReads++
	return c.memoryRepo.GetProjectAIChatImage(ctx, p, u, id)
}

func TestPostProjectAIChatWithOnlyAVideoSendsNoImageBytes(t *testing.T) {
	repo := &countingChatImages{memoryRepo: fresh()}
	chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
	h := NewHandler(repo, WithAIChat(chatter))
	rec := uploadChatMedia(t, h, "a.mp4", "video/mp4", mp4Bytes(2048))
	var vid ProjectAIChatImage
	if err := json.Unmarshal(rec.Body.Bytes(), &vid); err != nil || rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	w := request(h, http.MethodPost, "/api/projects/1/ai-chat", `{"message":"","imageIds":[`+strconv.FormatInt(vid.ID, 10)+`]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("chat=%d %s", w.Code, w.Body)
	}
	if repo.byteReads != 0 {
		t.Fatalf("video bytes were read %d times", repo.byteReads)
	}
	last := chatter.turns[0][len(chatter.turns[0])-1]
	if len(last.Images) != 1 || !last.Images[0].IsVideo() || len(last.Images[0].Data) != 0 {
		t.Fatalf("model turn=%+v", last)
	}
}

func TestPostProjectAIChatHistoryDoesNotReinjectVideoBytes(t *testing.T) {
	repo := fresh()
	chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
	h := NewHandler(repo, WithAIChat(chatter))
	rec := uploadChatMedia(t, h, "a.mp4", "video/mp4", mp4Bytes(2048))
	var vid ProjectAIChatImage
	if err := json.Unmarshal(rec.Body.Bytes(), &vid); err != nil || rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	w := request(h, http.MethodPost, "/api/projects/1/ai-chat", `{"message":"見て","imageIds":[`+strconv.FormatInt(vid.ID, 10)+`]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("chat=%d %s", w.Code, w.Body)
	}
	var out projectChatReply
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	w = request(h, http.MethodPost, "/api/projects/1/ai-chat", `{"message":"続き","conversationId":`+strconv.FormatInt(out.Conversation.ID, 10)+`}`)
	if w.Code != http.StatusOK {
		t.Fatalf("second=%d %s", w.Code, w.Body)
	}
	for _, turn := range chatter.turns[1] {
		for _, img := range turn.Images {
			if len(img.Data) != 0 {
				t.Fatalf("history carries %d bytes of %s", len(img.Data), img.MediaType)
			}
		}
	}
	got := repoPastImages(t, repo, []int64{out.Messages[0].ID})
	for _, img := range got {
		if len(img.Data) != 0 || !img.IsVideo() {
			t.Fatalf("past=%+v", img)
		}
	}
}

func repoPastImages(t *testing.T, repo Repository, messageIDs []int64) []ChatImage {
	t.Helper()
	m, err := repo.ListProjectAIChatImagesByMessageIDs(t.Context(), 1, 1, messageIDs)
	if err != nil {
		t.Fatal(err)
	}
	var all []ChatImage
	for _, v := range m {
		all = append(all, v...)
	}
	return all
}

func TestCreateAttachmentsFromAIChatImagesConvertsVideos(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithBlobStorage(NewMemoryBlobStorage()))
	pid := int64(1)
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &pid, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range []struct {
		ct   string
		data []byte
	}{{"video/mp4", mp4Bytes(6 << 20)}, {"video/webm", webmBytes(64)}, {"video/quicktime", movBytes(64)}} {
		img, err := repo.CreateProjectAIChatImage(t.Context(), 1, 1, c.ct, c.data)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, strconv.FormatInt(img.ID, 10))
	}
	w := request(h, "POST", "/api/items/by-number/"+strconv.FormatInt(item.Number, 10)+"/attachments/from-ai-chat-images?projectId=1", `{"imageIds":[`+strings.Join(ids, ",")+`]}`)
	var res struct{ Attached, Failed int }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Attached != 3 || res.Failed != 0 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	list, _ := repo.ListAttachments(t.Context(), item.ID)
	names := []string{}
	for _, a := range list {
		names = append(names, a.OriginalName)
	}
	for i, ext := range []string{".mp4", ".webm", ".mov"} {
		if !strings.HasSuffix(names[i], ext) {
			t.Fatalf("names=%v", names)
		}
	}
}
