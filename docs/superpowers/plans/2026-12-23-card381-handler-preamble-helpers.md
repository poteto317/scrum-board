# ハンドラの前処理の共通化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** パスの ID の解釈と、ログイン必須・管理者必須の確認の手書きを、`pathID`、`requireUser`、`requireAdmin` の呼び出しに置き換える（振る舞いは変えない）。

**Architecture:** `http_transport.go` の `pathPositiveInt64` を `pathID(w, r, name, message)` に置き換え、`auth_middleware.go` に `requireUser` を足す。置き換える前に、ルーターを通さずハンドラを直接呼ぶテストで今のステータス、本文、確認の順を固定し、置き換えの後も同じテストを変えずに通す。

**Tech Stack:** Go 1.26、`net/http`、`net/http/httptest`。

設計書: `docs/superpowers/specs/2026-12-23-card381-handler-preamble-helpers-design.md`

## Global Constraints

- HTTP のステータス、本文 `{"message": ...}`、文言、`Content-Type` は変えない。ID の文言は箇所ごとに引数で渡す。
- 確認の順序は変えない。ヘルパーの呼び出しは、今の手書きがある行にそのまま置く。
- 読むパスの名前（`id` / `number` / `cid` / `pid` / `iid` / `projectId`）と、既存の関数名は変えない。
- `handler.go` の `setColumnProjects`、`api_keys_handler.go` の `revokeMyAPIKey`、`todo_count.go`、`item_acl_handler.go` の `requireView` / `replyIfCannotEdit` / `requireEditOnRelatedPeerDiff`、`requireCookieUser`、`withSessionAuth`、既存のテストは変えない。
- 本番の新しいファイルは作らない。
- コミット・push・stash はしない。
- 整形は、触っていない行を直さない（`internal/kanban` には元から `gofmt` の差があるファイルが多い）。
- 気をつける知見: L-296、L-7721、L-309、L-7600、L-7991。

## File Structure

すべて `backend/internal/kanban`。

- Create: `handler_preamble_test.go`（置き換えの前後で通すテスト）
- Modify: `http_transport.go`（`pathID`）、`auth_middleware.go`（`requireUser`）、下の Task 2 の各ハンドラのファイル

---

### Task 1: 今の振る舞いを固定するテストを、置き換える前のコードに足す

**Files:**
- Create: `backend/internal/kanban/handler_preamble_test.go`

**Interfaces:**
- Consumes: 今あるハンドラのメソッドと ID の関数、テストの `fresh()`、`withUser`。
- Produces: `TestHandlerLoginRequired`、`TestHandlerAdminRequired`、`TestPathIDFunctions`、`TestHandlerInlinePathIDs`。`pathID`、`requireUser`、`pathPositiveInt64` は直接呼ばないので、置き換えの前後の両方でコンパイルできる。

- [ ] **Step 1: テストを書く。**

