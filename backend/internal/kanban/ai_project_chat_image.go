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
	// Same byte cap as item attachments.
	projectAIChatImageMaxBytes = attachmentMaxBytes
	// Unlinked compose images older than this are removed by POST /api/ai-chat-images/purge.
	projectAIChatImagePendingTTL = 24 * time.Hour
)

func projectAIChatImageContentPath(projectID, imageID int64) string {
	return fmt.Sprintf("/api/projects/%d/ai-chat-images/%d/content", projectID, imageID)
}

const (
	msgProjectChatImagesWithReplace = "replaceFromMessageId と imageIds は同時に指定できません。"
	msgProjectChatImageIDsInvalid   = "imageIds が不正です。"
)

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
	if !isImageAttachmentMIME(declared) {
		return ErrAttachmentInvalid
	}
	got := detectAttachmentMIME(magic)
	if got == "" || got != declared {
		return ErrAttachmentInvalid
	}
	return nil
}
