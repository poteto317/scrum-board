package kanban

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	attachmentMultipartMaxMemory = 1 << 20 // 1 MiB in memory; rest to temp
	// Overhead for multipart boundaries / headers beyond the file payload.
	attachmentMultipartOverhead = 64 * 1024
	// The body cap is applied before the type is known, so it is the video limit; a smaller
	// limit of an image or PDF is checked by type once the part is read.
	attachmentMaxMultipartRequestBytes = attachmentVideoMaxBytes + attachmentMultipartMaxMemory + attachmentMultipartOverhead
)

// msgAttachmentTooLarge is the wording when the size is over but the kind is not known.
const (
	msgAttachmentTooLarge      = "添付できるのは、画像・PDFは5MiB以下、動画は25MiB以下です。"
	msgAttachmentImageTooLarge = "画像・PDFは5MiB以下にしてください。"
	msgAttachmentVideoTooLarge = "動画は25MiB以下にしてください。"
)

func (h handler) listAttachments(w http.ResponseWriter, r *http.Request) {
	card, ok := h.commentParentItem(w, r, false)
	if !ok {
		return
	}
	list, err := h.repo.ListAttachments(r.Context(), card.ID)
	if err != nil {
		fail(w, err)
		return
	}
	if list == nil {
		list = []Attachment{}
	}
	reply(w, http.StatusOK, map[string][]Attachment{"attachments": list})
}

func (h handler) createAttachment(w http.ResponseWriter, r *http.Request) {
	card, ok := h.commentParentItem(w, r, true)
	if !ok {
		return
	}
	h.withAttachmentSlot(w, r, attachmentSlotNoWait, func() { h.createAttachmentBody(w, r, card) })
}

func (h handler) createAttachmentBody(w http.ResponseWriter, r *http.Request, card Item) {
	r.Body = http.MaxBytesReader(w, r.Body, attachmentMaxMultipartRequestBytes)
	err := r.ParseMultipartForm(attachmentMultipartMaxMemory)
	if r.MultipartForm != nil {
		mf := r.MultipartForm
		defer func() { _ = mf.RemoveAll() }()
	}
	if err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			invalid(w, msgAttachmentTooLarge)
			return
		}
		invalid(w, "multipart の形式を確認してください。")
		return
	}
	if errMsg := attachmentUnknownMultipartFields(r); errMsg != "" {
		invalid(w, errMsg)
		return
	}
	field := strings.TrimSpace(r.FormValue("field"))
	if field == "" {
		invalid(w, "field を指定してください。")
		return
	}
	if _, err := normalizeAttachmentField(field); err != nil {
		invalid(w, "field は description / solution / comment のいずれかです。")
		return
	}
	var commentID *int64
	if raw := strings.TrimSpace(r.FormValue("commentId")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			invalid(w, "commentId が不正です。")
			return
		}
		commentID = &n
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		invalid(w, "file を指定してください。")
		return
	}
	defer file.Close()
	if header.Size > attachmentVideoMaxBytes {
		invalid(w, msgAttachmentTooLarge)
		return
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	// Strip parameters (e.g. charset) — still must be exact allowlist base type.
	if i := strings.Index(contentType, ";"); i >= 0 {
		contentType = strings.TrimSpace(contentType[:i])
	}
	contentType = strings.ToLower(contentType)
	// header.Size is only a hint (CreateAttachment reads the bytes), but it spares reading a
	// file that is already over the limit of its kind.
	if _, known := allowedAttachmentMIME[contentType]; known && header.Size > attachmentMaxBytesFor(contentType) {
		invalid(w, attachmentTooLargeMessage(contentType))
		return
	}
	var userID *int64
	if u := requestUserPtr(r); u != nil {
		id := u.ID
		userID = &id
	}
	created, err := h.repo.CreateAttachment(r.Context(), h.blobs, card.ID, field, commentID, header.Filename, contentType, header.Size, file, userID)
	if err != nil {
		failAttachment(w, err)
		return
	}
	reply(w, http.StatusCreated, created)
}

// attachmentContentIOTimeout replaces TimeoutHandler for GET …/content so the body can stream
// without buffering the whole response (card #188).
// 300s: a video is fetched again by Range (seek) and over a slow line; the aim is only to cut a
// connection that has stalled.
const attachmentContentIOTimeout = 300 * time.Second

