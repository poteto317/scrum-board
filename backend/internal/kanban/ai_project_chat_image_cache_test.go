package kanban

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func getProjectAIChatImageContent(h http.Handler, imageID int64, ifNoneMatch, sessionID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/projects/1/ai-chat-images/"+strconv.FormatInt(imageID, 10)+"/content", nil)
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

func uploadProjectAIChatImagePNG(t *testing.T, h http.Handler) int64 {
	t.Helper()
	req := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", pngBytes(), HandlerTestSessionID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", rec.Code, rec.Body.String())
	}
	return 1
}

func TestProjectAIChatImageContentRequiresRevalidationWithAnETag(t *testing.T) {
	h := NewHandler(fresh())
	id := uploadProjectAIChatImagePNG(t, h)
	rec := getProjectAIChatImageContent(h, id, "", HandlerTestSessionID)
	if rec.Code != http.StatusOK {
		t.Fatalf("content=%d %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != attachmentCacheControl {
		t.Fatalf("Cache-Control=%q want %q", got, attachmentCacheControl)
	}
	if got := rec.Header().Get("Vary"); got != "Cookie, Authorization" {
		t.Fatalf("Vary=%q", got)
	}
	want := `"` + strconv.FormatInt(id, 10) + "-" + strconv.FormatInt(int64(len(pngBytes())), 10) + `"`
	if got := rec.Header().Get("ETag"); got != want {
		t.Fatalf("ETag=%q want %q", got, want)
	}
}

func TestProjectAIChatImageContentAnswers304WhenETagMatches(t *testing.T) {
	h := NewHandler(fresh())
	id := uploadProjectAIChatImagePNG(t, h)
	etag := getProjectAIChatImageContent(h, id, "", HandlerTestSessionID).Header().Get("ETag")
	rec := getProjectAIChatImageContent(h, id, etag, HandlerTestSessionID)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("matching ETag: %d body=%d", rec.Code, rec.Body.Len())
	}
	if rec.Header().Get("ETag") != etag || rec.Header().Get("Cache-Control") != attachmentCacheControl || rec.Header().Get("Vary") != "Cookie, Authorization" {
		t.Fatalf("304 headers=%v", rec.Header())
	}
	other := getProjectAIChatImageContent(h, id, `"9-1"`, HandlerTestSessionID)
	if other.Code != http.StatusOK {
		t.Fatalf("different ETag: %d", other.Code)
	}
}

func TestProjectAIChatImageContentDoesNotReuseCacheAcrossSessions(t *testing.T) {
	h := NewHandler(fresh())
	id := uploadProjectAIChatImagePNG(t, h)
	etag := getProjectAIChatImageContent(h, id, "", HandlerTestSessionID).Header().Get("ETag")
	unauth := getProjectAIChatImageContent(h, id, etag, "")
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous with ETag=%d want 401", unauth.Code)
	}
	if unauth.Header().Get("Cache-Control") == attachmentCacheControl || unauth.Header().Get("ETag") != "" {
		t.Fatalf("denied must not use attachment cache headers: %v", unauth.Header())
	}
}

func TestProjectAIChatImageContentRevalidationStillChecksOwnership(t *testing.T) {
	h := NewHandler(fresh())
	id := uploadProjectAIChatImagePNG(t, h)
	etag := getProjectAIChatImageContent(h, id, "", HandlerTestSessionID).Header().Get("ETag")
	missing := getProjectAIChatImageContent(h, id+999, etag, HandlerTestSessionID)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing with matching ETag=%d want 404", missing.Code)
	}
	if missing.Header().Get("Cache-Control") == attachmentCacheControl || missing.Header().Get("ETag") != "" {
		t.Fatalf("404 must not use attachment cache headers: %v", missing.Header())
	}
}
