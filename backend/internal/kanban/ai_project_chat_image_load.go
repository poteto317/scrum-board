package kanban

import "context"

// userMessageIDsForPastModelImages returns user message IDs whose image bytes may be
// re-injected for the model (last keepUsers user turns inside the historyTurns window).
func userMessageIDsForPastModelImages(msgs []ProjectAIMessage, maxTurns, keepUsers int) []int64 {
	if maxTurns <= 0 || keepUsers <= 0 || len(msgs) == 0 {
		return nil
	}
	maxMsgs := maxTurns * 2
	start := 0
	if len(msgs) > maxMsgs {
		start = len(msgs) - maxMsgs
	}
	window := msgs[start:]
	if len(window) > 0 && window[0].Role == AIRoleAssistant {
		window = window[1:]
	}
	out := make([]int64, 0, keepUsers)
	for i := len(window) - 1; i >= 0 && len(out) < keepUsers; i-- {
		if window[i].Role == AIRoleUser {
			out = append(out, window[i].ID)
		}
	}
	return out
}

func (h handler) loadPendingChatImages(ctx context.Context, projectID, userID int64, ids []int64) ([]ChatImage, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]ChatImage, 0, len(ids))
	for _, id := range ids {
		// The row without bytes first: a video is never given to the model, so its bytes are
		// not read, only a marker is kept for the "a video was attached" note.
		meta, err := h.repo.GetProjectAIChatImageMeta(ctx, projectID, userID, id)
		if err != nil {
			return nil, err
		}
		if isVideoAttachmentMIME(meta.ContentType) {
			out = append(out, ChatImage{MediaType: meta.ContentType})
			continue
		}
		img, data, err := h.repo.GetProjectAIChatImage(ctx, projectID, userID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, ChatImage{MediaType: img.ContentType, Data: data})
	}
	return out, nil
}
