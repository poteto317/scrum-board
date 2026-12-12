package kanban

import (
	"context"
	"slices"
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

// Only the two proposals about an existing item tell the model that a cross-project chat still
// proposes for the URL project.
func TestProjectChatToolsNoteTheProposalScope(t *testing.T) {
	note := proposeScopeNote(true)
	for _, cross := range []bool{false, true} {
		for _, tool := range projectChatTools(cross) {
			want := cross && (tool.Name == toolProposeStatusChange || tool.Name == toolProposeDescriptionEdit)
			if got := strings.Contains(tool.Description, note); got != want {
				t.Fatalf("cross=%v %s: scope note=%v, want %v", cross, tool.Name, got, want)
			}
		}
	}
}

// The required inputs tell the schemas apart, so a row that takes another tool's definition fails.
func TestProjectToolNamesKeepTheirSchemas(t *testing.T) {
	want := map[string][]string{
		toolProposeStatusChange:    {"number", "status"},
		toolProposeDescriptionEdit: {"number", "description"},
		toolProposeRecurringCreate: {"name", "title", "cron"},
		toolProposeRecurringSetEn:  {"id", "enabled"},
		toolProposeRecurringDelete: {"id"},
	}
	for _, tool := range projectChatTools(false) {
		required, ok := want[tool.Name]
		if !ok {
			continue
		}
		if got, _ := tool.InputSchema["required"].([]string); !slices.Equal(got, required) {
			t.Errorf("%s: required=%v, want %v", tool.Name, got, required)
		}
		delete(want, tool.Name)
	}
	if len(want) != 0 {
		t.Errorf("not defined: %v", want)
	}
}

// Run would silently ignore the run of a row that also has a draft.
func TestEveryProjectToolEitherRunsOrDrafts(t *testing.T) {
	for _, row := range projectTools {
		if (row.run == nil) == (row.draft == nil) {
			t.Errorf("%s: want exactly one of run and draft", row.name)
		}
	}
}
