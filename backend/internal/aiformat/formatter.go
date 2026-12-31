// Package aiformat turns a card draft into a tidy title and description, with the Claude API or with
// a project chat model.
package aiformat

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"scrumboard/internal/kanban"
)

// MaxOutputTokens is the most output of one proofreading call.
const MaxOutputTokens = 8192

// Formatter implements kanban.ItemFormatter on top of the official Anthropic SDK.
type Formatter struct {
	model  string
	client anthropic.Client
}

// New builds a Formatter. The SDK never retries: a retry would outlast the request's own time limit.
func New(apiKey, model string, opts ...option.RequestOption) *Formatter {
	all := append([]option.RequestOption{option.WithAPIKey(apiKey), option.WithMaxRetries(0)}, opts...)
	return &Formatter{model: model, client: anthropic.NewClient(all...)}
}

type output struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
}

// Format asks Claude to tidy the draft. Every failure becomes a *Failure without upstream text.
func (f *Formatter) Format(ctx context.Context, draft kanban.Draft) (kanban.RefinedItem, int64, int64, error) {
	input, err := json.Marshal(draft)
	if err != nil {
		return kanban.RefinedItem{}, 0, 0, &Failure{Kind: kindInvalidOutput, Reason: "encode"}
	}
	message, err := f.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(f.model),
		MaxTokens: MaxOutputTokens,
		System:    []anthropic.TextBlockParam{{Text: systemPrompt}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(string(input)))},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffortLow,
			Format: anthropic.JSONOutputFormatParam{Schema: outputSchema},
		},
	})
	if err != nil {
		return kanban.RefinedItem{}, 0, 0, classify(err)
	}
	if message == nil { // a gateway can answer 200 with a JSON null body
		return kanban.RefinedItem{}, 0, 0, &Failure{Kind: kindInvalidOutput, Reason: "empty_body"}
	}
	switch message.StopReason {
	case anthropic.StopReasonEndTurn:
	case anthropic.StopReasonRefusal:
		return kanban.RefinedItem{}, message.Usage.InputTokens, message.Usage.OutputTokens, &Failure{Kind: kindRefusal}
	case anthropic.StopReasonMaxTokens:
		return kanban.RefinedItem{}, message.Usage.InputTokens, message.Usage.OutputTokens, &Failure{Kind: kindTruncated}
	default:
		return kanban.RefinedItem{}, message.Usage.InputTokens, message.Usage.OutputTokens, &Failure{Kind: kindInvalidOutput, Reason: "stop_reason"}
	}
	var text strings.Builder
	for _, block := range message.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	if text.Len() == 0 {
		return kanban.RefinedItem{}, message.Usage.InputTokens, message.Usage.OutputTokens, &Failure{Kind: kindInvalidOutput, Reason: "no_text"}
	}
	item, err := parse(text.String())
	if err != nil {
		return kanban.RefinedItem{}, message.Usage.InputTokens, message.Usage.OutputTokens, err
	}
	return item, message.Usage.InputTokens, message.Usage.OutputTokens, nil
}

func parse(text string) (kanban.RefinedItem, error) {
	var out output
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&out); err != nil || out.Title == nil || out.Description == nil {
		return kanban.RefinedItem{}, &Failure{Kind: kindInvalidOutput, Reason: "parse"}
	}
	if _, err := decoder.Token(); err != io.EOF {
		return kanban.RefinedItem{}, &Failure{Kind: kindInvalidOutput, Reason: "parse"}
	}
	return kanban.RefinedItem{Title: *out.Title, Description: *out.Description}, nil
}
