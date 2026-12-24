package kanban

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"testing"
)

func multipartImageRequest(t *testing.T, method, path, filename, contentType string, body []byte, sessionID string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
	hdr.Set("Content-Type", contentType)
	// Item attachments want to know what the file belongs to; the other routes ignore it.
	if err := mw.WriteField("field", "description"); err != nil {
		t.Fatal(err)
	}
	part, err := mw.CreatePart(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if sessionID != "" {
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: sessionID})
	}
	return req
}

func TestCreateAndGetProjectAIChatImage(t *testing.T) {
	h := NewHandler(fresh())

	req := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", pngBytes(), HandlerTestSessionID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", rec.Code, rec.Body.String())
	}

	get := httptest.NewRequest(http.MethodGet, "/api/projects/1/ai-chat-images/1/content", nil)
	get.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	grec := httptest.NewRecorder()
	h.ServeHTTP(grec, get)
	if grec.Code != http.StatusOK {
		t.Fatalf("content=%d %s", grec.Code, grec.Body.String())
	}
	if !bytes.Equal(grec.Body.Bytes(), pngBytes()) {
		t.Fatalf("body mismatch len=%d", grec.Body.Len())
	}

	other := requestWithCookie(h, http.MethodGet, "/api/projects/1/ai-chat-images/1/content", "", "not-the-session")
	if other.Code != http.StatusUnauthorized && other.Code != http.StatusNotFound {
		// Invalid session → 401; valid other user would be 404. Either proves access control.
		t.Fatalf("other session=%d body=%s", other.Code, other.Body.String())
	}

	unauth := requestAnon(h, http.MethodGet, "/api/projects/1/ai-chat-images/1/content", "")
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauth=%d want 401", unauth.Code)
	}
}

func TestCreateProjectAIChatImagePendingLimit(t *testing.T) {
	h := NewHandler(fresh())
	png := pngBytes()
	for i := 0; i < projectAIChatImagePendingMax; i++ {
		req := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", png, HandlerTestSessionID)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %d=%d %s", i, rec.Code, rec.Body.String())
		}
	}
	req := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", png, HandlerTestSessionID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("over limit=%d %s", rec.Code, rec.Body.String())
	}
}

func TestCreateProjectAIChatImageRejectsPDF(t *testing.T) {
	h := NewHandler(fresh())
	req := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.pdf", "application/pdf", []byte("%PDF-1.4"), HandlerTestSessionID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("pdf=%d %s", rec.Code, rec.Body.String())
	}
}

func TestCreateProjectAIChatImageRejectsMIMEMismatch(t *testing.T) {
	h := NewHandler(fresh())
	req := multipartImageRequest(t, http.MethodPost, "/api/projects/1/ai-chat-images", "a.png", "image/png", []byte("%PDF-1.4"), HandlerTestSessionID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("mismatch=%d %s", rec.Code, rec.Body.String())
	}
}
