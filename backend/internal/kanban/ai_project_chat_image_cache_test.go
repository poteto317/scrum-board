package kanban

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func getProjectAIChatImageContent(h http.Handler, projectID, imageID int64, ifNoneMatch, sessionID string) *httptest.ResponseRecorder {
	path := "/api/projects/" + strconv.FormatInt(projectID, 10) + "/ai-chat-images/" + strconv.FormatInt(imageID, 10) + "/content"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	if sessionID != "" {
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: sessionID})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// uploadProjectAIChatImagePNG uploads a PNG as sessionID into projectID and returns the new image id.
func uploadProjectAIChatImagePNG(t *testing.T, h http.Handler, projectID int64, sessionID string) int64 {
	t.Helper()
	path := "/api/projects/" + strconv.FormatInt(projectID, 10) + "/ai-chat-images"
	req := multipartImageRequest(t, http.MethodPost, path, "a.png", "image/png", pngBytes(), sessionID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID <= 0 {
		t.Fatalf("created id: %v %s", err, rec.Body.String())
	}
	return created.ID
}

func TestProjectAIChatImageContentRequiresRevalidationWithAnETag(t *testing.T) {
	h := NewHandler(fresh())
	id := uploadProjectAIChatImagePNG(t, h, 1, HandlerTestSessionID)
	rec := getProjectAIChatImageContent(h, 1, id, "", HandlerTestSessionID)
	if rec.Code != http.StatusOK {
		t.Fatalf("content=%d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != attachmentCacheControl {
		t.Fatalf("Cache-Control=%q want %q", got, attachmentCacheControl)
	}
	if got := rec.Header().Get("Vary"); got != "Cookie, Authorization" {
		t.Fatalf("Vary=%q", got)
	}
	if rec.Header().Get("ETag") == "" {
		t.Fatal("ETag missing")
	}
}

// The ETag is "<id>-<created_at in microseconds>": made from the row, never from the bytes.
func TestProjectAIChatImageETagIsIDAndCreatedAtMicros(t *testing.T) {
	meta := ProjectAIChatImageMeta{ID: 7, CreatedAt: time.Unix(1700000000, 123456000).UTC()}
	if got, want := projectAIChatImageETag(meta), `"7-1700000000123456"`; got != want {
		t.Fatalf("ETag=%q want %q", got, want)
	}
	// Another id or another instant is another ETag; the bytes are not an input at all.
	if projectAIChatImageETag(ProjectAIChatImageMeta{ID: 8, CreatedAt: meta.CreatedAt}) == projectAIChatImageETag(meta) ||
		projectAIChatImageETag(ProjectAIChatImageMeta{ID: 7, CreatedAt: meta.CreatedAt.Add(time.Microsecond)}) == projectAIChatImageETag(meta) {
		t.Fatal("id and created_at must both be part of the ETag")
	}
}

func TestProjectAIChatImageContentAnswers304WhenETagMatches(t *testing.T) {
	h := NewHandler(fresh())
	id := uploadProjectAIChatImagePNG(t, h, 1, HandlerTestSessionID)
	etag := getProjectAIChatImageContent(h, 1, id, "", HandlerTestSessionID).Header().Get("ETag")
	rec := getProjectAIChatImageContent(h, 1, id, etag, HandlerTestSessionID)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("matching ETag: %d body=%d", rec.Code, rec.Body.Len())
	}
	if rec.Header().Get("ETag") != etag || rec.Header().Get("Cache-Control") != attachmentCacheControl || rec.Header().Get("Vary") != "Cookie, Authorization" {
		t.Fatalf("304 headers=%v", rec.Header())
	}
	other := getProjectAIChatImageContent(h, 1, id, `"9-1"`, HandlerTestSessionID)
	if other.Code != http.StatusOK {
		t.Fatalf("different ETag: %d", other.Code)
	}
}

func TestProjectAIChatImageContentDoesNotReuseCacheAcrossSessions(t *testing.T) {
	h := NewHandler(fresh())
	id := uploadProjectAIChatImagePNG(t, h, 1, HandlerTestSessionID)
	etag := getProjectAIChatImageContent(h, 1, id, "", HandlerTestSessionID).Header().Get("ETag")
	unauth := getProjectAIChatImageContent(h, 1, id, etag, "")
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous with ETag=%d want 401", unauth.Code)
	}
	if unauth.Header().Get("Cache-Control") == attachmentCacheControl || unauth.Header().Get("ETag") != "" {
		t.Fatalf("denied must not use attachment cache headers: %v", unauth.Header())
	}
}

func TestProjectAIChatImageContentRevalidationStillChecksOwnership(t *testing.T) {
	h := NewHandler(fresh())
	id := uploadProjectAIChatImagePNG(t, h, 1, HandlerTestSessionID)
	etag := getProjectAIChatImageContent(h, 1, id, "", HandlerTestSessionID).Header().Get("ETag")
	missing := getProjectAIChatImageContent(h, 1, id+999, etag, HandlerTestSessionID)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing with matching ETag=%d want 404", missing.Code)
	}
	if missing.Header().Get("Cache-Control") == attachmentCacheControl || missing.Header().Get("ETag") != "" {
		t.Fatalf("404 must not use attachment cache headers: %v", missing.Header())
	}
}