```go
package kanban

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The tests in this file call the handler methods without the router: withSessionAuth answers the
// same 401 first, so a request through NewHandler never reaches the check in the handler.

const (
	preambleLoginRequired = "ログインが必要です。"
	preambleForbidden     = "権限がありません。"
)

var preambleAdmin = User{ID: 1, LoginName: "admin", DisplayName: "admin", Role: RoleAdmin}

// preambleRequest has path values that are not ids, so a check that moves behind the parsing
// answers 400 instead. A nil user is a request without a login.
func preambleRequest(user *User, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for _, name := range []string{"id", "number", "cid", "pid", "iid", "projectId"} {
		r.SetPathValue(name, "x")
	}
	if user != nil {
		r = r.WithContext(withUser(r.Context(), *user))
	}
	return r
}

func assertPreambleReply(t *testing.T, w *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	body := strings.TrimSuffix(w.Body.String(), "\n")
	if want := `{"message":"` + message + `"}`; w.Code != status || body != want {
		t.Fatalf("reply = %d %s, want %d %s", w.Code, body, status, want)
	}
	if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
}

// projectCheckNotExpected fails a request that reaches the project check.
func projectCheckNotExpected(w http.ResponseWriter, _ *http.Request) (int64, bool) {
	w.WriteHeader(http.StatusTeapot)
	return 0, false
}

func TestHandlerLoginRequired(t *testing.T) {
	// No repository: these answer before they read anything.
	h := handler{}
	coverage := coverageHandler{requireProjectID: projectCheckNotExpected}
	codeLines := codeLineHandler{requireProjectID: projectCheckNotExpected}
	public := fresh()
	public.projects[0].RoadmapView = RoadmapViewPublic

	cases := []struct {
		name string
		call func(http.ResponseWriter, *http.Request)
	}{
		{"getAIUsage", h.getAIUsage},
		{"getAICredits", h.getAICredits},
		{"projectChatScope", func(w http.ResponseWriter, r *http.Request) { h.projectChatScope(w, r) }},
		{"updateProjectAIProposal", h.updateProjectAIProposal},
		{"getProjectAIChatImageContent", h.getProjectAIChatImageContent},
		{"me", h.me},
		{"listCodeLineRecords", codeLines.listCodeLineRecords},
		{"createCodeLineRecord", codeLines.createCodeLineRecord},
		{"deleteCodeLineRecord", codeLines.deleteCodeLineRecord},
		{"listCoverageRecords", coverage.listCoverageRecords},
		{"getCoverageRecord", coverage.getCoverageRecord},
		{"createCoverageRecord", coverage.createCoverageRecord},
		{"deleteCoverageRecord", coverage.deleteCoverageRecord},
		{"listPerfRecords", h.listPerfRecords},
		{"getPerfRecord", h.getPerfRecord},
		{"createPerfRecord", h.createPerfRecord},
		{"deletePerfRecord", h.deletePerfRecord},
		{"getWeeklyReport", h.getWeeklyReport},
		{"putWeeklyReport", h.putWeeklyReport},
		{"listWeeklyReportSuggestions", h.listWeeklyReportSuggestions},
		{"batchPRTitles", h.batchPRTitles},
		{"batchLinkPreviews", h.batchLinkPreviews},
		{"searchItems", h.searchItems},
		{"listUsers", h.listUsers},
		{"requireCommentModifyACL", func(w http.ResponseWriter, r *http.Request) {
			h.requireCommentModifyACL(w, r, Item{ID: 1}, 1)
		}},
		{"allowRoadmapView", func(w http.ResponseWriter, r *http.Request) {
			h.allowRoadmapView(w, r, Project{RoadmapView: RoadmapViewMembers})
		}},
		{"requireRoadmapEdit", func(w http.ResponseWriter, r *http.Request) {
			handler{repo: public}.requireRoadmapEdit(w, r, 1)
		}},
		{"requireManage", func(w http.ResponseWriter, r *http.Request) {
			handler{repo: fresh()}.requireManage(w, r, Item{ID: 1})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c.call(w, preambleRequest(nil, "{"))
			assertPreambleReply(t, w, 401, preambleLoginRequired)
		})
	}
}

func TestHandlerAdminRequired(t *testing.T) {
	h := handler{}
	member := User{ID: 2, LoginName: "member", DisplayName: "member", Role: RoleMember}
	cases := []struct {
		name        string
		call        func(http.ResponseWriter, *http.Request)
		body        string
		contentType string
	}{
		{"createUser", h.createUser, "{", "application/json"},
		{"patchUser", h.patchUser, "{", "application/json"},
		{"putAICredits", h.putAICredits, "{", "text/plain"},
		{"updateBoardSettings", h.updateBoardSettings, `{"passwordMaxAgeDays":-1}`, "application/json"},
	}
	for _, c := range cases {
		for _, who := range []struct {
			name    string
			user    *User
			status  int
			message string
		}{
			{"anonymous", nil, 401, preambleLoginRequired},
			{"member", &member, 403, preambleForbidden},
		} {
			t.Run(c.name+"/"+who.name, func(t *testing.T) {
				r := preambleRequest(who.user, c.body)
				r.Header.Set("Content-Type", c.contentType)
				w := httptest.NewRecorder()
				c.call(w, r)
				assertPreambleReply(t, w, who.status, who.message)
			})
		}
	}
	t.Run("updateBoardSettings/no admin check without passwordMaxAgeDays", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.updateBoardSettings(w, preambleRequest(&member, `{"cardLayout":"x"}`))
		assertPreambleReply(t, w, 400, "cardLayout は pack または free を指定してください。")
	})
}

func TestPathIDFunctions(t *testing.T) {
	cases := []struct {
		name    string
		parse   func(http.ResponseWriter, *http.Request) (int64, bool)
		path    string
		message string
	}{
		{"id", id, "id", "アイテムIDが不正です。"},
		{"taskNumber", taskNumber, "number", "タスク番号が不正です。"},
		{"projectAIConversationPathID", projectAIConversationPathID, "cid", "会話IDが不正です。"},
		{"attachmentPathID", attachmentPathID, "id", "添付IDが不正です。"},
		{"commandTemplateID", commandTemplateID, "id", "テンプレートIDが不正です。"},
		{"commentPathID", commentPathID, "id", "コメントIDが不正です。"},
		{"coveragePathID", coveragePathID, "id", "カバレッジ記録IDが不正です。"},
		{"itemTemplatePathID", itemTemplatePathID, "id", "テンプレートIDが不正です。"},
		{"labelPathID", labelPathID, "id", "ラベルIDが不正です。"},
		{"perfPathID", perfPathID, "id", "計測記録IDが不正です。"},
		{"projectPathID", projectPathID, "id", "プロジェクトIDが不正です。"},
		{"recurringPathID", recurringPathID, "id", "繰り返しルールIDが不正です。"},
		{"sprintPathID", sprintPathID, "id", "スプリントIDが不正です。"},
		{"sprintWeeklyRulePathID", sprintWeeklyRulePathID, "id", "週次ルールIDが不正です。"},
	}
	// parse calls the function with value in the path name it is expected to read, and no other.
	parse := func(f func(http.ResponseWriter, *http.Request) (int64, bool), path, value string) (*httptest.ResponseRecorder, int64, bool) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue(path, value)
		w := httptest.NewRecorder()
		n, ok := f(w, r)
		return w, n, ok
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if w, n, ok := parse(c.parse, c.path, "5"); !ok || n != 5 || w.Body.Len() != 0 {
				t.Fatalf("5: (%d, %v) %s", n, ok, w.Body)
			}
			for _, value := range []string{"", "x", "0", "-1", "9223372036854775808"} {
				w, n, ok := parse(c.parse, c.path, value)
				if ok || n != 0 {
					t.Fatalf("%q: (%d, %v), want (0, false)", value, n, ok)
				}
				assertPreambleReply(t, w, 400, c.message)
			}
		})
	}
}

// The path ids that have no function of their own.
func TestHandlerInlinePathIDs(t *testing.T) {
	codeLines := codeLineHandler{requireProjectID: projectCheckNotExpected}
	// The project chat's routes read the project from {id} before their own path value.
	inProject := func(r *http.Request) { r.SetPathValue("id", "1") }
	cases := []struct {
		name    string
		call    func(http.ResponseWriter, *http.Request)
		user    *User
		setup   func(*http.Request)
		message string
	}{
		{"deleteCodeLineRecord", codeLines.deleteCodeLineRecord, &preambleAdmin, nil, "コード行数の記録IDが不正です。"},
		{"updateProjectAIProposal", handler{repo: fresh()}.updateProjectAIProposal, &preambleAdmin, inProject, "提案IDが不正です。"},
		{"getProjectAIChatImageContent", handler{repo: fresh()}.getProjectAIChatImageContent, &preambleAdmin, inProject, "IDが不正です。"},
		// No cookie: the id is read before the login check.
		{"createProjectAPIKey", handler{}.createProjectAPIKey, nil, nil, "プロジェクトIDが不正です。"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := preambleRequest(c.user, "{")
			if c.setup != nil {
				c.setup(r)
			}
			w := httptest.NewRecorder()
			c.call(w, r)
			assertPreambleReply(t, w, 400, c.message)
		})
	}
}
```

