package aichat

import (
	"context"
	"encoding/base64"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"scrumboard/internal/aicall"
	"scrumboard/internal/kanban"
)

// toolParams turns the kanban tool definitions into SDK tools. Schema keys other than
// type / properties / required are passed through as they are.
func toolParams(tools []kanban.ChatTool) []anthropic.ToolUnionParam {
	out := make([]anthropic.ToolUnionParam, 0, len(tools))
	for _, t := range tools {
		schema := anthropic.ToolInputSchemaParam{}
		for key, value := range t.InputSchema {
			switch key {
			case "type":
				// Always "object": the SDK writes it.
			case "properties":
				schema.Properties = value
			case "required":
				schema.Required = stringList(value)
			default:
				if schema.ExtraFields == nil {
					schema.ExtraFields = map[string]any{}
				}
				schema.ExtraFields[key] = value
			}
		}
		tool := anthropic.ToolParam{Name: t.Name, InputSchema: schema}
		if t.Description != "" {
			tool.Description = anthropic.String(t.Description)
		}
		out = append(out, anthropic.ToolUnionParam{OfTool: &tool})
	}
	return out
}

func stringList(v any) []string {
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// addUsage adds what one call used. Anthropic reports cache creation/read separately from
// input_tokens (exclusive).
func addUsage(total *aicall.Usage, usage anthropic.Usage) {
	total.In += usage.InputTokens + usage.CacheCreationInputTokens + usage.CacheReadInputTokens
	total.Out += usage.OutputTokens
}

// ChatWithTools asks Claude to answer, running the tools it asks for in between.
//
// The model is called at most maxModelCalls times. The last call keeps the tool definitions
// (the conversation contains tool blocks, which the API only accepts with them) but sets
// tool_choice to none, so it has to answer in text. Token counts are the totals over all
// calls. Every model failure becomes an *aicall.Failure without upstream text; an error from run is
// returned as it is (it is the caller's own error, not upstream text).
// ChatWithTools is the non-streaming entry point.
func (c *Chatter) ChatWithTools(ctx context.Context, system string, messages []kanban.ChatTurn, tools []kanban.ChatTool, run kanban.ToolRunner, maxModelCalls int) (string, int64, int64, error) {
	return c.chatWithTools(ctx, system, messages, tools, run, maxModelCalls, nil)
}

// ChatWithToolsStreaming forwards each answer text fragment to delta.
func (c *Chatter) ChatWithToolsStreaming(ctx context.Context, system string, messages []kanban.ChatTurn, tools []kanban.ChatTool, run kanban.ToolRunner, maxModelCalls int, delta kanban.ProjectChatDeltaFn) (string, int64, int64, error) {
	return c.chatWithTools(ctx, system, messages, tools, run, maxModelCalls, delta)
}

func (c *Chatter) chatWithTools(ctx context.Context, system string, messages []kanban.ChatTurn, tools []kanban.ChatTool, run kanban.ToolRunner, maxModelCalls int, delta kanban.ProjectChatDeltaFn) (string, int64, int64, error) {
	if len(messages) == 0 || maxModelCalls < 1 || (len(tools) > 0 && run == nil) {
		return "", 0, 0, &aicall.Failure{Kind: aicall.KindInvalidRequest}
	}
	params, ok := turnParams(messages, 2*maxModelCalls)
	if !ok {
		return "", 0, 0, &aicall.Failure{Kind: aicall.KindInvalidRequest}
	}
	var total aicall.Usage
	total.SentTurns(system, messages)
	toolDefs := toolParams(tools)
	for call := 1; call <= maxModelCalls; call++ {
		last := call == maxModelCalls
		request := c.toolLoopRequest(system, params, toolDefs, last)
		var callDelta kanban.ProjectChatDeltaFn
		if aicall.StreamsCall(call, maxModelCalls, len(tools) > 0) {
			callDelta = delta
		}
		message, err := c.messageCall(ctx, request, callDelta)
		if err != nil {
			total.EstimateFailedCall()
			return "", total.In, total.Out, err
		}
		if message == nil {
			total.EstimateFailedCall()
			return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindInvalidOutput}
		}
		addUsage(&total, message.Usage)
		switch message.StopReason {
		case anthropic.StopReasonEndTurn:
			text := strings.TrimSpace(messageText(message))
			if text == "" {
				return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindInvalidOutput}
			}
			return text, total.In, total.Out, nil
		case anthropic.StopReasonToolUse:
			if last {
				// The last call was told not to use tools.
				return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindInvalidOutput}
			}
			results, err := runToolCalls(ctx, message, run, &total)
			if err != nil {
				return "", total.In, total.Out, err
			}
			if len(results) == 0 {
				return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindInvalidOutput}
			}
			// The text that came with the tool request is not an answer; the whole turn is
			// sent back unchanged, as the API requires, followed by the results.
			params = append(params, message.ToParam(), anthropic.NewUserMessage(results...))
		case anthropic.StopReasonRefusal:
			return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindRefusal}
		case anthropic.StopReasonMaxTokens:
			return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindTruncated}
		default:
			return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindInvalidOutput}
		}
	}
	return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindInvalidOutput}
}

