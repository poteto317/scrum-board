# AI の項目ツールの表 実装プラン（カード #327）

**目的:** ツール名・定義・実行先を 1 つの表にまとめ、知らない提案のツール名をエラーにする。モデルへ渡す定義と、既知の 9 ツールの動きは変えない。

**設計:** `docs/superpowers/specs/2026-12-12-card327-item-tool-table-design.md`

作業ディレクトリは `backend`。テストは `go test ./internal/kanban/ -run 'Tool|Propos|ProjectChat|ProjectAI|Recurring'`、最後に `go vet ./...` と `go test ./...`。

## タスク 1: 失敗するテスト

- [ ] `internal/kanban/ai_project_tool_table_test.go` を作り、今のコードで `go test ./internal/kanban/ -run '^(TestProposeRejectsUnknownToolName|TestEveryDefinedProjectToolRuns)$' -count=1` を実行し、前者が失敗し（定期ルールの削除の提案が 1 件できる）、後者が通ることを確かめる。

```go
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
```

`testRecurringExecutor(t)` は `ai_project_tool_recurring_test.go` にある既存の準備。

- [ ] 定義の JSON を前後で比べるための一時テスト `internal/kanban/zz_tool_defs_dump_test.go` を書く（コミットしない）。

```go
package kanban

import (
	"encoding/json"
	"os"
	"testing"
)

func TestDumpToolDefs(t *testing.T) {
	b, err := json.MarshalIndent([][]ChatTool{projectChatTools(false), projectChatTools(true)}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("TOOL_DEFS_OUT"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] 分割の前に `TOOL_DEFS_OUT=<スクラッチパッド>/before.json go test ./internal/kanban/ -run '^TestDumpToolDefs$' -count=1` を実行する。

## タスク 2: 表

- [ ] `internal/kanban/ai_project_tool_table.go` を作る。

```go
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
```

- [ ] `ai_project_tools.go`: 9 件の定義を `searchItemsSpec(crossProject bool) ChatTool` などの関数へ分ける（`Name` は書かない）。`str` は `stringProperty(desc string)`、`proposeScope` は `proposeScopeNote(crossProject bool)` にする。説明と入力スキーマの文字列は 1 文字も変えない。`projectChatTools` は次にする。

```go
func projectChatTools(crossProject bool) []ChatTool {
	tools := make([]ChatTool, 0, len(projectTools))
	for _, t := range projectTools {
		tool := t.spec(crossProject)
		tool.Name = t.name
		tools = append(tools, tool)
	}
	return tools
}
```

- [ ] `ai_project_tool_executor.go`: `Run` の `switch` を次にする。冒頭コメントの「which tool a call means」を直し、`ai_project_tool_table.go` を指す。

```go
	switch tool, ok := projectToolByName(call.Name); {
	case !ok:
		result = toolErrorResult(toolErrUnknownTool)
	case tool.draft != nil:
		result, err = e.propose(ctx, call.Name, call.Input)
	default:
		result, err = tool.run(e, ctx, call.Input, room)
	}
```

- [ ] `ai_project_tool_propose.go`: `proposalDraft` を次にする。

```go
func (e *projectToolExecutor) proposalDraft(ctx context.Context, name string, raw json.RawMessage) (ProjectAIProposalDraft, string, error) {
	tool, ok := projectToolByName(name)
	if !ok || tool.draft == nil {
		return ProjectAIProposalDraft{}, toolErrUnknownTool, nil
	}
	return tool.draft(e, ctx, raw)
}
```

- [ ] `ai_project_tools.go` の冒頭コメントを直す（名前と実行先の対応は表、定義の本文はこのファイル）。
- [ ] 同じコマンドで `after.json` に出力し、`cmp before.json after.json` が何も出さないことを確かめてから一時テストを消す。
- [ ] 編集・新規の 5 ファイル（tools、executor、propose、table、table_test）が `gofmt -l` に出ないことを確かめる。executor の既存の桁揃えは `gofmt -w` で直す。`ai_project_tool_io.go`・`ai_project_tool_recurring*.go` の既存の状態には触れない。
- [ ] `go vet ./...`、テスト。コミット: `refactor(kanban): AI の項目ツールを 1 つの表にまとめ、知らない提案のツール名をエラーにする`
