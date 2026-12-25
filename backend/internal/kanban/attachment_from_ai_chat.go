package kanban

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

type attachmentsFromAIChatImagesBody struct {
	ImageIDs []int64 `json:"imageIds"`
}

func (h handler) createAttachmentsFromAIChatImages(w http.ResponseWriter, r *http.Request) {
	card, ok := h.commentParentItem(w, r, true)
	if !ok {
		return
	}
	u, uok := requireUser(w, r)
	if !uok {
		return
	}
	var body attachmentsFromAIChatImagesBody
	if !decode(w, r, &body) {
		return
	}
	ids, err := normalizeProjectChatImageIDs(body.ImageIDs)
	if err != nil {
		invalid(w, msgProjectChatImageIDsInvalid)
		return
	}
	if len(ids) == 0 {
		invalid(w, msgProjectChatImageIDsInvalid)
		return
	}
	h.withAttachmentSlot(w, r, attachmentSlotNoWait, func() {
		attached, failed := 0, 0
		refused := "" // why the first refused image was not copied
		for i, imageID := range ids {
			img, data, gerr := h.repo.GetProjectAIChatImage(r.Context(), card.ProjectID, u.ID, imageID)
			if gerr != nil || len(data) == 0 {
				failed++
				continue
			}
			ct := strings.TrimSpace(strings.ToLower(img.ContentType))
			name := "chat-image-" + strconv.FormatInt(imageID, 10) + attachmentExtensionForMIME(ct)
			_, cerr := h.repo.CreateAttachment(
				withChatImagesToCopy(r.Context(), ids[i+1:]), h.blobs, card.ID, "description", nil,
				name, ct, int64(len(data)), bytes.NewReader(data), &u.ID,
			)
			if cerr != nil {
				if errors.Is(cerr, ErrBlobStorageUnavailable) {
					if attached == 0 {
						failAttachment(w, cerr)
						return
					}
					// 一部成功済みなら契約どおり 200 + failed（先行添付は残す）
					failed = len(ids) - attached
					break
				}
				if refused == "" {
					_, refused = attachmentRefusal(cerr)
				}
				failed++
				continue
			}
			attached++
		}
		result := map[string]any{"attached": attached, "failed": failed}
		if refused != "" {
			result["message"] = refused
		}
		reply(w, http.StatusOK, result)
	})
}

// attachmentExtensionForMIME is the file extension (with the dot) for an allowed chat attachment
// type; ".bin" for anything else.
func attachmentExtensionForMIME(contentType string) string {
	switch contentType {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/quicktime":
		return ".mov"
	default:
		return ".bin"
	}
}

// registerAttachmentFromAIChatRoutes registers the attachment-from-AI-chat-image routes.
func registerAttachmentFromAIChatRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("POST /api/items/by-number/{number}/attachments/from-ai-chat-images", h.createAttachmentsFromAIChatImages)
}