func (h handler) getAttachmentContent(w http.ResponseWriter, r *http.Request) {
	if !setAttachmentContentDeadlines(w) {
		return
	}
	card, ok := h.attachmentContentParent(w, r)
	if !ok {
		return
	}
	attachmentID, ok := attachmentPathID(w, r)
	if !ok {
		return
	}
	// The row is read first: it must exist for this item before a 304 (a deleted or foreign
	// attachment is a 404), and it gives the ETag without opening the blob.
	attachment, err := h.repo.GetAttachment(r.Context(), card.ID, attachmentID)
	if err != nil {
		failAttachment(w, err)
		return
	}
	etag := attachmentETag(attachment)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		setAttachmentCacheHeaders(w, etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	// A video is read into memory inside the slot and written after the slot is given back
	// (http.ServeContent: Range, If-Range), so one slow player does not hold a slot. What the
	// slot no longer bounds is bounded by the video hold, taken before the read and kept until
	// the write is over.
	var video []byte
	var videoType string
	var loaded bool
	release := func() {}
	h.withAttachmentSlot(w, r, h.contentSlotWait(), func() {
		if !isVideoAttachmentMIME(attachment.ContentType) {
			h.serveAttachmentContent(w, r, card.ID, attachmentID, etag, attachment.ContentType, attachment.OriginalName, attachment.ByteSize)
			return
		}
		rel, ok := h.acquireVideoHold(w)
		if !ok {
			return
		}
		data, ct, lerr := h.loadVideoAttachmentContent(r.Context(), card.ID, attachmentID, attachment.ContentType, attachment.ByteSize)
		if lerr != nil {
			rel()
			failAttachment(w, lerr)
			return
		}
		video, videoType, release, loaded = data, ct, rel, true
	})
	if !loaded {
		return
	}
	defer release()
	w.Header().Set("Content-Type", videoType)
	setAttachmentCacheHeaders(w, etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(video))
}

// maxHeldVideos is how many videos may sit in memory at once (read, not yet written out), for
// attachments and AI chat videos together: 8 x 25 MiB = 200 MiB.
const maxHeldVideos = 8

// acquireVideoHold takes one place for a video held in memory; the returned func gives it back.
// When none is free it answers the busy 503 and reports false.
func (h handler) acquireVideoHold(w http.ResponseWriter) (func(), bool) {
	if h.videoHold == nil {
		return func() {}, true
	}
	select {
	case h.videoHold <- struct{}{}:
		return func() { <-h.videoHold }, true
	default:
		reply(w, http.StatusServiceUnavailable, map[string]string{"message": attachmentSlotBusyMsg})
		return nil, false
	}
}

// setAttachmentContentDeadlines sets Read/Write deadlines via ResponseController.
// ErrNotSupported (httptest) is ignored; other errors are a 500.
func setAttachmentContentDeadlines(w http.ResponseWriter) bool {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(attachmentContentIOTimeout)
	if err := rc.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Error("attachment content SetReadDeadline", "error", err)
		reply(w, http.StatusInternalServerError, map[string]string{"message": "処理に失敗しました。時間をおいて再試行してください。"})
		return false
	}
	if err := rc.SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Error("attachment content SetWriteDeadline", "error", err)
		reply(w, http.StatusInternalServerError, map[string]string{"message": "処理に失敗しました。時間をおいて再試行してください。"})
		return false
	}
	return true
}

// attachmentContentParent loads ACL columns only (no description) for GET content.
func (h handler) attachmentContentParent(w http.ResponseWriter, r *http.Request) (Item, bool) {
	number, ok := taskNumber(w, r)
	if !ok {
		return Item{}, false
	}
	pid, err := h.resolveProjectIDForAttachmentContent(r)
	if err != nil {
		fail(w, err)
		return Item{}, false
	}
	card, err := h.repo.GetItemACLByNumber(r.Context(), number, pid)
	if err != nil {
		fail(w, err)
		return Item{}, false
	}
	if _, _, ok := h.requireView(w, r, card); !ok {
		return Item{}, false
	}
	return card, true
}

// resolveProjectIDForAttachmentContent matches resolveByNumberProjectID's ErrProject contract
// but uses ProjectExists instead of ListProjects.
func (h handler) resolveProjectIDForAttachmentContent(r *http.Request) (int64, error) {
	return h.resolveByNumberProjectIDWith(r, h.repo.ProjectExists)
}

