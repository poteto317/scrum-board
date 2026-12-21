package aichat

import "scrumboard/internal/kanban"

// appendChatTurnSentApprox writes system + message text into sent and returns extra rune
// budget for images (base64 ~4/3) without allocating large buffers.
func appendChatTurnSentApprox(total *usageTotal, system string, messages []kanban.ChatTurn) {
	total.sent.WriteString(system)
	for _, m := range messages {
		total.sent.WriteString(m.Body)
		for _, img := range m.Images {
			if img.IsVideo() {
				continue // never sent to the model
			}
			total.sent.WriteString(img.MediaType)
			total.sentExtraRunes += (len(img.Data)*4 + 2) / 3
		}
	}
}
