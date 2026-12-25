package openaichat

import (
	"encoding/json"
	"strings"

	"scrumboard/internal/aicall"
	"scrumboard/internal/kanban"
)

// phaseCommentary marks a message the model writes while it works, before its answer.
const phaseCommentary = "commentary"

type outputItem struct {
	Type      string `json:"type"`
	Phase     string `json:"phase"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Content   []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// output is what the items of one response mean to the loop.
type output struct {
	calls            []kanban.ToolCall
	text, commentary string
	refused          bool
}

func readOutput(items []json.RawMessage) (output, error) {
	var out output
	for _, raw := range items {
		var item outputItem
		if err := json.Unmarshal(raw, &item); err != nil {
			return output{}, &aicall.Failure{Kind: aicall.KindInvalidOutput}
		}
		switch item.Type {
		case "function_call":
			out.calls = append(out.calls, kanban.ToolCall{ID: item.CallID, Name: item.Name, Input: json.RawMessage(item.Arguments)})
		case "message":
			for _, part := range item.Content {
				switch {
				case part.Type == "refusal":
					out.refused = true
				case part.Type == "output_text" && item.Phase == phaseCommentary:
					out.commentary += part.Text
				case part.Type == "output_text":
					out.text += part.Text
				}
			}
		}
	}
	return out, nil
}

// answer is the final text. Commentary is the answer only when there is nothing else.
func (o output) answer() (string, error) {
	if o.refused {
		return "", &aicall.Failure{Kind: aicall.KindRefusal}
	}
	for _, text := range []string{o.text, o.commentary} {
		if text = strings.TrimSpace(text); text != "" {
			return text, nil
		}
	}
	return "", &aicall.Failure{Kind: aicall.KindInvalidOutput}
}