// messageCall runs one model request, streaming text fragments when delta is set.
func (c *Chatter) messageCall(ctx context.Context, request anthropic.MessageNewParams, delta kanban.ProjectChatDeltaFn) (*anthropic.Message, error) {
	if delta == nil {
		message, err := c.client.Messages.New(ctx, request)
		if err != nil {
			return nil, classify(err)
		}
		return message, nil
	}
	stream := c.client.Messages.NewStreaming(ctx, request)
	defer stream.Close()
	var acc anthropic.Message
	for stream.Next() {
		event := stream.Current()
		if err := acc.Accumulate(event); err != nil {
			return nil, &aicall.Failure{Kind: aicall.KindInvalidOutput}
		}
		if event.Type == "content_block_delta" {
			block := event.AsContentBlockDelta()
			if td := block.Delta.AsTextDelta(); td.Text != "" {
				if err := delta(td.Text); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := stream.Err(); err != nil {
		return nil, classify(err)
	}
	return &acc, nil
}

// turnParams turns the stored conversation into SDK messages, with room for extra more.
// ok is false for a role that is neither user nor assistant.
// User turns: text block first (when body non-empty), then image blocks in order.
func turnParams(messages []kanban.ChatTurn, extra int) (params []anthropic.MessageParam, ok bool) {
	params = make([]anthropic.MessageParam, 0, len(messages)+extra)
	for _, m := range messages {
		switch m.Role {
		case kanban.AIRoleUser:
			blocks := userContentBlocks(m)
			params = append(params, anthropic.NewUserMessage(blocks...))
		case kanban.AIRoleAssistant:
			params = append(params, anthropic.NewAssistantMessage(anthropic.NewTextBlock(m.Body)))
		default:
			return nil, false
		}
	}
	return params, true
}

func userContentBlocks(m kanban.ChatTurn) []anthropic.ContentBlockParamUnion {
	blocks := make([]anthropic.ContentBlockParamUnion, 0, 2+len(m.Images))
	if m.Body != "" {
		blocks = append(blocks, anthropic.NewTextBlock(m.Body))
	}
	// A video is not given to the model: it only learns that one was attached.
	if note, ok := videoNoteBlock(m.Images); ok {
		blocks = append(blocks, note)
	}
	for _, img := range m.Images {
		// A video, or an image whose bytes were not loaded, is never sent as an image block.
		if img.IsVideo() || len(img.Data) == 0 {
			continue
		}
		blocks = append(blocks, anthropic.NewImageBlockBase64(
			img.MediaType,
			base64.StdEncoding.EncodeToString(img.Data),
		))
	}
	if len(blocks) == 0 {
		blocks = append(blocks, anthropic.NewTextBlock(m.Body))
	}
	return blocks
}

// videoNoteBlock is aicall.VideoNote as a content block.
func videoNoteBlock(images []kanban.ChatImage) (anthropic.ContentBlockParamUnion, bool) {
	note, ok := aicall.VideoNote(images)
	if !ok {
		return anthropic.ContentBlockParamUnion{}, false
	}
	return anthropic.NewTextBlock(note), true
}

// toolLoopRequest is the request of one model call of the loop. The last call keeps the tool
// definitions but may not use them (tool_choice none).
// applyPromptCacheBreakpoints mutates params and toolDefs in place (clears then sets
// ephemeral breakpoints); callers reuse the same slices across loop turns.
func (c *Chatter) toolLoopRequest(system string, params []anthropic.MessageParam, toolDefs []anthropic.ToolUnionParam, last bool) anthropic.MessageNewParams {
	request := anthropic.MessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: c.maxTokens,
		System:    []anthropic.TextBlockParam{{Text: system}},
		Messages:  params,
		Tools:     toolDefs,
	}
	if last && len(toolDefs) > 0 {
		none := anthropic.NewToolChoiceNoneParam()
		request.ToolChoice = anthropic.ToolChoiceUnionParam{OfNone: &none}
	}
	applyPromptCacheBreakpoints(&request)
	return request
}

// applyPromptCacheBreakpoints sets ephemeral cache_control on the stable prefix ends:
// last system text block, last tool definition, and the last text content block in the
// last message (skipped when that message has no text, e.g. tool_result only).
// Clears any previous message-side cache_control first so shared params from earlier
// loop turns do not keep stale breakpoints.
func applyPromptCacheBreakpoints(req *anthropic.MessageNewParams) {
	ephemeral := anthropic.NewCacheControlEphemeralParam()
	if n := len(req.System); n > 0 {
		req.System[n-1].CacheControl = ephemeral
	}
	for i := range req.Tools {
		if tool := req.Tools[i].OfTool; tool != nil {
			tool.CacheControl = anthropic.CacheControlEphemeralParam{}
		}
	}
	for i := len(req.Tools) - 1; i >= 0; i-- {
		if tool := req.Tools[i].OfTool; tool != nil {
			tool.CacheControl = ephemeral
			break
		}
	}
	for i := range req.Messages {
		clearTextCacheControl(messageContentBlocks(&req.Messages[i]))
	}
	if len(req.Messages) == 0 {
		return
	}
	content := messageContentBlocks(&req.Messages[len(req.Messages)-1])
	for i := len(content) - 1; i >= 0; i-- {
		if text := content[i].OfText; text != nil {
			text.CacheControl = ephemeral
			return
		}
	}
}

func clearTextCacheControl(content []anthropic.ContentBlockParamUnion) {
	for i := range content {
		if text := content[i].OfText; text != nil {
			text.CacheControl = anthropic.CacheControlEphemeralParam{}
		}
	}
}

func messageContentBlocks(m *anthropic.MessageParam) []anthropic.ContentBlockParamUnion {
	switch {
	case m.OfUser != nil:
		return m.OfUser.Content
	case m.OfAssistant != nil:
		return m.OfAssistant.Content
	default:
		return nil
	}
}

// messageText joins the text blocks of a response (other blocks, such as tool requests, are skipped).
func messageText(message *anthropic.Message) string {
	var text strings.Builder
	for _, block := range message.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return text.String()
}

// runToolCalls runs the tool calls of one response and returns one tool_result per call.
func runToolCalls(ctx context.Context, message *anthropic.Message, run kanban.ToolRunner, total *aicall.Usage) ([]anthropic.ContentBlockParamUnion, error) {
	var calls []kanban.ToolCall
	for _, block := range message.Content {
		if block.Type == "tool_use" {
			calls = append(calls, kanban.ToolCall{ID: block.ID, Name: block.Name, Input: block.Input})
		}
	}
	results, err := aicall.RunTools(ctx, calls, run, total)
	if err != nil {
		return nil, err
	}
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(results))
	for _, r := range results {
		blocks = append(blocks, anthropic.NewToolResultBlock(r.ID, r.Text, r.Refused))
	}
	return blocks, nil
}
