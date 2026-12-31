package aiformat

import (
	"context"
	"encoding/json"
	"strings"

	"scrumboard/internal/kanban"
)

// chatterFormatter tidies a draft with a project chat model, of any provider.
type chatterFormatter struct{ chatter kanban.ProjectChatter }

// FromChatter builds a formatter that asks the chat model once, without tools. The chatter's own
// output limit applies: give it MaxOutputTokens, as the chat limit would cut a long draft.
func FromChatter(c kanban.ProjectChatter) kanban.ItemFormatter { return chatterFormatter{chatter: c} }

// Format returns the chatter's error and token counts as they are.
func (f chatterFormatter) Format(ctx context.Context, draft kanban.Draft) (kanban.RefinedItem, int64, int64, error) {
	input, err := json.Marshal(draft)
	if err != nil {
		return kanban.RefinedItem{}, 0, 0, &Failure{Kind: kindInvalidOutput, Reason: "encode"}
	}
	turns := []kanban.ChatTurn{{Role: kanban.AIRoleUser, Body: string(input)}}
	text, in, out, err := f.chatter.ChatWithTools(ctx, systemPrompt, turns, nil, nil, 1)
	if err != nil {
		return kanban.RefinedItem{}, in, out, err
	}
	item, err := parse(unfence(text))
	if err != nil {
		return kanban.RefinedItem{}, in, out, err
	}
	return item, in, out, nil
}

// unfence removes a code fence around the whole answer: without a response schema some models add one.
func unfence(text string) string {
	text = strings.TrimSpace(text)
	body, fenced := strings.CutPrefix(text, "```")
	if !fenced {
		return text
	}
	body, fenced = strings.CutSuffix(body, "```")
	if !fenced {
		return text
	}
	return strings.TrimSpace(strings.TrimPrefix(body, "json"))
}