- [ ] **Step 2: 置き換える前のコードで通ることを確かめる。** 出力はファイルに取ってから数える。

```sh
cd /Users/mash/Desktop/scrum-board/backend
LOG=/private/tmp/claude-501/s/584194714422/scratchpad/card381-task1.log
go test -count=1 -run 'TestHandlerLoginRequired|TestHandlerAdminRequired|TestPathIDFunctions|TestHandlerInlinePathIDs' -v ./internal/kanban/ > "$LOG" 2>&1; echo exit=$?
grep -c -- '    --- PASS' "$LOG"
grep -E 'FAIL|_test.go:' "$LOG"
```

期待: `exit=0`、`55`（ログイン必須 28、管理者必須 9、ID の関数 14、インライン 4）、最後の `grep` は何も出さない。通らない場合は、テストが今の振る舞いと食い違っているので、実装ではなくテストを直す。

### Task 2: ヘルパーを足して置き換える

**Files:**
- Modify: `backend/internal/kanban/` の下の各 Step に挙げるファイル

**Interfaces:**
- Produces: `func pathID(w http.ResponseWriter, r *http.Request, name, message string) (int64, bool)`、`func requireUser(w http.ResponseWriter, r *http.Request) (User, bool)`

コード例は、置き換える範囲だけを示す。範囲の外は変えない。`handler_preamble_test.go` は Task 1 から変えない。途中の Step ではコンパイルできないことがある（import は Step 6 で直す）。

