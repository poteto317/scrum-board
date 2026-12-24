package kanban

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// videoFtyp is a minimal ISO base media header: size, "ftyp", major brand, padding.
func videoFtyp(brand string, total int) []byte {
	out := make([]byte, total)
	copy(out, []byte{0, 0, 0, 0x18})
	copy(out[4:], "ftyp")
	copy(out[8:], brand)
	return out
}

func mp4Bytes(total int) []byte { return videoFtyp("isom", total) }
func movBytes(total int) []byte { return videoFtyp("qt  ", total) }
func webmBytes(total int) []byte {
	out := make([]byte, total)
	copy(out, []byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x86, 0x81, 0x01, 0x42, 0x82, 0x84})
	copy(out[12:], "webm")
	return out
}

func TestDetectAttachmentMIMEVideo(t *testing.T) {
	long := bytes.Repeat([]byte{0}, 200)
	copy(long, []byte{0x1a, 0x45, 0xdf, 0xa3})
	copy(long[100:], "webm") // beyond the first 64 bytes after the EBML magic
	matroska := webmBytes(64)
	copy(matroska[12:], "matr")
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"mp4 isom", mp4Bytes(32), "video/mp4"},
		{"mp4 mp42", videoFtyp("mp42", 32), "video/mp4"},
		{"mp4 M4V", videoFtyp("M4V ", 32), "video/mp4"},
		{"mov qt first", movBytes(32), "video/quicktime"},
		{"webm", webmBytes(64), "video/webm"},
		{"heic", videoFtyp("heic", 32), ""},
		{"avif", videoFtyp("avif", 32), ""},
		{"mif1", videoFtyp("mif1", 32), ""},
		{"m4a", videoFtyp("M4A ", 32), ""},
		{"truncated ftyp", mp4Bytes(11), ""},
		{"webm doctype too far", long, ""},
		{"matroska", matroska, ""},
	}
	for _, tc := range cases {
		if got := detectAttachmentMIME(tc.in); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestValidateAttachmentMIMEVideoMismatch(t *testing.T) {
	ok := []struct {
		declared string
		data     []byte
	}{{"video/mp4", mp4Bytes(32)}, {"video/quicktime", movBytes(32)}, {"video/webm", webmBytes(64)}}
	for _, c := range ok {
		if err := validateAttachmentMIME(c.declared, c.data); err != nil {
			t.Errorf("%s: %v", c.declared, err)
		}
	}
	bad := []struct {
		declared string
		data     []byte
	}{
		{"video/mp4", movBytes(32)},
		{"video/quicktime", mp4Bytes(32)},
		{"video/webm", mp4Bytes(32)},
		{"image/png", mp4Bytes(32)},
		{"video/mp4", pngBytes()},
		{"video/x-matroska", webmBytes(64)},
	}
	for _, c := range bad {
		if err := validateAttachmentMIME(c.declared, c.data); err == nil {
			t.Errorf("%s accepted mismatching bytes", c.declared)
		}
	}
}

func TestAttachmentMaxBytesFor(t *testing.T) {
	for _, ct := range []string{"image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf"} {
		if got := attachmentMaxBytesFor(ct); got != 5<<20 {
			t.Errorf("%s: %d", ct, got)
		}
	}
	for _, ct := range []string{"video/mp4", "video/webm", "video/quicktime", " Video/MP4 "} {
		if got := attachmentMaxBytesFor(ct); got != 25<<20 {
			t.Errorf("%s: %d", ct, got)
		}
		if !isVideoAttachmentMIME(ct) {
			t.Errorf("%s not video", ct)
		}
	}
	if isVideoAttachmentMIME("image/png") || isVideoAttachmentMIME("video/x-matroska") {
		t.Fatal("non-allowed type treated as video")
	}
}

func TestStripAttachmentMarkupWithTitle(t *testing.T) {
	path := AttachmentContentPath(7, 3)
	otherPath := AttachmentContentPath(7, 33)
	text := "a ![v](" + path + ` "video") b ![i](` + path + ` "sm") c ![x](` + otherPath + ` "video") d ![p](` + path + ") e"
	got := stripAttachmentMarkup(text, 7, 3)
	want := "a  b  c ![x](" + otherPath + ` "video") d  e`
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func uploadVideo(t *testing.T, h http.Handler, number int64, ct string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	return postAttachment(t, h, number, "description", "]", ct, body, nil)
}

func newVideoCard(t *testing.T, repo *memoryRepo, title string) Item {
	t.Helper()
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: title, ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	return card
}

func TestCreateAttachmentVideoAccepted(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card := newVideoCard(t, repo, "v")
	for _, c := range []struct {
		ct   string
		data []byte
	}{{"video/mp4", mp4Bytes(64)}, {"video/webm", webmBytes(64)}, {"video/quicktime", movBytes(64)}} {
		rec := uploadVideo(t, h, card.Number, c.ct, c.data)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", c.ct, rec.Code, rec.Body)
		}
		var att Attachment
		if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil {
			t.Fatal(err)
		}
		if att.ContentType != c.ct || att.OriginalName != "video" {
			t.Fatalf("%+v", att)
		}
	}
}

func TestCreateAttachmentVideoSizeLimits(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card := newVideoCard(t, repo, "v")
	// 6 MiB video is fine; a 6 MiB image or PDF is not.
	if rec := uploadVideo(t, h, card.Number, "video/mp4", mp4Bytes(6<<20)); rec.Code != http.StatusCreated {
		t.Fatalf("6MiB video: %d %s", rec.Code, rec.Body)
	}
	if rec := uploadVideo(t, h, card.Number, "video/mp4", mp4Bytes(25<<20)); rec.Code != http.StatusCreated {
		t.Fatalf("25MiB video: %d %s", rec.Code, rec.Body)
	}
	rec := uploadVideo(t, h, card.Number, "video/mp4", mp4Bytes(25<<20+1))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("25MiB+1 video: %d", rec.Code)
	}
	img := postPNG(t, h, card.Number, "description", "a.png", paddedPNG(5<<20+1), nil)
	if img.Code != http.StatusBadRequest || !strings.Contains(img.Body.String(), "画像・PDFは5MiB以下") {
		t.Fatalf("image over: %d %s", img.Code, img.Body)
	}
	pdf := make([]byte, 5<<20+1)
	copy(pdf, pdfBytes())
	rec = postPDF(t, h, card.Number, "description", "a.pdf", pdf, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "画像・PDFは5MiB以下") {
		t.Fatalf("pdf over: %d %s", rec.Code, rec.Body)
	}
	big := mp4Bytes(25<<20 - 100)
	big = append(big, make([]byte, 200)...)
	rec = uploadVideo(t, h, card.Number, "video/mp4", big)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "動画は25MiB以下") {
		t.Fatalf("video over: %d %s", rec.Code, rec.Body)
	}
}

