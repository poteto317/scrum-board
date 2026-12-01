package aichat

import (
	"strings"

	"scrumboard/internal/kanban"
)

// appendChatTurnSentApprox writes system + message text (and rough image size) into sent
// for failed-call usage estimates (must stay text-compatible with EstimateAIUsageTokens).
func appendChatTurnSentApprox(sent *strings.Builder, system string, messages []kanban.ChatTurn) {
	sent.WriteString(system)
	for _, m := range messages {
		sent.WriteString(m.Body)
		for _, img := range m.Images {
			sent.WriteString(img.MediaType)
			// Rough char budget for base64 (~4/3).
			sent.Write(make([]byte, (len(img.Data)*4+2)/3))
		}
	}
}