- [ ] **Step 1: `pathID`。** `http_transport.go` の `pathPositiveInt64` の関数全体を次に置き換える。

```go
// pathID reads the path value name as a positive id. It answers 400 with message itself.
func pathID(w http.ResponseWriter, r *http.Request, name, message string) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || n <= 0 {
		invalid(w, message)
		return 0, false
	}
	return n, true
}
```

- [ ] **Step 2: ID の関数 14 個。** 各関数の本体（波かっこの内側の全部）を、次の 1 行にする。関数の宣言の行とコメントは変えない。

| ファイル | 関数 | 本体 |
| --- | --- | --- |
| `http_transport.go` | `id` | `return pathID(w, r, "id", "アイテムIDが不正です。")` |
| `http_transport.go` | `taskNumber` | `return pathID(w, r, "number", "タスク番号が不正です。")` |
| `ai_project_conversation_handler.go` | `projectAIConversationPathID` | `return pathID(w, r, "cid", msgProjectAIConversationInvalidID)` |
| `attachment_handler.go` | `attachmentPathID` | `return pathID(w, r, "id", "添付IDが不正です。")` |
| `command_template_handler.go` | `commandTemplateID` | `return pathID(w, r, "id", "テンプレートIDが不正です。")` |
| `comment_handler.go` | `commentPathID` | `return pathID(w, r, "id", "コメントIDが不正です。")` |
| `coverage_handler.go` | `coveragePathID` | `return pathID(w, r, "id", "カバレッジ記録IDが不正です。")` |
| `item_template_handler.go` | `itemTemplatePathID` | `return pathID(w, r, "id", "テンプレートIDが不正です。")` |
| `label_handler.go` | `labelPathID` | `return pathID(w, r, "id", "ラベルIDが不正です。")` |
| `perf_handler.go` | `perfPathID` | `return pathID(w, r, "id", "計測記録IDが不正です。")` |
| `project_handler.go` | `projectPathID` | `return pathID(w, r, "id", "プロジェクトIDが不正です。")` |
| `recurring_handler.go` | `recurringPathID` | `return pathID(w, r, "id", "繰り返しルールIDが不正です。")` |
| `sprint_handler.go` | `sprintPathID` | `return pathID(w, r, "id", "スプリントIDが不正です。")` |
| `sprint_weekly_handler.go` | `sprintWeeklyRulePathID` | `return pathID(w, r, "id", "週次ルールIDが不正です。")` |

- [ ] **Step 3: ID の呼び出し 4 か所。**

`ai_project_chat_image_handler.go`（`getProjectAIChatImageContent`）は、`pathPositiveInt64(w, r, "iid")` の呼び出しの式だけを次にする。

```go
pathID(w, r, "iid", "IDが不正です。")
```

残りの 3 か所は、`strconv.ParseInt` の行から、その直後の `if` ブロックの閉じかっこまでを置き換える。

`code_lines_handler.go`（`deleteCodeLineRecord`）:

```go
	id, ok := pathID(w, r, "id", "コード行数の記録IDが不正です。")
	if !ok {
		return
	}
```

