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
	img, data, err := h.repo.GetProjectAIChatImage(r.Context(), project.ID, user.ID, imageID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			failProject(w, ErrNotFound)
			return
		}
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", img.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", img.CreatedAt, bytes.NewReader(data))
}

func pathPositiveInt64(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	raw := r.PathValue(name)
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		invalid(w, "IDが不正です。")
		return 0, false
	}
	return n, true
}
