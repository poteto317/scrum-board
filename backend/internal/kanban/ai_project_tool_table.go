package kanban

import (
	"context"
	"encoding/json"
)

// The tools of the project chat, one row each: the name, what the model is told (ai_project_tools.go)
// and what runs. A tool has either run (it reads) or draft (it proposes); propose counts and keeps
// what draft accepted. The order is the order the model sees.
type projectTool struct {
	name  string
	spec  func(crossProject bool) ChatTool
	run   func(e *projectToolExecutor, ctx context.Context, raw json.RawMessage, room int) (string, error)
	draft func(e *projectToolExecutor, ctx context.Context, raw json.RawMessage) (ProjectAIProposalDraft, string, error)
}

var projectTools = []projectTool{
	{name: toolSearchItems, spec: searchItemsSpec, run: func(e *projectToolExecutor, ctx context.Context, raw json.RawMessage, room int) (string, error) {
		return e.searchItems(ctx, raw, min(maxSearchItemsResultChars, room))
	}},
	{name: toolGetItem, spec: getItemSpec, run: func(e *projectToolExecutor, ctx context.Context, raw json.RawMessage, room int) (string, error) {
		return e.getItem(ctx, raw, min(maxGetItemResultChars, room))
	}},
	{name: toolProposeStatusChange, spec: proposeStatusChangeSpec, draft: (*projectToolExecutor).statusChangeProposal},
	{name: toolProposeDescriptionEdit, spec: proposeDescriptionEditSpec, draft: (*projectToolExecutor).descriptionEditProposal},
	{name: toolProposeItemCreate, spec: proposeItemCreateSpec, draft: withoutContext((*projectToolExecutor).itemCreateProposal)},
	{name: toolProposeColumnCreate, spec: proposeColumnCreateSpec, draft: withoutContext((*projectToolExecutor).columnCreateProposal)},
	{name: toolListRecurringRules, spec: listRecurringRulesSpec, run: func(e *projectToolExecutor, ctx context.Context, _ json.RawMessage, _ int) (string, error) {
		return e.listRecurringRules(ctx)
	}},
	{name: toolProposeRecurringCreate, spec: proposeRecurringCreateSpec, draft: withoutContext((*projectToolExecutor).recurringCreateProposal)},
	{name: toolProposeRecurringSetEn, spec: proposeRecurringSetEnabledSpec, draft: withoutContext((*projectToolExecutor).recurringSetEnabledProposal)},
	{name: toolProposeRecurringDelete, spec: proposeRecurringDeleteSpec, draft: withoutContext((*projectToolExecutor).recurringDeleteProposal)},
}

// withoutContext adapts a proposal check that loads nothing.
func withoutContext(f func(*projectToolExecutor, json.RawMessage) (ProjectAIProposalDraft, string, error)) func(*projectToolExecutor, context.Context, json.RawMessage) (ProjectAIProposalDraft, string, error) {
	return func(e *projectToolExecutor, _ context.Context, raw json.RawMessage) (ProjectAIProposalDraft, string, error) {
		return f(e, raw)
	}
}

func projectToolByName(name string) (projectTool, bool) {
	for _, t := range projectTools {
		if t.name == name {
			return t, true
		}
	}
	return projectTool{}, false
}
