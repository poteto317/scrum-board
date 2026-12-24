package kanban

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

const (
	projectAIChatImageMultipartMaxMemory = attachmentMultipartMaxMemory
	projectAIChatImageMultipartOverhead  = attachmentMultipartOverhead
	// The cap is applied before the type is known, so it is the video limit.
	projectAIChatImageMaxMultipartBytes = attachmentVideoMaxBytes + projectAIChatImageMultipartMaxMemory + projectAIChatImageMultipartOverhead
)

func (h handler) createProjectAIChatImage(w http.ResponseWriter, r *http.Request) {
	user, project, ok := h.projectChatScope(w, r)
	if !ok {
		return
	}
	h.withAttachmentSlot(w, r, attachmentSlotNoWait, func() { h.createProjectAIChatImageBody(w, r, user, project) })
}

func (h handler) createProjectAIChatImageBody(w http.ResponseWriter, r *http.Request, user User, project Project) {
	r.Body = http.MaxBytesReader(w, r.Body, projectAIChatImageMaxMultipartBytes)
	err := r.ParseMultipartForm(projectAIChatImageMultipartMaxMemory)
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
	file, header, err := r.FormFile("file")
	if err != nil {
		invalid(w, "file を指定してください。")
		return
	}
	defer file.Close()
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if i := strings.Index(contentType, ";"); i >= 0 {
		contentType = strings.TrimSpace(contentType[:i])
	}
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	if !isChatAttachableMIME(contentType) {
		invalid(w, msgProjectChatImageType)
		return
	}
	data, tooLarge, err := readUpToLimit(file, attachmentMaxBytesFor(contentType))
	if err != nil {
		fail(w, err)
		return
	}
	if tooLarge {
		invalid(w, attachmentTooLargeMessage(contentType))
		return
	}
	if err := validateProjectAIChatImageMIME(contentType, data); err != nil {
		invalid(w, msgProjectChatImageType)
		return
	}
	// The count and byte limits of the unlinked uploads are checked and the row inserted in one
	// transaction by the repository, so concurrent uploads cannot pass them together.
	created, err := h.repo.CreateProjectAIChatImage(r.Context(), project.ID, user.ID, contentType, data)
	if err != nil {
		switch {
		case errors.Is(err, errProjectAIChatImagePendingFull):
			invalid(w, msgProjectChatImagePendingMax)
		case errors.Is(err, errProjectAIChatImagePendingBytes):
			invalid(w, msgProjectChatImagePendingBytes)
		case errors.Is(err, errProjectAIChatImageBusy):
			reply(w, http.StatusServiceUnavailable, map[string]string{"message": attachmentSlotBusyMsg})
		case errors.Is(err, ErrAttachmentInvalid):
			invalid(w, msgProjectChatImageType)
		default:
			fail(w, err)
		}
		return
	}
	reply(w, http.StatusCreated, created)
}

func (h handler) getProjectAIChatImageContent(w http.ResponseWriter, r *http.Request) {
	if !setAttachmentContentDeadlines(w) {
		return
	}
	user, project, ok := h.projectChatScope(w, r)
	if !ok {
		return
	}
	imageID, ok := pathID(w, r, "iid", "IDが不正です。")
	if !ok {
		return
	}
	// The row without its bytes is read first: it must belong to the caller before a 304 (another
	// user's or project's image is a 404), and it gives the ETag without opening the blob.
	meta, err := h.repo.GetProjectAIChatImageMeta(r.Context(), project.ID, user.ID, imageID)
	if err != nil {
		failProjectAIChatImage(w, err)
		return
	}
	etag := projectAIChatImageETag(meta)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		setAttachmentCacheHeaders(w, etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	// The bytes are read inside the slot (the database read is the heavy part, with several
	// copies of a video in memory) and written after it is given back, so a slow player does
	// not hold a slot. http.ServeContent answers Range (seeking a video).
	var img ProjectAIChatImage
	var data []byte
	var loaded bool
	release := func() {}
	h.withAttachmentSlot(w, r, h.contentSlotWait(), func() {
		// A video is held in memory until ServeContent has written it out; the hold (shared with
		// the attachment videos) is taken before the read and given back after the write.
		if isVideoAttachmentMIME(meta.ContentType) {
			rel, ok := h.acquireVideoHold(w)
			if !ok {
				return
			}
			release = rel
		}
		var gerr error
		img, data, gerr = h.repo.GetProjectAIChatImage(r.Context(), project.ID, user.ID, imageID)
		if gerr != nil {
			release()
			failProjectAIChatImage(w, gerr)
			return
		}
		loaded = true
	})
	if !loaded {
		return
	}
	defer release()
	// The cache headers are set only now that the bytes are in hand: a row that vanished between
	// the two reads is a plain 404.
	setAttachmentCacheHeaders(w, etag)
	w.Header().Set("Content-Type", img.ContentType)
	http.ServeContent(w, r, "", img.CreatedAt, bytes.NewReader(data))
}

func failProjectAIChatImage(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		failProject(w, ErrNotFound)
		return
	}
	fail(w, err)
}

// projectAIChatImageETag is made from the row (id and created_at in microseconds), never from the
// bytes: an image does not change after it is stored.
func projectAIChatImageETag(meta ProjectAIChatImageMeta) string {
	return `"` + strconv.FormatInt(meta.ID, 10) + "-" + strconv.FormatInt(meta.CreatedAt.UnixMicro(), 10) + `"`
}

func (h handler) purgeExpiredPendingAIChatImages(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.requireJobRunnerAuth(w, r)
	if !ok {
		return
	}
	cutoff := h.now().UTC().Add(-projectAIChatImagePendingTTL)
	n, err := h.repo.PurgeExpiredPendingProjectAIChatImages(ctx, cutoff)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]int64{"purged": n})
}

// registerProjectAIImageRoutes registers the project AI chat image and pending-image purge routes.
func registerProjectAIImageRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("POST /api/projects/{id}/ai-chat-images", h.createProjectAIChatImage)
	mux.HandleFunc("GET /api/projects/{id}/ai-chat-images/{iid}/content", h.getProjectAIChatImageContent)
	mux.HandleFunc("POST /api/ai-chat-images/purge", h.purgeExpiredPendingAIChatImages)
}
