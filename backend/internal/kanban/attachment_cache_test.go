package kanban

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// Attachment content never changes for an id. private, no-cache keeps a private copy but forces
// revalidation every use; ETag enables 304 without opening the blob. Permission and existence
// are checked before 304 (#179 / L-1121).

// getContent fetches attachment bytes. sessionID "" means no session cookie (anonymous).
func getContent(h http.Handler, number, id int64, ifNoneMatch, sessionID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/api/items/by-number/"+strconv.FormatInt(number, 10)+"/attachments/"+strconv.FormatInt(id, 10)+"/content", nil)
	if sessionID != "" {
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: sessionID})
	}
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func uploadedAttachment(t *testing.T) (http.Handler, *memoryRepo, Item, Attachment) {
	t.Helper()
	h, repo, _ := attachmentHandler(t)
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
	return h, repo, card, att
}

func TestAttachmentContentRequiresRevalidationWithAnETag(t *testing.T) {
	h, _, card, att := uploadedAttachment(t)
	rec := getContent(h, card.Number, att.ID, "", HandlerTestSessionID)
	if rec.Code != 200 {
		t.Fatalf("content=%d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != attachmentCacheControl {
		t.Fatalf("Cache-Control=%q", got)
	}
	if got := rec.Header().Get("Vary"); got != "Cookie, Authorization" {
		t.Fatalf("Vary=%q", got)
	}
	want := `"` + strconv.FormatInt(att.ID, 10) + "-" + strconv.FormatInt(att.ByteSize, 10) + `"`
	if got := rec.Header().Get("ETag"); got != want {
		t.Fatalf("ETag=%q, want %q", got, want)
	}
	if got := rec.Header().Get("Content-Length"); got != strconv.FormatInt(att.ByteSize, 10) {
		t.Fatalf("Content-Length=%q, want %d", got, att.ByteSize)
	}
}

func TestAttachmentContentAnswers304WithoutABodyWhenTheETagMatches(t *testing.T) {
	h, _, card, att := uploadedAttachment(t)
	etag := getContent(h, card.Number, att.ID, "", HandlerTestSessionID).Header().Get("ETag")
	rec := getContent(h, card.Number, att.ID, etag, HandlerTestSessionID)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("matching ETag: %d body=%d bytes", rec.Code, rec.Body.Len())
	}
	if rec.Header().Get("ETag") != etag || rec.Header().Get("Cache-Control") != attachmentCacheControl || rec.Header().Get("Vary") != "Cookie, Authorization" || rec.Header().Get("Content-Type") != "" {
		t.Fatalf("304 headers: %v", rec.Header())
	}
	if rec.Header().Get("Content-Length") != "" {
		t.Fatalf("304 must not set Content-Length: %v", rec.Header())
	}
	if other := getContent(h, card.Number, att.ID, `"0-0"`, HandlerTestSessionID); other.Code != 200 || other.Body.Len() == 0 {
		t.Fatalf("different ETag: %d", other.Code)
	}
}

func TestAttachmentContent304DoesNotOpenTheBlob(t *testing.T) {
	h, repo, blobs := attachmentHandler(t)
	card, _ := repo.CreateItem(t.Context(), ItemInput{Title: "img", ColumnID: 1})
	w := postPNG(t, h, card.Number, "description", "pic.png", pngBytes(), nil)
	var att Attachment
	if err := json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	etag := getContent(h, card.Number, att.ID, "", HandlerTestSessionID).Header().Get("ETag")
	if err := blobs.Delete(t.Context(), attachmentObjectKey(card.ID, att.ID)); err != nil {
		t.Fatal(err)
	}
	if rec := getContent(h, card.Number, att.ID, etag, HandlerTestSessionID); rec.Code != http.StatusNotModified {
		t.Fatalf("304 must not need the blob: %d", rec.Code)
	}
}

func TestAttachmentContentRevalidationStillChecksTheAttachmentAndTheCaller(t *testing.T) {
	h, repo, card, att := uploadedAttachment(t)
	etag := getContent(h, card.Number, att.ID, "", HandlerTestSessionID).Header().Get("ETag")
	other, _ := repo.CreateItem(t.Context(), ItemInput{Title: "other", ColumnID: 1})
	if rec := getContent(h, other.Number, att.ID, etag, HandlerTestSessionID); rec.Code != 404 {
		t.Fatalf("another item's attachment with a matching ETag=%d, want 404", rec.Code)
	}
	if anonRec := getContent(h, card.Number, att.ID, etag, ""); anonRec.Code != 401 && anonRec.Code != 403 {
		t.Fatalf("anonymous with a matching ETag=%d, want 401/403", anonRec.Code)
	}
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "att-member", DisplayName: "Member", Password: "member-pass-123", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	repo.putSession(Session{ID: "att-member-session", UserID: member.ID, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
	aclBody := `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[1],"editUserIds":[1]}`
	aclPath := "/api/items/" + strconv.FormatInt(card.ID, 10) + "/acl"
	if w := request(h, "PATCH", aclPath, aclBody); w.Code != 200 {
		t.Fatalf("restrict acl=%d %s", w.Code, w.Body)
	}
	deniedRec := getContent(h, card.Number, att.ID, etag, "att-member-session")
	if deniedRec.Code != 403 {
		t.Fatalf("member without view + matching ETag=%d, want 403", deniedRec.Code)
	}
	if deniedRec.Header().Get("Cache-Control") == attachmentCacheControl || deniedRec.Header().Get("ETag") != "" {
		t.Fatalf("denied response must not use attachment cache headers: %v", deniedRec.Header())
	}
	del := request(h, "DELETE", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10), "")
	if del.Code != 204 {
		t.Fatalf("delete=%d", del.Code)
	}
	if rec := getContent(h, card.Number, att.ID, etag, HandlerTestSessionID); rec.Code != 404 || rec.Header().Get("ETag") != "" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("deleted attachment with a matching ETag=%d %v, want an uncached 404", rec.Code, rec.Header())
	}
}

func TestAttachmentContentErrorsAreNotCached(t *testing.T) {
	h, repo, blobs := attachmentHandler(t)
	card, _ := repo.CreateItem(t.Context(), ItemInput{Title: "img", ColumnID: 1})
	var att Attachment
	if err := json.Unmarshal(postPNG(t, h, card.Number, "description", "pic.png", pngBytes(), nil).Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	if err := blobs.Delete(t.Context(), attachmentObjectKey(card.ID, att.ID)); err != nil {
		t.Fatal(err)
	}
	rec := getContent(h, card.Number, att.ID, "", HandlerTestSessionID)
	if rec.Code != 404 || rec.Header().Get("ETag") != "" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing blob: %d %v", rec.Code, rec.Header())
	}
}

func TestEtagMatches(t *testing.T) {
	const etag = `"7-120"`
	for _, tc := range []struct {
		name, header string
		want         bool
	}{
		{"exact", `"7-120"`, true},
		{"weak form", `W/"7-120"`, true},
		{"in a list", `"1-2", "7-120"`, true},
		{"star", `*`, true},
		{"other size", `"7-121"`, false},
		{"unquoted", `7-120`, false},
		{"empty", ``, false},
		{"garbage", `,,`, false},
	} {
		if got := etagMatches(tc.header, etag); got != tc.want {
			t.Errorf("%s: etagMatches(%q)=%v, want %v", tc.name, tc.header, got, tc.want)
		}
	}
}