// attachmentCacheControl: bytes never change for an attachment id, so the browser may keep a
// private copy, but no-cache forces revalidation on every use. Permission and existence are
// checked before any 304 (L-1121); a matching ETag still avoids reopening the blob.
const attachmentCacheControl = "private, no-cache"

// The cache headers are set only on a 200 or 304, so an error response is never cached.
func setAttachmentCacheHeaders(w http.ResponseWriter, etag string) {
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", attachmentCacheControl)
	// A different session (another user on the same browser; the session may also come from an
	// Authorization header) must not reuse the cached copy.
	w.Header().Add("Vary", "Cookie, Authorization")
}

func attachmentETag(a Attachment) string {
	return `"` + strconv.FormatInt(a.ID, 10) + "-" + strconv.FormatInt(a.ByteSize, 10) + `"`
}

// etagMatches reports whether an If-None-Match header lists etag (or *), comparing weakly.
func etagMatches(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == "*" || candidate == etag {
			return true
		}
	}
	return false
}

// loadVideoAttachmentContent reads a video blob into memory and returns it with its type. The
// buffer is sized from the row's ByteSize and at most ByteSize+1 bytes are read, so a blob that
// does not match the row (longer or shorter) is an error, not a larger allocation.
func (h handler) loadVideoAttachmentContent(ctx context.Context, itemID, attachmentID int64, contentType string, byteSize int64) ([]byte, string, error) {
	if byteSize < 0 || byteSize > attachmentVideoMaxBytes {
		return nil, "", fmt.Errorf("attachment %d: byte size %d out of range", attachmentID, byteSize)
	}
	rc, storedType, err := h.repo.OpenAttachmentContent(ctx, h.blobs, itemID, attachmentID)
	if err != nil {
		return nil, "", err
	}
	defer rc.Close()
	if storedType != "" {
		contentType = storedType
	}
	var buf bytes.Buffer
	buf.Grow(int(byteSize))
	if _, err = buf.ReadFrom(io.LimitReader(rc, byteSize+1)); err != nil {
		return nil, "", err
	}
	if int64(buf.Len()) != byteSize {
		return nil, "", fmt.Errorf("attachment %d: blob is %d bytes, row says %d", attachmentID, buf.Len(), byteSize)
	}
	return buf.Bytes(), contentType, nil
}

// serveAttachmentContent streams an image or PDF blob.
func (h handler) serveAttachmentContent(w http.ResponseWriter, r *http.Request, itemID, attachmentID int64, etag, contentType, originalName string, byteSize int64) {
	rc, storedType, err := h.repo.OpenAttachmentContent(r.Context(), h.blobs, itemID, attachmentID)
	if err != nil {
		failAttachment(w, err)
		return
	}
	defer rc.Close()
	if storedType != "" {
		contentType = storedType
	}
	w.Header().Set("Content-Type", contentType)
	if !isImageAttachmentMIME(contentType) {
		w.Header().Set("Content-Disposition", contentDispositionAttachment(originalName, contentType))
	}
	setAttachmentCacheHeaders(w, etag)
	if byteSize >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(byteSize, 10))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}

// contentDispositionAttachment builds a header-safe Content-Disposition for downloads.
// Header encoding is local to HTTP responses (not markdown label sanitization).
// For PDF, the download name always ends with .pdf so a spoofed .html suffix cannot stick.
func contentDispositionAttachment(name, contentType string) string {
	name = scrubAttachmentDisplayName(name)
	if name == "" {
		name = "file"
	}
	if strings.EqualFold(contentType, "application/pdf") && !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name = name + ".pdf"
	}
	ascii := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r == '"' || r == '\\' || r < 0x20 || r == 0x7f:
			ascii = append(ascii, '_')
		case r > 0x7e:
			ascii = append(ascii, '_')
		default:
			ascii = append(ascii, r)
		}
	}
	fallback := string(ascii)
	if strings.Trim(fallback, "_") == "" {
		fallback = "file"
	}
	var encoded strings.Builder
	for _, b := range []byte(name) {
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') ||
			b == '.' || b == '_' || b == '-' {
			encoded.WriteByte(b)
			continue
		}
		encoded.WriteByte('%')
		encoded.WriteByte("0123456789ABCDEF"[b>>4])
		encoded.WriteByte("0123456789ABCDEF"[b&0x0f])
	}
	return `attachment; filename="` + fallback + `"; filename*=UTF-8''` + encoded.String()
}

