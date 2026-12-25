package aicall

import (
	"strings"
	"unicode/utf8"

	"scrumboard/internal/kanban"
)

// Usage adds up what the model calls of one chat used.
type Usage struct {
	In, Out int64
	// sent is the text of everything sent so far (system, messages, tool results). A call
	// that fails without reported usage is counted by estimating its input from this.
	sent strings.Builder
	// extraRunes accounts for multimodal payload size without allocating huge builders.
	extraRunes int
}

// Sent notes text that every later call sends.
func (u *Usage) Sent(text string) { u.sent.WriteString(text) }

// SentTurns notes the system prompt and the conversation.
func (u *Usage) SentTurns(system string, turns []kanban.ChatTurn) {
	u.Sent(system)
	for _, m := range turns {
		u.Sent(m.Body)
		for _, img := range m.Images {
			if img.IsVideo() {
				continue // never sent to the model
			}
			u.Sent(img.MediaType)
			u.extraRunes += (len(img.Data)*4 + 2) / 3
		}
	}
}

// EstimateFailedCall counts a call that returned no usage, by the same rule as kanban's estimate.
func (u *Usage) EstimateFailedCall() {
	n := utf8.RuneCountInString(u.sent.String()) + u.extraRunes
	u.In += max(1, int64((n+3)/4))
}