func TestCreateAttachmentVideoRejections(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card := newVideoCard(t, repo, "v")
	for name, c := range map[string]struct {
		ct   string
		data []byte
	}{
		"declared mp4 but mov": {"video/mp4", movBytes(64)},
		"heic brand":           {"video/mp4", videoFtyp("heic", 64)},
		"ftyp only 8 bytes":    {"video/mp4", mp4Bytes(8)},
		"png as video":         {"video/mp4", pngBytes()},
		"video as png":         {"image/png", mp4Bytes(64)},
		"unsupported type":     {"video/x-matroska", webmBytes(64)},
	} {
		if rec := uploadVideo(t, h, card.Number, c.ct, c.data); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	// Whole-body cap is the video cap, with the shared wording.
	rec := uploadVideo(t, h, card.Number, "video/mp4", mp4Bytes(int(attachmentMaxMultipartRequestBytes)+1))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "画像・PDFは5MiB以下、動画は25MiB以下です。") {
		t.Fatalf("body cap: %d %s", rec.Code, rec.Body)
	}
}

func TestCreateAttachmentVideoProjectQuota(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	repo.maxProjectAttachmentBytes = 10 << 20
	card := newVideoCard(t, repo, "v")
	if rec := uploadVideo(t, h, card.Number, "video/mp4", mp4Bytes(6<<20)); rec.Code != http.StatusCreated {
		t.Fatalf("first: %d %s", rec.Code, rec.Body)
	}
	rec := uploadVideo(t, h, card.Number, "video/mp4", mp4Bytes(6<<20))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "上限") {
		t.Fatalf("quota: %d %s", rec.Code, rec.Body)
	}
}