func (h handler) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	card, ok := h.commentParentItem(w, r, true)
	if !ok {
		return
	}
	attachmentID, ok := attachmentPathID(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeleteAttachment(r.Context(), h.blobs, card.ID, attachmentID, card.Number); err != nil {
		failAttachment(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func attachmentPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return pathID(w, r, "id", "添付IDが不正です。")
}

func attachmentUnknownMultipartFields(r *http.Request) string {
	allowed := map[string]struct{}{"file": {}, "field": {}, "commentId": {}}
	if r.MultipartForm == nil {
		return ""
	}
	for key := range r.MultipartForm.Value {
		if _, ok := allowed[key]; !ok {
			return "不明なフィールドがあります。"
		}
	}
	for key := range r.MultipartForm.File {
		if _, ok := allowed[key]; !ok {
			return "不明なフィールドがあります。"
		}
	}
	return ""
}

// attachmentTooLargeMessage words the size error of a known type: video or image/PDF.
func attachmentTooLargeMessage(contentType string) string {
	if isVideoAttachmentMIME(contentType) {
		return msgAttachmentVideoTooLarge
	}
	return msgAttachmentImageTooLarge
}

// userAttachmentRefusal returns the status and the message for an upload that the limit of the user refuses,
// and 0 for any other error.
func userAttachmentRefusal(err error) (int, string) {
	switch {
	case errors.Is(err, ErrAttachmentUserQuota):
		return http.StatusBadRequest, msgAttachmentUserQuota
	case errors.Is(err, errUserAttachmentsBusy):
		return http.StatusServiceUnavailable, attachmentSlotBusyMsg
	}
	return 0, ""
}

// attachmentRefusal returns the status and the message for an upload that a rule refuses, and 0 for any
// other error.
func attachmentRefusal(err error) (int, string) {
	switch {
	case errors.Is(err, ErrAttachmentLimit):
		return http.StatusBadRequest, "添付はアイテムあたり20件までです。"
	case errors.Is(err, ErrAttachmentQuota):
		return http.StatusBadRequest, "このプロジェクトの添付容量の上限に達しています。"
	case errors.Is(err, errAttachmentVideoTooLarge):
		return http.StatusBadRequest, msgAttachmentVideoTooLarge
	case errors.Is(err, errAttachmentImageTooLarge):
		return http.StatusBadRequest, msgAttachmentImageTooLarge
	case errors.Is(err, ErrAttachmentInvalid):
		return http.StatusBadRequest, "添付の形式またはサイズを確認してください。"
	case errors.Is(err, ErrBlobStorageUnavailable):
		return http.StatusServiceUnavailable, "添付ストレージが設定されていません。"
	}
	return userAttachmentRefusal(err)
}

func failAttachment(w http.ResponseWriter, err error) {
	if status, message := attachmentRefusal(err); status != 0 {
		reply(w, status, map[string]string{"message": message})
		return
	}
	failNotFound(w, err, "添付が見つかりません。")
}

func (h handler) purgeBlobsBestEffort(r *http.Request, keys []string) {
	purgeAttachmentBlobs(r.Context(), h.blobs, keys)
}

// purgeOrphanAttachmentBlobs deletes blobs only when the object_key row is already gone
// (avoids deleting a restored item's blob after a race with trash purge).
func (h handler) purgeOrphanAttachmentBlobs(r *http.Request, keys []string) {
	if h.blobs == nil || len(keys) == 0 {
		return
	}
	ctx := r.Context()
	orphans := make([]string, 0, len(keys))
	for _, key := range keys {
		if key == "" {
			continue
		}
		exists, err := h.repo.AttachmentObjectKeyExists(ctx, key)
		if err != nil || exists {
			continue
		}
		orphans = append(orphans, key)
	}
	purgeAttachmentBlobs(ctx, h.blobs, orphans)
}

// registerAttachmentRoutes registers the attachment routes.
func registerAttachmentRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/items/by-number/{number}/attachments", h.listAttachments)
	mux.HandleFunc("POST /api/items/by-number/{number}/attachments", h.createAttachment)
	mux.HandleFunc("GET /api/items/by-number/{number}/attachments/{id}/content", h.getAttachmentContent)
	mux.HandleFunc("DELETE /api/items/by-number/{number}/attachments/{id}", h.deleteAttachment)
}
