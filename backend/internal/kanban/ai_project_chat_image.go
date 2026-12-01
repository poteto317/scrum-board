package kanban

import (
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

// ProjectAIChatImageRef is the public slice on a user chat message.
type ProjectAIChatImageRef struct {
	ID          int64  `json:"id"`
	ContentType string `json:"contentType"`
	ContentURL  string `json:"contentUrl"`
}

const (
	projectAIChatImageMaxCount = 4
	// Same byte cap as item attachments.
	projectAIChatImageMaxBytes = attachmentMaxBytes
)

func projectAIChatImageContentPath(projectID, imageID int64) string {
	return fmt.Sprintf("/api/projects/%d/ai-chat-images/%d/content", projectID, imageID)
}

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