`ai_project_proposal_handler.go`（`updateProjectAIProposal`）:

```go
	proposalID, ok := pathID(w, r, "pid", msgProjectAIProposalInvalidID)
	if !ok {
		return
	}
```

`api_keys_handler.go`（`createProjectAPIKey`）:

```go
	projectID, ok := pathID(w, r, "projectId", "プロジェクトIDが不正です。")
	if !ok {
		return
	}
```

- [ ] **Step 4: `requireUser`。** `auth_middleware.go` の `func requireAdmin` の直前に次を足す。

```go
// requireUser returns the logged in user. It answers 401 itself.
func requireUser(w http.ResponseWriter, r *http.Request) (User, bool) {
	user, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return User{}, false
	}
	return user, true
}
```

`requireAdmin` の中の、`actor, ok := CurrentUser(r.Context())` から 401 の `if` ブロックの閉じかっこまでを次にする。

```go
	actor, ok := requireUser(w, r)
	if !ok {
		return User{}, false
	}
```

次に、下の 28 か所で、`CurrentUser(r.Context())` の行から 401 を返す `if` ブロックの閉じかっこまでを置き換える。

利用者を使わない箇所（今の書き方が `if _, ok := ...` でも、`_, ok := ...` と `if !ok` の 2 文でも、同じ形にする）:

```go
	if _, ok := requireUser(w, r); !ok {
		return
	}
```

| ファイル | 関数 |
| --- | --- |
| `ai_chat_handler.go` | `getAIUsage` |
| `ai_credits_handler.go` | `getAICredits` |
| `code_lines_handler.go` | `listCodeLineRecords`、`deleteCodeLineRecord` |
| `coverage_handler.go` | `listCoverageRecords`、`getCoverageRecord`、`deleteCoverageRecord` |
| `link_preview_handler.go` | `batchLinkPreviews` |
| `perf_handler.go` | `listPerfRecords`、`getPerfRecord`、`deletePerfRecord` |
| `users_handler.go` | `listUsers` |

`roadmap_access.go`（`allowRoadmapView`）も利用者を使わないが、戻り値がある。

```go
	if _, ok := requireUser(w, r); !ok {
		return false
	}
```

利用者を使う箇所は、左辺の変数名を今のままにする。

```go
	actor, ok := requireUser(w, r)
	if !ok {
		return
	}
```

上の形（`actor`）: `code_lines_handler.go` の `createCodeLineRecord`、`coverage_handler.go` の `createCoverageRecord`、`perf_handler.go` の `createPerfRecord`、`weekly_report_handler.go` の `getWeeklyReport`、`putWeeklyReport`、`listWeeklyReportSuggestions`。

```go
	user, ok := requireUser(w, r)
	if !ok {
		return
	}
```

上の形（`user`）: `auth_handler.go` の `me`、`comment_handler.go` の `createComment`、`handler.go` の `batchPRTitles`、`item_search.go` の `searchItems`。

残りは戻り値か変数名が違う。

`ai_project_chat_handler.go`（`projectChatScope`）:

```go
	user, ok := requireUser(w, r)
	if !ok {
		return User{}, Project{}, false
	}
```

`attachment_from_ai_chat.go`（`createAttachmentsFromAIChatImages`）:

```go
	u, uok := requireUser(w, r)
	if !uok {
		return
	}
```

`comment_handler.go`（`requireCommentModifyACL`）:

```go
	user, ok := requireUser(w, r)
	if !ok {
		return User{}, false
	}
```

`item_acl_handler.go`（`requireManage`）。後ろの `&user` は変えない。

```go
	user, ok := requireUser(w, r)
	if !ok {
		return nil, false
	}
```

`roadmap_access.go`（`requireRoadmapEdit`）:

```go
	user, ok := requireUser(w, r)
	if !ok {
		return false
	}
```

- [ ] **Step 5: `requireAdmin` に置き換える 4 か所。** `users_handler.go` の `createUser` と `patchUser`、`ai_credits_handler.go` の `putAICredits` は、`actor, ok := CurrentUser(r.Context())` から 403 の `if` ブロックの閉じかっこまでを次にする。

```go
	actor, ok := requireAdmin(w, r)
	if !ok {
		return
	}
```

