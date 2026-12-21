package kanban

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// chatReadRepo lets a test stop the body read of a chat image (before: called on entry).
type chatReadRepo struct {
	*memoryRepo
	before func()
}

func (c *chatReadRepo) GetProjectAIChatImage(ctx context.Context, projectID, userID, imageID int64) (ProjectAIChatImage, []byte, error) {
	if c.before != nil {
		c.before()
	}
	return c.memoryRepo.GetProjectAIChatImage(ctx, projectID, userID, imageID)
}

func chatVideoFixture(t *testing.T, limit int, repo *chatReadRepo) (http.Handler, string, []byte) {
	t.Helper()
	h := NewHandler(repo, withVideoHoldLimit(limit))
	data := mp4Bytes(500)
	for i := 100; i < 500; i++ {
		data[i] = byte(i)
	}
	rec := uploadChatMedia(t, h, "a.mp4", "video/mp4", data)
	var created ProjectAIChatImage
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("upload=%d %s", rec.Code, rec.Body)
	}
	return h, created.ContentURL, data
}

func chatGet(h http.Handler, path, header, value string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	if header != "" {
		req.Header.Set(header, value)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestProjectAIChatVideoGetTakesVideoHoldBeforeRead(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	calls := 0
	repo := &chatReadRepo{memoryRepo: fresh()}
	h, path, data := chatVideoFixture(t, 1, repo)
	repo.before = func() {
		calls++
		if calls == 1 {
			close(entered)
			<-release
		}
	}
	done := make(chan int, 1)
	go func() { done <- chatGet(h, path, "", "").Code }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first GET never read the blob")
	}
	busy := chatGet(h, path, "", "")
	if busy.Code != http.StatusServiceUnavailable || !strings.Contains(busy.Body.String(), "混雑") {
		t.Fatalf("second GET: %d %s", busy.Code, busy.Body)
	}
	if calls != 1 {
		t.Fatalf("the busy GET read the blob (calls=%d)", calls)
	}
	close(release)
	if code := <-done; code != http.StatusOK {
		t.Fatalf("first GET: %d", code)
	}
	// Given back at the end: the next GET is served.
	if w := chatGet(h, path, "", ""); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), data) {
		t.Fatalf("after release: %d", w.Code)
	}
}

// blockingWriter stops in the first body Write until released.
type blockingWriter struct {
	*httptest.ResponseRecorder
	writing chan struct{}
	release chan struct{}
	once    bool
}

func (b *blockingWriter) Write(p []byte) (int, error) {
	if !b.once {
		b.once = true
		close(b.writing)
		<-b.release
	}
	return b.ResponseRecorder.Write(p)
}

func TestProjectAIChatVideoHoldKeptUntilWriteEnds(t *testing.T) {
	repo := &chatReadRepo{memoryRepo: fresh()}
	h, path, _ := chatVideoFixture(t, 1, repo)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	bw := &blockingWriter{ResponseRecorder: httptest.NewRecorder(), writing: make(chan struct{}), release: make(chan struct{})}
	done := make(chan struct{})
	go func() { h.ServeHTTP(bw, req); close(done) }()
	select {
	case <-bw.writing:
	case <-time.After(5 * time.Second):
		t.Fatal("first GET never wrote")
	}
	if busy := chatGet(h, path, "", ""); busy.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET while the first is being written: %d", busy.Code)
	}
	close(bw.release)
	<-done
	if w := chatGet(h, path, "", ""); w.Code != http.StatusOK {
		t.Fatalf("after the write: %d", w.Code)
	}
}

func TestProjectAIChatImageGetDoesNotTakeVideoHold(t *testing.T) {
	repo := &chatReadRepo{memoryRepo: fresh()}
	_, _, _ = chatVideoFixture(t, 1, repo)
	h2 := NewHandler(repo, withVideoHoldLimit(1))
	id := uploadProjectAIChatImagePNG(t, h2, 1, HandlerTestSessionID)
	// Fill the only hold with a video that is stuck in its read.
	entered := make(chan struct{})
	release := make(chan struct{})
	first := true
	repo.before = func() {
		if first {
			first = false
			close(entered)
			<-release
		}
	}
	var videoPath string
	for _, row := range repo.projectAIChatImages {
		if row.meta.ContentType == "video/mp4" {
			videoPath = row.meta.ContentURL
		}
	}
	done := make(chan int, 1)
	go func() { done <- chatGet(h2, videoPath, "", "").Code }()
	<-entered
	if w := getProjectAIChatImageContent(h2, 1, id, "", HandlerTestSessionID); w.Code != http.StatusOK {
		t.Fatalf("png while a video is held: %d", w.Code)
	}
	close(release)
	<-done
}

func TestProjectAIChatVideoRangeConditionalAndOwnership(t *testing.T) {
	repo := &chatReadRepo{memoryRepo: fresh()}
	h, path, data := chatVideoFixture(t, 0, repo)
	if w := chatGet(h, path, "Range", "bytes=0-0"); w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), data[:1]) ||
		w.Header().Get("Content-Range") != "bytes 0-0/500" {
		t.Fatalf("0-0: %d %v", w.Code, w.Header())
	}
	if w := chatGet(h, path, "Range", "bytes=500-"); w.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("past the end: %d", w.Code)
	}
	if w := chatGet(h, path, "Range", "bytes=490-9999"); w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), data[490:]) {
		t.Fatalf("tail past the end: %d", w.Code)
	}
	etag := chatGet(h, path, "", "").Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if w := chatGet(h, path, "If-None-Match", etag); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("304: %d body=%d", w.Code, w.Body.Len())
	}
	// Another user's image is a 404, even with the owner's ETag.
	for id, row := range repo.projectAIChatImages {
		row.meta.UserID += 1000
		repo.projectAIChatImages[id] = row
	}
	if w := chatGet(h, path, "If-None-Match", etag); w.Code != http.StatusNotFound || w.Header().Get("ETag") != "" {
		t.Fatalf("other user with ETag: %d %v", w.Code, w.Header())
	}
	if w := chatGet(h, path, "", ""); w.Code != http.StatusNotFound {
		t.Fatalf("other user: %d", w.Code)
	}
}
