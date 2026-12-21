package kanban

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ProjectAIChatImage is one uploaded image for project AI chat (pending or linked to a message).
type ProjectAIChatImage struct {
	ID          int64     `json:"id"`
	ProjectID   int64     `json:"-"`
	UserID      int64     `json:"-"`
	ContentType string    `json:"contentType"`
	ByteSize    int64     `json:"byteSize"`
	ContentURL  string    `json:"contentUrl"`
	MessageID   *int64    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ProjectAIChatImageMeta is the row of an image without its bytes. It carries no ByteSize on
// purpose: the size is not read, and a zero in its place would look like a real value.
type ProjectAIChatImageMeta struct {
	ID          int64
	ProjectID   int64
	UserID      int64
	ContentType string
	MessageID   *int64
	CreatedAt   time.Time
}

// ProjectAIChatImageRef is the public slice on a user chat message.
type ProjectAIChatImageRef struct {
	ID          int64  `json:"id"`
	ContentType string `json:"contentType"`
	ContentURL  string `json:"contentUrl"`
}

const (
	projectAIChatImageMaxCount = 4
	// Cap unlinked uploads per user×project to limit orphan storage abuse.
	projectAIChatImagePendingMax = 20
	// Cap the bytes of unlinked uploads per user×project (videos are up to 25 MiB each).
	projectAIChatImagePendingMaxBytes = 100 << 20
	// Unlinked compose images older than this are removed by POST /api/ai-chat-images/purge.
	projectAIChatImagePendingTTL = 24 * time.Hour
)

func projectAIChatImageContentPath(projectID, imageID int64) string {
	return fmt.Sprintf("/api/projects/%d/ai-chat-images/%d/content", projectID, imageID)
}

const (
	msgProjectChatImagesWithReplace = "replaceFromMessageId と imageIds は同時に指定できません。"
	msgProjectChatImageIDsInvalid   = "imageIds が不正です。"
	msgProjectChatImageType         = "画像（jpeg / png / gif / webp）または動画（mp4 / webm / mov）を指定してください。"
	msgProjectChatImagePendingMax   = "未送信の添付が多すぎます。送信するか、不要な下書きをやめてから追加してください。"
	msgProjectChatImagePendingBytes = "未送信の添付の容量が上限（100MiB）に達しています。送信するか、不要な下書きをやめてから追加してください。"
)

var (
	errProjectAIChatImagePendingFull  = errors.New("project ai chat image pending count")
	errProjectAIChatImagePendingBytes = errors.New("project ai chat image pending bytes")
	// errProjectAIChatImageBusy: the upload lock of the user×project was not free in time.
	errProjectAIChatImageBusy = errors.New("project ai chat image upload busy")
)

// checkPendingLimits applies the limits of the unlinked uploads of one user×project to what is
// stored now (count, bytes) and what one more upload adds (add bytes). The count is checked first.
func checkPendingLimits(count, bytes, add int64) error {
	if count >= projectAIChatImagePendingMax {
		return errProjectAIChatImagePendingFull
	}
	if bytes+add > projectAIChatImagePendingMaxBytes {
		return errProjectAIChatImagePendingBytes
	}
	return nil
}

// normalizeProjectChatImageIDs checks count, positivity, and duplicates. It returns a copy.
func normalizeProjectChatImageIDs(ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > projectAIChatImageMaxCount {
		return nil, errProjectAIChatImageIDs
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, errProjectAIChatImageIDs
		}
		if _, ok := seen[id]; ok {
			return nil, errProjectAIChatImageIDs
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

var errProjectAIChatImageIDs = errors.New("project ai chat image ids invalid")

func validateProjectAIChatImageMIME(declared string, magic []byte) error {
	declared = strings.TrimSpace(strings.ToLower(declared))
	if i := strings.Index(declared, ";"); i >= 0 {
		declared = strings.TrimSpace(declared[:i])
	}
	// Images and videos only: a PDF cannot go to the model, so it is not accepted here.
	if !isChatAttachableMIME(declared) {
		return ErrAttachmentInvalid
	}
	got := detectAttachmentMIME(magic)
	if got == "" || got != declared {
		return ErrAttachmentInvalid
	}
	return nil
}