`handler.go` の `updateBoardSettings` は、`if in.PasswordMaxAgeDays != nil {` の中の同じ範囲（`CurrentUser` の行から 403 の `if` ブロックの閉じかっこまで）を次にする。外側の `if` と、後ろの値の確認は変えない。

```go
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
```

- [ ] **Step 6: 使わなくなった import を消す。** 次の 12 ファイルから `"strconv"` の行を消す。

`item_template_handler.go`、`project_handler.go`、`perf_handler.go`、`sprint_weekly_handler.go`、`coverage_handler.go`、`command_template_handler.go`、`label_handler.go`、`ai_project_proposal_handler.go`、`code_lines_handler.go`、`ai_project_conversation_handler.go`、`recurring_handler.go`、`sprint_handler.go`

`api_keys_handler.go`（`revokeMyAPIKey`）、`attachment_handler.go`、`comment_handler.go`、`http_transport.go`、`handler.go`、`ai_project_chat_image_handler.go` は `strconv` を使い続けるので消さない。

- [ ] **Step 7: ビルドとテストを確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend && go build ./... && go vet ./... && go test -count=1 -run 'TestHandlerLoginRequired|TestHandlerAdminRequired|TestPathIDFunctions|TestHandlerInlinePathIDs' ./internal/kanban/
```

期待: `ok`。

```sh
cd /Users/mash/Desktop/scrum-board/backend && gofmt -l internal/kanban/handler_preamble_test.go
```

期待: 何も出ない。

- [ ] **Step 8: 手書きが残っていないことを確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend/internal/kanban && grep -nE 'CurrentUser\(|ParseInt\(r\.PathValue|pathPositiveInt64' $(ls *.go | grep -v _test)
```

期待: 次の行だけが出る。

- `CurrentUser(`: `auth_middleware.go`（定義と `requireUser`）、`item_acl_handler.go`（`requestUserPtr` と `requireView`）、`ai_rate_limit.go`、`refined_handler.go`、`handler.go`（`createItem`）。
- `ParseInt(r.PathValue`: `http_transport.go`（`pathID`）、`api_keys_handler.go`（`revokeMyAPIKey`）、`handler.go`（`setColumnProjects`）。
- `pathPositiveInt64`: 無し。

- [ ] **Step 9: テストが届かない 2 か所を差分で確かめる。** `createComment` と `createAttachmentsFromAIChatImages` の 401 は、直前の `commentParentItem(w, r, true)` が未ログインを先に止めるので、テストが届かず、Step 8 の検索でも戻り方の誤りは分からない。

```sh
cd /Users/mash/Desktop/scrum-board && git diff -- backend/internal/kanban/comment_handler.go backend/internal/kanban/attachment_from_ai_chat.go
```

期待: `createComment` は `user, ok := requireUser(w, r)`、`createAttachmentsFromAIChatImages` は `u, uok := requireUser(w, r)` で、どちらも直後の `if !ok` / `if !uok` で `return` する。401 の文言は `requireUser` の `msgLoginRequired` で、今と同じ。

### Task 3: テストが実装の破損で落ちることを確かめる

**Files:** 一時的に `auth_middleware.go`、`coverage_handler.go`、`users_handler.go` を変え、1 つ確かめるごとに控えから戻す。`git checkout` は使わない（未コミットの置き換えが消える）。戻ったことは `cmp` で確かめる（`git diff` は置き換えの差を含み、未追跡のファイルは出さないので、復元の確認には使えない）。

シェルの変数はコマンドの呼び出しをまたぐと残らないので、「控え」と「戻す」のどちらのコマンドも、先頭で同じ固定のパスを `BAK` に入れる。

変異の前に控えを取る。

```sh
cd /Users/mash/Desktop/scrum-board/backend/internal/kanban
BAK=/private/tmp/claude-501/s/584194714422/scratchpad/card381-bak
mkdir -p "$BAK" && cp auth_middleware.go coverage_handler.go users_handler.go "$BAK"/
```

各 Step の「戻す」は次で行う（`cmp` が何も出さずに成功すれば戻っている）。

