package kanban

import (
	"context"
	"strings"
	"testing"
)

func TestProposeRejectsUnknownToolName(t *testing.T) {
	_, e := testRecurringExecutor(t)
	runTool(t, e, toolListRecurringRules, `{}`)
	for _, name := range []string{"propose_nope", toolGetItem} {
		got, err := e.propose(context.Background(), name, []byte(`{"id":1}`))
		if err != nil || !strings.Contains(got, toolErrUnknownTool) {
			t.Fatalf("propose(%q) = %q, %v; want the unknown tool error", name, got, err)
		}
	}
	if len(e.Proposals()) != 0 {
		t.Fatalf("proposals=%+v; an unknown name must not add one", e.Proposals())
	}
}

func TestEveryDefinedProjectToolRuns(t *testing.T) {
	_, e := testRecurringExecutor(t)
	for _, tool := range projectChatTools(false) {
		got, err := e.Run(context.Background(), ToolCall{Name: tool.Name, Input: []byte(`{}`)})
		if err != nil || strings.Contains(got, toolErrUnknownTool) {
			t.Fatalf("Run(%q) = %q, %v", tool.Name, got, err)
		}
	}
}
