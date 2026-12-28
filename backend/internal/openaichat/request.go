package openaichat

import (
	"encoding/json"
	"maps"

	"scrumboard/internal/aicall"
	"scrumboard/internal/kanban"
)

// request is the body of POST /v1/responses.
type request struct {
	Model           string    `json:"model"`
	Instructions    string    `json:"instructions"`
	Input           []any     `json:"input"`
	Tools           []tool    `json:"tools,omitempty"`
	ToolChoice      string    `json:"tool_choice,omitempty"`
	MaxOutputTokens int64     `json:"max_output_tokens"`
	Reasoning       reasoning `json:"reasoning"`
	Include         []string  `json:"include"`
	Store           bool      `json:"store"`
	Stream          bool      `json:"stream"`
}

type reasoning struct {
	Effort string `json:"effort"`
}

type tool struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters"`
	Strict      bool           `json:"strict"`
}

type inputMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"` // a string, or []inputPart
}

type inputPart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

type toolOutput struct {
	Type   string `json:"type"`
	CallID string `json:"call_id"`
	Output string `json:"output"`
}

// request builds one model call. The last call keeps the tool definitions but may not use them.
func (c *Chatter) request(system string, input []any, tools []kanban.ChatTool, last bool) request {
	r := request{
		Model:           c.model,
		Instructions:    system,
		Input:           input,
		MaxOutputTokens: c.maxTokens,
		// Reasoning counts towards maxTokens. "none" would be cheaper, but some models refuse it.
		Reasoning: reasoning{Effort: "low"},
		// Nothing is kept at OpenAI (Store is false), so the reasoning that belongs to a tool call
		// has to come back here, encrypted, and be sent again with the tool's result.
		Include: []string{"reasoning.encrypted_content"},
		Store:   false,
		Stream:  true,
	}
	// Pro models require at least medium effort. GPT-5.5 Pro returns a single JSON response.
	switch c.model {
	case "gpt-5.2-pro", "gpt-5.4-pro", "gpt-5.5-pro":
		r.Reasoning.Effort = "medium"
		r.Stream = c.model != "gpt-5.5-pro"
	}
	for _, t := range tools {
		schema := maps.Clone(t.InputSchema)
		if schema == nil {
			schema = map[string]any{}
		}
		schema["type"] = "object"
		// Not strict: strict mode does not allow optional properties, which the tools have.
		r.Tools = append(r.Tools, tool{Type: "function", Name: t.Name, Description: t.Description, Parameters: schema})
	}
	if last && len(tools) > 0 {
		r.ToolChoice = "none"
	}
	return r
}

// inputItems turns the conversation into input items. ok is false for a role that is neither
// user nor assistant.
func inputItems(turns []kanban.ChatTurn) (items []any, ok bool) {
	for _, m := range turns {
		switch m.Role {
		case kanban.AIRoleUser:
			items = append(items, inputMessage{Role: "user", Content: userContent(m)})
		case kanban.AIRoleAssistant:
			items = append(items, inputMessage{Role: "assistant", Content: m.Body})
		default:
			return nil, false
		}
	}
	return items, true
}

// userContent is the text alone, or the text, the note about videos and the images in order.
func userContent(m kanban.ChatTurn) any {
	var extra []inputPart
	if note, ok := aicall.VideoNote(m.Images); ok {
		extra = append(extra, inputPart{Type: "input_text", Text: note})
	}
	for _, img := range m.Images {
		// A video, or an image whose bytes were not loaded, is never sent as an image.
		if img.IsVideo() || len(img.Data) == 0 {
			continue
		}
		extra = append(extra, imagePart(img))
	}
	if len(extra) == 0 {
		return m.Body
	}
	if m.Body == "" {
		return extra
	}
	return append([]inputPart{{Type: "input_text", Text: m.Body}}, extra...)
}

// appendToolRound adds one round to the input: the model's items exactly as they came (the
// encrypted reasoning must not change), followed by the results.
func appendToolRound(input []any, items []json.RawMessage, results []aicall.ToolResult) []any {
	for _, item := range items {
		input = append(input, item)
	}
	for _, r := range results {
		input = append(input, toolOutput{Type: "function_call_output", CallID: r.ID, Output: r.Text})
	}
	return input
}