```sh
cd /Users/mash/Desktop/scrum-board/backend/internal/kanban
BAK=/private/tmp/claude-501/s/584194714422/scratchpad/card381-bak
cp "$BAK"/auth_middleware.go "$BAK"/coverage_handler.go "$BAK"/users_handler.go .
for f in auth_middleware.go coverage_handler.go users_handler.go; do cmp "$BAK/$f" "$f" || echo "NOT RESTORED $f"; done
```

毎回のコマンド:

```sh
cd /Users/mash/Desktop/scrum-board/backend && go test -count=1 -run 'TestHandlerLoginRequired|TestHandlerAdminRequired|TestPathIDFunctions|TestHandlerInlinePathIDs' ./internal/kanban/
```

どの Step も、コンパイルエラーではなく、挙げたテストの失敗で落ちることを確かめる。

- [ ] **Step 1: ログイン必須のステータス。** `requireUser` の `401` を `418` にする。期待: `TestHandlerLoginRequired` の全件と、`TestHandlerAdminRequired` の `anonymous` 4 件が FAIL。戻す。
- [ ] **Step 2: ID の文言。** `coveragePathID` の文言を `カバレッジIDが不正です。` にする。期待: `TestPathIDFunctions/coveragePathID` が FAIL。戻す。
- [ ] **Step 3: パスの名前。** `coveragePathID` の `"id"` を `"cid"` にする。期待: `TestPathIDFunctions/coveragePathID` が FAIL。戻す。
- [ ] **Step 4: `patchUser` の順。** `requireAdmin` の 4 行を、`id, ok := id(w, r)` の `if` ブロックの後ろへ移す。期待: `TestHandlerAdminRequired` の `patchUser/anonymous` と `patchUser/member` が FAIL。戻す。
- [ ] **Step 5: `createUser` の順。** `requireAdmin` の 4 行を、`if !decode(w, r, &in)` のブロックの後ろへ移す。期待: `TestHandlerAdminRequired` の `createUser/anonymous` と `createUser/member` が FAIL。戻す。
- [ ] **Step 6: 戻っていることを確かめる。** 3 ファイルの `cmp` が成功し、上のコマンドが `ok`。

### Task 4: 全体の検証

**Files:** なし（確認だけ）

- [ ] **Step 1: DB なしの全件。**

```sh
cd /Users/mash/Desktop/scrum-board/backend && go build ./... && go vet ./... && go test -count=1 ./...
```

期待: すべて `ok`。

- [ ] **Step 2: 実 MySQL の全件（1 回だけ。約 6 分）。** 起動済みのコンテナ `scrumboard-test-mysql`（127.0.0.1:3308）を使う。コンテナは消さない・止めない。バックグラウンドで実行する。

```sh
cd /Users/mash/Desktop/scrum-board/backend && KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3308)/scrumboard_numbering_test?parseTime=true' go test -count=1 ./...
```

期待: 失敗は `TestReplaceAndAppendProjectAITurnRollsBackOnInsertFailureMySQL`（トリガーを作る権限が無い。Error 1419）だけ。

## 実装で変えた点

ローカルレビュー（第 1 周）の指摘で、`handler_preamble_test.go` を Task 1 のコード例から変えた。本番コードは変えていない。

- `projectCheckNotExpected` は 418 に加えて本文も書く。応答を書いた後の `WriteHeader` は無視されるので、ステータスだけでは、401 や 400 の後の `return` の抜けを見つけられなかった。
- `failIfAllowed` を足し、`projectChatScope`、`requireCommentModifyACL`、`allowRoadmapView`、`requireRoadmapEdit`、`requireManage` の行で戻り値を確かめる。戻り値が「続けてよい」なら本文を足して落とす。
- Task 3 の 5 種に加えて、次の 2 種の変異でもテストが落ちることを確かめた（控えから戻し、`cmp` で確認した）。401 や ID の 400 の後の `return` を消す（`listCodeLineRecords`、`createCodeLineRecord`、`listCoverageRecords`、`createCoverageRecord`、`deleteCodeLineRecord` の ID）。戻り値のある確認が 401 を書いたまま「続けてよい」を返す（`projectChatScope`、`requireCommentModifyACL`、`requireManage`、`allowRoadmapView`、`requireRoadmapEdit`）。