func TestAttachmentVideoContentRangeAndETag(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card := newVideoCard(t, repo, "v")
	data := mp4Bytes(1000)
	for i := 100; i < 1000; i++ {
		data[i] = byte(i)
	}
	rec := uploadVideo(t, h, card.Number, "video/mp4", data)
	var att Attachment
	if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil || rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	path := "/api/items/by-number/" + strconv.FormatInt(card.Number, 10) + "/attachments/" + strconv.FormatInt(att.ID, 10) + "/content"

	full := request(h, "GET", path, "")
	if full.Code != 200 || !bytes.Equal(full.Body.Bytes(), data) {
		t.Fatalf("full: %d len=%d", full.Code, full.Body.Len())
	}
	if full.Header().Get("Content-Disposition") != "" || full.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("headers %v", full.Header())
	}
	if full.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("Accept-Ranges=%q", full.Header().Get("Accept-Ranges"))
	}
	etag := full.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no etag")
	}

	get := func(hdr map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	part := get(map[string]string{"Range": "bytes=100-109"})
	if part.Code != http.StatusPartialContent || !bytes.Equal(part.Body.Bytes(), data[100:110]) ||
		part.Header().Get("Content-Range") != "bytes 100-109/1000" {
		t.Fatalf("range: %d %q %q", part.Code, part.Header().Get("Content-Range"), part.Body.Bytes())
	}
	// A matching If-Range keeps the range; a stale one returns the whole body.
	if r := get(map[string]string{"Range": "bytes=0-9", "If-Range": etag}); r.Code != http.StatusPartialContent {
		t.Fatalf("if-range match: %d", r.Code)
	}
	if r := get(map[string]string{"Range": "bytes=0-9", "If-Range": `"stale"`}); r.Code != http.StatusOK {
		t.Fatalf("if-range stale: %d", r.Code)
	}
	if r := get(map[string]string{"Range": "bytes=5000-6000"}); r.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("out of range: %d", r.Code)
	}
	if r := get(map[string]string{"If-None-Match": etag}); r.Code != http.StatusNotModified {
		t.Fatalf("etag: %d", r.Code)
	}
	other := newVideoCard(t, repo, "other")
	wrong := request(h, "GET", "/api/items/by-number/"+strconv.FormatInt(other.Number, 10)+"/attachments/"+strconv.FormatInt(att.ID, 10)+"/content", "")
	if wrong.Code != http.StatusNotFound {
		t.Fatalf("other item: %d", wrong.Code)
	}
}

// Video GETs read the body inside the slot and write it after releasing it, so more concurrent
// GETs than slots do not get a 503: up to maxHeldVideos (8) at once all succeed. Beyond that the
// video hold answers 503 (TestAttachmentVideoContentHoldLimitBeyondEight).
func TestAttachmentVideoContentManyConcurrentGETs(t *testing.T) {
	h, repo, _ := attachmentHandler(t)
	card := newVideoCard(t, repo, "v")
	rec := uploadVideo(t, h, card.Number, "video/mp4", mp4Bytes(4096))
	var att Attachment
	if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil || rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	path := "/api/items/by-number/" + strconv.FormatInt(card.Number, 10) + "/attachments/" + strconv.FormatInt(att.ID, 10) + "/content"
	var wg sync.WaitGroup
	codes := make([]int, maxHeldVideos)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = request(h, "GET", path, "").Code
		}()
	}
	wg.Wait()
	for i, c := range codes {
		if c != 200 {
			t.Fatalf("request %d: %d", i, c)
		}
	}
}
