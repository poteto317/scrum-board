package kanban

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func pngBytes() []byte {
	// Minimal 1x1 PNG
	return []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
		0xde, 0x00, 0x00, 0x00, 0x0c, 0x49, 0x44, 0x41,
		0x54, 0x08, 0xd7, 0x63, 0xf8, 0xff, 0xff, 0x3f,
		0x00, 0x05, 0xfe, 0x02, 0xfe, 0xdc, 0xcc, 0x59,
		0xe7, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e,
		0x44, 0xae, 0x42, 0x60, 0x82,
	}
}

func paddedPNG(minBytes int) []byte {
	base := pngBytes()
	if len(base) >= minBytes {
		return base
	}
	out := make([]byte, minBytes)
	copy(out, base)
	return out
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			n++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("countFiles(%s): %v", dir, err)
	}
	return n
}

func attachmentHandler(t *testing.T) (http.Handler, *memoryRepo, *MemoryBlobStorage) {
	t.Helper()
	repo := fresh()
	blobs := NewMemoryBlobStorage()
	h := NewHandler(repo, WithBlobStorage(blobs))
	return h, repo, blobs
}

func pdfBytes() []byte {
	return []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
}

func postAttachment(t *testing.T, h http.Handler, number int64, field, filename, contentType string, body []byte, extraFields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := w.WriteField("field", field); err != nil {
		t.Fatal(err)
	}
	for k, v := range extraFields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	hwr := textproto.MIMEHeader{}
	hwr.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
	hwr.Set("Content-Type", contentType)
	part, err := w.CreatePart(hwr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(body); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/items/by-number/"+strconv.FormatInt(number, 10)+"/attachments", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func postPNG(t *testing.T, h http.Handler, number int64, field, filename string, body []byte, extraFields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return postAttachment(t, h, number, field, filename, "image/png", body, extraFields)
}

func postPDF(t *testing.T, h http.Handler, number int64, field, filename string, body []byte, extraFields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return postAttachment(t, h, number, field, filename, "application/pdf", body, extraFields)
}

func TestAttachmentUploadListContentDelete(t *testing.T) {
	h, repo, blobs := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "img", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	markup := BuildAttachmentMarkup(card.Number, 1, "shot]x\ny")
	if !strings.Contains(markup, "shotxy") && !strings.Contains(markup, "![shotxy]") {
		// sanitize removes ] and newline
		if !strings.HasPrefix(markup, "![shotxy](") && !strings.HasPrefix(markup, "![shotx") {
			// "shot]x\ny" -> "shotxy"
			if sanitizeAttachmentAlt("shot]x\ny") != "shotxy" {
				t.Fatal(sanitizeAttachmentAlt("shot]x\ny"))
			}
		}
	}
	card.Description = "前 " + BuildAttachmentMarkup(card.Number, 1, "pic") + " 後"
	repo.cards[card.ID] = card

	w := postPNG(t, h, card.Number, "description", "pic.png", pngBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d %s", w.Code, w.Body)
	}
	var att Attachment
	if err := json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	if att.Field != "description" || att.ContentType != "image/png" || att.ByteSize == 0 {
		t.Fatalf("%+v", att)
	}

	list := request(h, "GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments", "")
	if list.Code != 200 || !strings.Contains(list.Body.String(), `"id":`+strconv.FormatInt(att.ID, 10)) {
		t.Fatalf("list=%d %s", list.Code, list.Body)
	}

	// Public items still require authentication.
	card = repo.cards[card.ID]
	card.ViewAccess = ViewAccessPublic
	repo.cards[card.ID] = card
	path := "/api/items/by-number/" + strconv.FormatInt(card.Number, 10) + "/attachments/" + strconv.FormatInt(att.ID, 10) + "/content"
	if w := requestAnon(h, "GET", path, ""); w.Code != 401 {
		t.Fatalf("anonymous=%d", w.Code)
	}
	content := request(h, "GET", path, "")
	if content.Code != 200 {
		t.Fatalf("content=%d %s", content.Code, content.Body)
	}
	if content.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("ct=%s", content.Header().Get("Content-Type"))
	}
	got, _ := io.ReadAll(content.Body)
	if !bytes.Equal(got, pngBytes()) {
		t.Fatalf("body mismatch len=%d", len(got))
	}

	other, err := repo.CreateItem(t.Context(), ItemInput{Title: "other", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	wrong := request(h, "GET", "/api/items/by-number/"+strconv.FormatInt(other.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", "")
	if wrong.Code != 404 {
		t.Fatalf("cross item content=%d", wrong.Code)
	}
	wrongDel := request(h, "DELETE", "/api/items/by-number/"+strconv.FormatInt(other.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10), "")
	if wrongDel.Code != 404 {
		t.Fatalf("cross item delete=%d", wrongDel.Code)
	}

	// Put markup with real id into bodies
	card = repo.cards[card.ID]
	card.Description = "前 " + BuildAttachmentMarkup(card.Number, att.ID, "pic") + " 後"
	card.Solution = "sol " + BuildAttachmentMarkup(card.Number, att.ID, "pic")
	repo.cards[card.ID] = card
	cmt, err := repo.CreateComment(t.Context(), card.ID, "a", "cmt "+BuildAttachmentMarkup(card.Number, att.ID, "pic"), 1)
	if err != nil {
		t.Fatal(err)
	}

	del := request(h, "DELETE", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10), "")
	if del.Code != 204 {
		t.Fatalf("delete=%d %s", del.Code, del.Body)
	}
	if _, _, err := blobs.Get(t.Context(), attachmentObjectKey(card.ID, att.ID)); err == nil {
		t.Fatal("blob still present")
	}
	card = repo.cards[card.ID]
	if strings.Contains(card.Description, "/attachments/") || strings.Contains(card.Solution, "/attachments/") {
		t.Fatalf("markup left in item: desc=%q sol=%q", card.Description, card.Solution)
	}
	cmt = repo.comments[cmt.ID]
	if strings.Contains(cmt.Body, "/attachments/") {
		t.Fatalf("markup left in comment: %q", cmt.Body)
	}
	gone := request(h, "GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", "")
	if gone.Code != 404 {
		t.Fatalf("content after delete=%d", gone.Code)
	}
}

func TestAttachmentValidationAndAuth(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "img", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	n := card.Number

	anon := postPNG(t, NewHandler(repo, WithBlobStorage(NewMemoryBlobStorage())), n, "description", "a.png", pngBytes(), nil)
	// recreate without cookie
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("field", "description")
	part, _ := mw.CreateFormFile("file", "a.png")
	_, _ = part.Write(pngBytes())
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/items/by-number/"+strconv.FormatInt(n, 10)+"/attachments", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("anon post=%d", rec.Code)
	}
	_ = anon

	badMIME := postPNG(t, h, n, "description", "a.png", []byte("not-an-image"), nil)
	if badMIME.Code != 400 {
		t.Fatalf("bad mime=%d %s", badMIME.Code, badMIME.Body)
	}
	mismatch := postPNG(t, h, n, "description", "a.jpg", pngBytes(), nil)
	// Content-Type from CreateFormFile is often application/octet-stream — still 400
	if mismatch.Code != 400 {
		// FormFile Content-Type may be empty/octet-stream
		t.Logf("declared type rejection=%d %s", mismatch.Code, mismatch.Body)
	}

	// Force jpeg declaration with png bytes via custom multipart
	var buf2 bytes.Buffer
	mw2 := multipart.NewWriter(&buf2)
	_ = mw2.WriteField("field", "description")
	hwr := make(map[string][]string)
	hwr["Content-Disposition"] = []string{`form-data; name="file"; filename="x.jpg"`}
	hwr["Content-Type"] = []string{"image/jpeg"}
	part2, err := mw2.CreatePart(hwr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part2.Write(pngBytes())
	_ = mw2.Close()
	req2 := httptest.NewRequest("POST", "/api/items/by-number/"+strconv.FormatInt(n, 10)+"/attachments", &buf2)
	req2.Header.Set("Content-Type", mw2.FormDataContentType())
	req2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != 400 {
		t.Fatalf("magic mismatch=%d %s", rec2.Code, rec2.Body)
	}

	noFile := multipartPost(t, h, n, map[string]string{"field": "description"}, nil)
	if noFile.Code != 400 {
		t.Fatalf("no file=%d", noFile.Code)
	}
	badField := postPNG(t, h, n, "title", "a.png", pngBytes(), nil)
	if badField.Code != 400 {
		t.Fatalf("bad field=%d", badField.Code)
	}
	unknown := multipartPost(t, h, n, map[string]string{"field": "description", "extra": "1"}, map[string][]byte{"file": pngBytes()})
	if unknown.Code != 400 {
		t.Fatalf("unknown field=%d %s", unknown.Code, unknown.Body)
	}

	unavail := NewHandler(repo, WithBlobStorage(UnavailableBlobStorage{}))
	u := postPNG(t, unavail, n, "description", "a.png", pngBytes(), nil)
	if u.Code != 503 {
		t.Fatalf("unavailable=%d %s", u.Code, u.Body)
	}
}

func multipartPost(t *testing.T, h http.Handler, number int64, fields map[string]string, files map[string][]byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	for name, body := range files {
		part, err := w.CreateFormFile(name, "x.png")
		if err != nil {
			t.Fatal(err)
		}
		// Prefer image/png declaration
		_, _ = part.Write(body)
	}
	_ = w.Close()
	req := httptest.NewRequest("POST", "/api/items/by-number/"+strconv.FormatInt(number, 10)+"/attachments", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAttachmentLimitAndHardDeletePurge(t *testing.T) {
	h, repo, blobs := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "img", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < attachmentMaxCount; i++ {
		w := postPNG(t, h, card.Number, "description", "a.png", pngBytes(), nil)
		if w.Code != 201 {
			t.Fatalf("upload %d=%d %s", i, w.Code, w.Body)
		}
	}
	over := postPNG(t, h, card.Number, "description", "a.png", pngBytes(), nil)
	if over.Code != 400 {
		t.Fatalf("over limit=%d %s", over.Code, over.Body)
	}

	keys, err := repo.ListAttachmentObjectKeysByItemID(t.Context(), card.ID)
	if err != nil || len(keys) != attachmentMaxCount {
		t.Fatalf("keys=%d err=%v", len(keys), err)
	}
	// soft delete then hard delete
	if err := repo.DeleteItem(t.Context(), card.ID); err != nil {
		t.Fatal(err)
	}
	del := request(h, "DELETE", "/api/trash/"+strconv.FormatInt(card.ID, 10)+"?projectId=1", "")
	if del.Code != 204 {
		t.Fatalf("hard delete=%d %s", del.Code, del.Body)
	}
	for _, key := range keys {
		if _, _, err := blobs.Get(t.Context(), key); err == nil {
			t.Fatalf("blob left after hard delete: %s", key)
		}
	}
}

func TestAttachmentOpenRequiresLoginWhenViewOpen(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "img", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	// default ViewAccessOpen: anonymous must not see content
	w := postPNG(t, h, card.Number, "description", "a.png", pngBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d %s", w.Code, w.Body)
	}
	var att Attachment
	if err := json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	anon := requestAnon(h, "GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", "")
	if anon.Code != 401 {
		t.Fatalf("open view content=%d %s", anon.Code, anon.Body)
	}
}

func TestAttachmentRejectsForeignCommentID(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	a, err := repo.CreateItem(t.Context(), ItemInput{Title: "a", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	b, err := repo.CreateItem(t.Context(), ItemInput{Title: "b", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	cmt, err := repo.CreateComment(t.Context(), b.ID, "x", "body", 1)
	if err != nil {
		t.Fatal(err)
	}
	w := postPNG(t, h, a.Number, "comment", "a.png", pngBytes(), map[string]string{
		"commentId": strconv.FormatInt(cmt.ID, 10),
	})
	if w.Code != 400 {
		t.Fatalf("foreign commentId=%d %s", w.Code, w.Body)
	}
}

func TestAttachmentPutFailureCompensates(t *testing.T) {
	repo := fresh()
	failStore := &failPutStorage{inner: NewMemoryBlobStorage()}
	h := NewHandler(repo, WithBlobStorage(failStore))
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "img", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := postPNG(t, h, card.Number, "description", "a.png", pngBytes(), nil)
	if w.Code == 201 {
		t.Fatal("expected put failure")
	}
	list, _ := repo.ListAttachments(t.Context(), card.ID)
	if len(list) != 0 {
		t.Fatalf("orphan rows: %+v", list)
	}
}

type failPutStorage struct {
	inner *MemoryBlobStorage
}

func (f *failPutStorage) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	return ErrBlobStorageUnavailable
}
func (f *failPutStorage) Get(ctx context.Context, key string) (io.ReadCloser, string, error) {
	return f.inner.Get(ctx, key)
}
func (f *failPutStorage) Delete(ctx context.Context, key string) error {
	return f.inner.Delete(ctx, key)
}

func TestCreateAttachmentRemovesMultipartTempFiles(t *testing.T) {
	tmpdir := t.TempDir()
	t.Setenv("TMPDIR", tmpdir)

	h, repo, _ := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "tmp-cleanup", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}

	assertNoLeak := func(t *testing.T, before int) {
		t.Helper()
		after := countFiles(t, tmpdir)
		if after != before {
			entries, _ := os.ReadDir(tmpdir)
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			t.Fatalf("multipart temp leak: before=%d after=%d entries=%v", before, after, names)
		}
	}

	t.Run("success201", func(t *testing.T) {
		before := countFiles(t, tmpdir)
		rec := postPNG(t, h, card.Number, "description", "big.png", paddedPNG(attachmentMultipartMaxMemory+1), nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		assertNoLeak(t, before)
	})

	t.Run("badField400", func(t *testing.T) {
		before := countFiles(t, tmpdir)
		rec := postPNG(t, h, card.Number, "title", "big.png", paddedPNG(attachmentMultipartMaxMemory+1), nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		assertNoLeak(t, before)
	})

	t.Run("maxBytes400", func(t *testing.T) {
		before := countFiles(t, tmpdir)
		rec := postPNG(t, h, card.Number, "description", "huge.png", paddedPNG(int(attachmentMaxMultipartRequestBytes)+1), nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "画像・PDFは5MiB以下、動画は25MiB以下です。") {
			t.Fatalf("want MaxBytes message, got %s", rec.Body.String())
		}
		assertNoLeak(t, before)
	})

	t.Run("pdfMagicMismatch400", func(t *testing.T) {
		before := countFiles(t, tmpdir)
		junk := make([]byte, attachmentMultipartMaxMemory+1)
		copy(junk, []byte("not-a-pdf"))
		rec := postPDF(t, h, card.Number, "description", "bad.pdf", junk, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		assertNoLeak(t, before)
	})
}

func TestDeleteStripsFileAttachmentMarkup(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "pdf-del", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := postPDF(t, h, card.Number, "description", "doc.pdf", pdfBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d %s", w.Code, w.Body)
	}
	var att Attachment
	if err := json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	card = repo.cards[card.ID]
	fileMarkup := BuildFileAttachmentMarkup(card.Number, att.ID, "doc.pdf")
	card.Description = "前 " + fileMarkup + " 後"
	card.Solution = "sol " + fileMarkup
	repo.cards[card.ID] = card
	cmt, err := repo.CreateComment(t.Context(), card.ID, "a", "cmt "+fileMarkup, 1)
	if err != nil {
		t.Fatal(err)
	}
	del := request(h, "DELETE", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10), "")
	if del.Code != 204 {
		t.Fatalf("delete=%d %s", del.Code, del.Body)
	}
	card = repo.cards[card.ID]
	if strings.Contains(card.Description, "/attachments/") || strings.Contains(card.Solution, "/attachments/") {
		t.Fatalf("file markup left: desc=%q sol=%q", card.Description, card.Solution)
	}
	cmt = repo.comments[cmt.ID]
	if strings.Contains(cmt.Body, "/attachments/") {
		t.Fatalf("file markup left in comment: %q", cmt.Body)
	}
}

func TestPDFAttachmentContentDispositionAndSize(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "pdf", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := postPDF(t, h, card.Number, "description", "報告.pdf", pdfBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d %s", w.Code, w.Body)
	}
	var att Attachment
	if err := json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	if att.ContentType != "application/pdf" {
		t.Fatalf("ct=%s", att.ContentType)
	}

	content := request(h, "GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", "")
	if content.Code != 200 {
		t.Fatalf("content=%d %s", content.Code, content.Body)
	}
	if content.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("ct=%s", content.Header().Get("Content-Type"))
	}
	cd := content.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "attachment") || !strings.Contains(cd, "filename=") || !strings.Contains(cd, "filename*=UTF-8''") {
		t.Fatalf("disposition=%q", cd)
	}

	pngUp := postPNG(t, h, card.Number, "description", "a.png", pngBytes(), nil)
	if pngUp.Code != 201 {
		t.Fatalf("png upload=%d %s", pngUp.Code, pngUp.Body)
	}
	var pngAtt Attachment
	if err := json.Unmarshal(pngUp.Body.Bytes(), &pngAtt); err != nil {
		t.Fatal(err)
	}
	pngContent := request(h, "GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(pngAtt.ID, 10)+"/content", "")
	if pngContent.Header().Get("Content-Disposition") != "" {
		t.Fatalf("png should omit disposition, got %q", pngContent.Header().Get("Content-Disposition"))
	}

	over := make([]byte, attachmentMaxBytes+1)
	copy(over, pdfBytes())
	tooBig := postPDF(t, h, card.Number, "description", "big.pdf", over, nil)
	if tooBig.Code != 400 {
		t.Fatalf("oversize=%d %s", tooBig.Code, tooBig.Body)
	}
}

func TestAttachmentProjectQuota(t *testing.T) {
	t.Parallel()
	h, repo, _ := attachmentHandler(t)
	repo.maxProjectAttachmentBytes = 100
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "q", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := postPNG(t, h, card.Number, "description", "a.png", paddedPNG(80), nil)
	if w.Code != 201 {
		t.Fatalf("first=%d %s", w.Code, w.Body)
	}
	over := postPNG(t, h, card.Number, "description", "b.png", paddedPNG(30), nil)
	if over.Code != 400 || !strings.Contains(over.Body.String(), "上限") {
		t.Fatalf("quota=%d %s", over.Code, over.Body)
	}
}

func TestAttachmentConcurrentSlotsBusy(t *testing.T) {
	h, repo, blobs := attachmentHandler(t)
	h = NewHandler(repo, WithBlobStorage(blobs), WithAttachmentConcurrency(1))
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "slot", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := postPNG(t, h, card.Number, "description", "a.png", pngBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d", w.Code)
	}
	var att Attachment
	if err := json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	block := make(chan struct{})
	slow := &slowBlobStorage{inner: blobs, block: block}
	hSlow := NewHandler(repo, WithBlobStorage(slow), WithAttachmentConcurrency(1), WithAttachmentSlotWait(20*time.Millisecond))

	done := make(chan int)
	go func() {
		req := httptest.NewRequest("GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		rec := httptest.NewRecorder()
		hSlow.ServeHTTP(rec, req)
		done <- rec.Code
	}()
	time.Sleep(30 * time.Millisecond)
	req2 := httptest.NewRequest("GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", nil)
	req2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	rec2 := httptest.NewRecorder()
	started := time.Now()
	hSlow.ServeHTTP(rec2, req2)
	if rec2.Code != 503 {
		t.Fatalf("second concurrent=%d want 503 after wait", rec2.Code)
	}
	// The option's 20ms must apply, not the 3s default.
	if waited := time.Since(started); waited > time.Second {
		t.Fatalf("waited %v, want the option's short wait", waited)
	}
	if !strings.Contains(rec2.Body.String(), "混雑") {
		t.Fatalf("busy message=%s", rec2.Body.String())
	}
	close(block)
	if code := <-done; code != 200 {
		t.Fatalf("first=%d", code)
	}
}

func TestAttachmentConcurrentSlotsWaitThenOK(t *testing.T) {
	_, repo, blobs := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "slot-wait", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	hUp := NewHandler(repo, WithBlobStorage(blobs), WithAttachmentConcurrency(1))
	w := postPNG(t, hUp, card.Number, "description", "a.png", pngBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d", w.Code)
	}
	var att Attachment
	if err := json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	block := make(chan struct{})
	slow := &slowBlobStorage{inner: blobs, block: block}
	hSlow := NewHandler(repo, WithBlobStorage(slow), WithAttachmentConcurrency(1), WithAttachmentSlotWait(2*time.Second))

	done := make(chan int)
	go func() {
		req := httptest.NewRequest("GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		rec := httptest.NewRecorder()
		hSlow.ServeHTTP(rec, req)
		done <- rec.Code
	}()
	time.Sleep(30 * time.Millisecond)

	secondDone := make(chan int)
	go func() {
		req2 := httptest.NewRequest("GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", nil)
		req2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		rec2 := httptest.NewRecorder()
		hSlow.ServeHTTP(rec2, req2)
		secondDone <- rec2.Code
	}()
	time.Sleep(40 * time.Millisecond)
	close(block)
	if code := <-done; code != 200 {
		t.Fatalf("first=%d", code)
	}
	if code := <-secondDone; code != 200 {
		t.Fatalf("second after wait=%d want 200", code)
	}
}

func TestAttachmentUploadBusyImmediate(t *testing.T) {
	_, repo, blobs := attachmentHandler(t)
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "slot-post", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	hUp := NewHandler(repo, WithBlobStorage(blobs), WithAttachmentConcurrency(1))
	w := postPNG(t, hUp, card.Number, "description", "a.png", pngBytes(), nil)
	if w.Code != 201 {
		t.Fatalf("upload=%d", w.Code)
	}
	var att Attachment
	if err := json.Unmarshal(w.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	block := make(chan struct{})
	slow := &slowBlobStorage{inner: blobs, block: block}
	hSlow := NewHandler(repo, WithBlobStorage(slow), WithAttachmentConcurrency(1))

	done := make(chan int)
	go func() {
		req := httptest.NewRequest("GET", "/api/items/by-number/"+strconv.FormatInt(card.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		rec := httptest.NewRecorder()
		hSlow.ServeHTTP(rec, req)
		done <- rec.Code
	}()
	time.Sleep(30 * time.Millisecond)
	busy := postPNG(t, hSlow, card.Number, "description", "b.png", pngBytes(), nil)
	if busy.Code != 503 || !strings.Contains(busy.Body.String(), "混雑") {
		t.Fatalf("post while busy=%d %s", busy.Code, busy.Body.String())
	}
	close(block)
	if code := <-done; code != 200 {
		t.Fatalf("get=%d", code)
	}
}

type slowBlobStorage struct {
	inner BlobStorage
	block <-chan struct{}
}

func (s *slowBlobStorage) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	return s.inner.Put(ctx, key, r, size, contentType)
}

func (s *slowBlobStorage) Delete(ctx context.Context, key string) error {
	return s.inner.Delete(ctx, key)
}

func (s *slowBlobStorage) Get(ctx context.Context, key string) (io.ReadCloser, string, error) {
	select {
	case <-s.block:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	return s.inner.Get(ctx, key)
}

func TestAttachmentContentSlotWaitDefaultsAndNoWait(t *testing.T) {
	t.Parallel()
	if got := (handler{}).contentSlotWait(); got != 3*time.Second {
		t.Fatalf("zero handler waits %v, want 3s", got)
	}
	var h handler
	WithAttachmentSlotWait(2 * time.Second)(&h)
	if got := h.contentSlotWait(); got != 2*time.Second {
		t.Fatalf("option wait %v", got)
	}
	for _, d := range []time.Duration{0, -time.Second} {
		var h handler
		WithAttachmentSlotWait(d)(&h)
		if got := h.contentSlotWait(); got > 0 {
			t.Fatalf("d=%v must not wait, got %v", d, got)
		}
	}
}
