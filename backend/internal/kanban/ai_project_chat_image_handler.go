package kanban

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	projectAIChatImageMultipartMaxMemory = attachmentMultipartMaxMemory
	projectAIChatImageMultipartOverhead  = attachmentMultipartOverhead
	projectAIChatImageMaxMultipartBytes  = projectAIChatImageMaxBytes + projectAIChatImageMultipartMaxMemory + projectAIChatImageMultipartOverhead
)

func (h handler) createProjectAIChatImage(w http.ResponseWriter, r *http.Request) {
	user, project, ok := h.projectChatScope(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, projectAIChatImageMaxMultipartBytes)
	err := r.ParseMultipartForm(projectAIChatImageMultipartMaxMemory)
	if r.MultipartForm != nil {
		mf := r.MultipartForm
		defer func() { _ = mf.RemoveAll() }()
	}
	if err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			invalid(w, "添付は5MiB以下にしてください。")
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
	data, err := io.ReadAll(io.LimitReader(file, projectAIChatImageMaxBytes+1))
	if err != nil {
		fail(w, err)
		return
	}
	if int64(len(data)) > projectAIChatImageMaxBytes {
		invalid(w, "添付は5MiB以下にしてください。")
		return
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if i := strings.Index(contentType, ";"); i >= 0 {
		contentType = strings.TrimSpace(contentType[:i])
	}
	if err := validateProjectAIChatImageMIME(contentType, data); err != nil {
		invalid(w, "画像ファイル（jpeg / png / gif / webp）を指定してください。")
		return
	}
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	pending, err := h.repo.CountPendingProjectAIChatImages(r.Context(), project.ID, user.ID)
	if err != nil {
		fail(w, err)
		return
	}
	if pending >= projectAIChatImagePendingMax {
		invalid(w, "未送信の画像が多すぎます。送信するか、不要な下書きをやめてから追加してください。")
		return
	}
	created, err := h.repo.CreateProjectAIChatImage(r.Context(), project.ID, user.ID, contentType, data)
	if err != nil {
		if errors.Is(err, ErrAttachmentInvalid) {
			invalid(w, "画像ファイル（jpeg / png / gif / webp）を指定してください。")
			return
		}
		fail(w, err)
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
	imageID, ok := pathPositiveInt64(w, r, "iid")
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
	img, data, err := h.repo.GetProjectAIChatImage(r.Context(), project.ID, user.ID, imageID)
	if err != nil {
		failProjectAIChatImage(w, err)
		return
	}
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
	if !h.requireJobRunnerAuth(w, r) {
		return
	}
	cutoff := h.now().UTC().Add(-projectAIChatImagePendingTTL)
	n, err := h.repo.PurgeExpiredPendingProjectAIChatImages(r.Context(), cutoff)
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
