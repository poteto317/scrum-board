package aicall

import (
	"context"

	"scrumboard/internal/kanban"
)

// ToolResult is what the model gets back for one tool call.
type ToolResult struct {
	ID, Text string
	Refused  bool // beyond kanban.MaxToolCallsPerResponse: not run
}

// StreamsCall reports whether the text of the call-th model call (from 1) goes to the person as it
// comes. The first call mostly asks for tools, and the text that comes with it is not the answer;
// it is streamed only when it cannot use tools (the last call may not).
func StreamsCall(call, maxModelCalls int, hasTools bool) bool {
	return call > 1 || call == maxModelCalls || !hasTools
}

// RunTools runs the tool calls of one response in order and returns one result per call. Calls
// beyond kanban.MaxToolCallsPerResponse are not run and get a fixed result. An error of run is
// returned as it is. Tool input and output are never logged.
func RunTools(ctx context.Context, calls []kanban.ToolCall, run kanban.ToolRunner, usage *Usage) ([]ToolResult, error) {
	results := make([]ToolResult, 0, len(calls))
	for i, call := range calls {
		if i >= kanban.MaxToolCallsPerResponse {
			tooMany := kanban.ToolResultTooManyCalls()
			usage.Sent(tooMany)
			results = append(results, ToolResult{ID: call.ID, Text: tooMany, Refused: true})
			continue
		}
		if run == nil {
			return nil, &Failure{Kind: KindInvalidOutput}
		}
		text, err := run(ctx, call)
		if err != nil {
			return nil, err
		}
		usage.Sent(text)
		results = append(results, ToolResult{ID: call.ID, Text: text})
	}
	return results, nil
}
