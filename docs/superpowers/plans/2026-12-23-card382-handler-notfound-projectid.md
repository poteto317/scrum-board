# 「projectId 必須」の確認と 404 の関数の共通化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `?projectId=` 必須の確認と「`ErrNotFound` なら 404」の重複を `queryProjectID` と `failNotFound` にまとめる（振る舞いは変えない）。

**Architecture:** `http_transport.go` に `failNotFound`、`handler.go` に `queryProjectID` を足す。置き換える前に、関数とハンドラを直接呼ぶテストで今の応答と確認の順を固定し、置き換えの後も同じテストを通す。

**Tech Stack:** Go 1.26、`net/http`、`net/http/httptest`。

設計書: `docs/superpowers/specs/2026-12-23-card382-handler-notfound-projectid-design.md`

## Global Constraints

- HTTP のステータス、本文 `{"message": ...}`、文言、`Content-Type` は変えない。404 の文言は箇所ごとに引数で渡す。
- `?projectId=` の 400 は、クエリ無しが `projectId を指定してください。`、空・`0`・負・数字以外・2 個以上が `projectId は正の整数で指定してください。`。存在しないプロジェクトは 404 `プロジェクトが見つかりません。`。
- 見つからない以外のエラーは今と同じく `fail` に渡す。確認の順序は変えず、呼び出しの行は動かさない。400 のときにリポジトリを読まない。
- `fail*` の関数名と、`coverageHandler` / `codeLineHandler` の `requireProjectID` の形は変えない。
- `requireSprintWeeklyProjectID`、`failRecurring`、`failAttachment`、`failUserWrite`、`updateProjectAIProposal` の `switch`、`api_keys_handler.go`、`project_key_scope.go`、`item_titles.go`、`failProject` を呼んでいる既存の分岐、`sprint_handler_helpers.go` は変えない。
- 既存のテストは変えない。本番の新しいファイルは作らない。
- コミット・push・stash はしない。
- 整形は、触っていない行を直さない（`internal/kanban` には元から `gofmt` の差があるファイルが多い）。
- 気をつける知見: L-296、L-8000、L-7999、L-7721、L-309、L-7600、L-7991。

## File Structure

すべて `backend/internal/kanban`。

- Create: `handler_notfound_projectid_test.go`
- Modify: `http_transport.go`（`failNotFound`）、`handler.go`（`queryProjectID`）、下の Task 2 と Task 3 の各ハンドラのファイル

---

### Task 1: 今の振る舞いを固定するテストを、置き換える前のコードに足す

**Files:**
- Create: `backend/internal/kanban/handler_notfound_projectid_test.go`

**Interfaces:**
- Consumes: 今ある `fail*`、ハンドラのメソッド。`handler_preamble_test.go` の `preambleRequest`、`assertPreambleReply`、`preambleAdmin`、`preambleLoginRequired`、`preambleForbidden`。テストの `fresh()`。
- Produces: `TestNotFoundFunctions`、`TestFailSprintBranches`、`TestDeleteCodeLineRecordErrors`、`TestRequireProjectIDFromQuery`、`TestProjectIDCallers`。`failNotFound` と `queryProjectID` は直接呼ばないので、置き換えの前後の両方でコンパイルできる。

- [ ] **Step 1: テストを書く。**

```go
package kanban

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The tests in this file pin the replies of the fail* functions and of the ?projectId= check.

const (
	preambleProjectIDMissing = "projectId を指定してください。"
	preambleProjectIDInvalid = "projectId は正の整数で指定してください。"
	preambleProjectNotFound  = "プロジェクトが見つかりません。"
	preambleRequestFailed    = "処理に失敗しました。時間をおいて再試行してください。"
)

func TestNotFoundFunctions(t *testing.T) {
	cases := []struct {
		name    string
		fail    func(http.ResponseWriter, error)
		message string
		// failSprintWeekly compares with ==, so a wrapped ErrNotFound is left to fail.
		wrapped bool
	}{
		{"failCoverage", failCoverage, "カバレッジ記録が見つかりません。", true},
		{"failPerf", failPerf, "計測記録が見つかりません。", true},
		{"failItemTemplate", failItemTemplate, "テンプレートが見つかりません。", true},
		{"failCommandTemplate", failCommandTemplate, "テンプレートが見つかりません。", true},
		{"failProject", failProject, preambleProjectNotFound, true},
		{"failLabel", failLabel, "ラベルが見つかりません。", true},
		{"failProjectAIConversation", failProjectAIConversation, "会話が見つかりません。", true},
		{"failSprintWeekly", failSprintWeekly, "週次ルールが見つかりません。", false},
		{"failSprint", failSprint, "スプリントが見つかりません。", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check := func(err error, status int, message string) {
				t.Helper()
				w := httptest.NewRecorder()
				c.fail(w, err)
				assertPreambleReply(t, w, status, message)
			}
			check(ErrNotFound, 404, c.message)
			if c.wrapped {
				check(fmt.Errorf("x: %w", ErrNotFound), 404, c.message)
			}
			check(ErrDuplicate, 409, "同じ名前の列がすでにあります。")
			check(errors.New("boom"), 500, preambleRequestFailed)
		})
	}
}

func TestFailSprintBranches(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"ErrSprint", ErrSprint, 400, "スプリントの入力内容を確認してください。"},
		{"errSprintInput", errSprintInput{msg: "x"}, 400, "スプリントの入力内容を確認してください。"},
		{"ErrSprintConflict", ErrSprintConflict, 409, "スプリントの状態またはメンバーの重複を確認してください。"},
		{"ErrProject", ErrProject, 400, "プロジェクト名は1〜80文字、または存在するプロジェクトを指定してください。"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			failSprint(w, c.err)
			assertPreambleReply(t, w, c.status, c.message)
		})
	}
}

type failingCodeLineDelete struct {
	CodeLineRepository
	err error
}

func (f failingCodeLineDelete) DeleteCodeLineRecord(context.Context, int64, int64) error {
	return f.err
}

func TestDeleteCodeLineRecordErrors(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"not found", ErrNotFound, 404, "コード行数の記録が見つかりません。"},
		{"other", errors.New("boom"), 500, preambleRequestFailed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := codeLineHandler{
				repo:             failingCodeLineDelete{err: c.err},
				requireProjectID: func(http.ResponseWriter, *http.Request) (int64, bool) { return 1, true },
			}
			r := preambleRequest(&preambleAdmin, "")
			r.SetPathValue("id", "5")
			w := httptest.NewRecorder()
			h.deleteCodeLineRecord(w, r)
			assertPreambleReply(t, w, c.status, c.message)
		})
	}
}

func TestRequireProjectIDFromQuery(t *testing.T) {
	checks := []struct {
		name  string
		check func(handler, http.ResponseWriter, *http.Request) (int64, bool)
	}{
		{"requireQueryProjectID", handler.requireQueryProjectID},
		{"requireRoadmapProject", func(h handler, w http.ResponseWriter, r *http.Request) (int64, bool) {
			p, ok := h.requireRoadmapProject(w, r)
			return p.ID, ok
		}},
	}
	rejected := []struct {
		query   string
		message string
	}{
		{"", preambleProjectIDMissing},
		{"?projectId=", preambleProjectIDInvalid},
		{"?projectId=0", preambleProjectIDInvalid},
		{"?projectId=-1", preambleProjectIDInvalid},
		{"?projectId=x", preambleProjectIDInvalid},
		{"?projectId=9223372036854775808", preambleProjectIDInvalid},
		{"?projectId=1&projectId=1", preambleProjectIDInvalid},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			call := func(h handler, query string) (*httptest.ResponseRecorder, int64, bool) {
				w := httptest.NewRecorder()
				id, ok := c.check(h, w, httptest.NewRequest(http.MethodGet, "/"+query, nil))
				return w, id, ok
			}
			for _, q := range rejected {
				// No repository: the query is rejected before anything is read.
				w, _, ok := call(handler{}, q.query)
				if ok {
					t.Fatalf("%q: allowed to go on", q.query)
				}
				assertPreambleReply(t, w, 400, q.message)
			}
			w, _, ok := call(handler{repo: fresh()}, "?projectId=999")
			if ok {
				t.Fatal("unknown project: allowed to go on")
			}
			assertPreambleReply(t, w, 404, preambleProjectNotFound)
			if w, id, ok := call(handler{repo: fresh()}, "?projectId=1"); !ok || id != 1 || w.Body.Len() != 0 {
				t.Fatalf("1: (%d, %v) %s", id, ok, w.Body)
			}
		})
	}
}

// anyProjectTemplates lists templates for every project, so that listItemTemplates answers 404 for
// an unknown project only when its own project check does.
type anyProjectTemplates struct{ *memoryRepo }

func (anyProjectTemplates) ListItemTemplatesEnsuringSeeds(context.Context, int64) ([]ItemTemplate, error) {
	return nil, nil
}

// The handlers that call the ?projectId= check with the existence check.
func TestProjectIDCallers(t *testing.T) {
	member := User{ID: 2, LoginName: "member", DisplayName: "member", Role: RoleMember}
	cases := []struct {
		name string
		call func(handler, http.ResponseWriter, *http.Request)
		// id is the path value: "5" where the record id is read before the project.
		id         string
		adminWrite bool
	}{
		{"listItemTemplates", handler.listItemTemplates, "x", false},
		{"createItemTemplate", handler.createItemTemplate, "x", true},
		{"updateItemTemplate", handler.updateItemTemplate, "x", true},
		{"reorderItemTemplates", handler.reorderItemTemplates, "x", true},
		{"deleteItemTemplate", handler.deleteItemTemplate, "x", true},
		{"listPerfRecords", handler.listPerfRecords, "x", false},
		{"getPerfRecord", handler.getPerfRecord, "5", false},
		{"createPerfRecord", handler.createPerfRecord, "x", false},
		{"deletePerfRecord", handler.deletePerfRecord, "5", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check := func(user *User, query string, status int, message string) {
				t.Helper()
				r := preambleRequest(user, "{")
				r.SetPathValue("id", c.id)
				r.URL.RawQuery = query
				w := httptest.NewRecorder()
				c.call(handler{repo: anyProjectTemplates{fresh()}}, w, r)
				assertPreambleReply(t, w, status, message)
			}
			check(&preambleAdmin, "", 400, preambleProjectIDMissing)
			check(&preambleAdmin, "projectId=999", 404, preambleProjectNotFound)
			if c.adminWrite {
				check(nil, "", 401, preambleLoginRequired)
				check(&member, "", 403, preambleForbidden)
			}
		})
	}
	// The record id is read before the project.
	for _, c := range []struct {
		name string
		call func(handler, http.ResponseWriter, *http.Request)
	}{
		{"getPerfRecord", handler.getPerfRecord},
		{"deletePerfRecord", handler.deletePerfRecord},
	} {
		t.Run(c.name+"/id first", func(t *testing.T) {
			w := httptest.NewRecorder()
			c.call(handler{}, w, preambleRequest(&preambleAdmin, ""))
			assertPreambleReply(t, w, 400, "計測記録IDが不正です。")
		})
	}
}
```

- [ ] **Step 2: 置き換える前のコードで通ることを確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend
LOG=/private/tmp/claude-501/s/584194714422/scratchpad/card382-test.log
go test -count=1 -run 'TestFailSprintWeekly|TestNotFoundFunctions|TestFailSprintBranches|TestDeleteCodeLineRecordErrors|TestRequireProjectIDFromQuery|TestProjectIDCallers' -v ./internal/kanban/ > "$LOG" 2>&1; echo exit=$?
grep -c -- '--- PASS' "$LOG"
grep -E -- '--- FAIL|^FAIL|_test.go:[0-9]+:|\.go:[0-9]+:[0-9]+:' "$LOG"
```

期待: `exit=0`、`33`、最後の `grep` は何も出さない。通らない場合は、テストが今の振る舞いと食い違っているので、実装ではなくテストを直す。

### Task 2: `failNotFound` を足して 404 の処理を置き換える

**Files:**
- Modify: `http_transport.go` と下の表の各ファイル、`code_lines_handler.go`
- Test: `handler_notfound_projectid_test.go`

**Interfaces:**
- Produces: `func failNotFound(w http.ResponseWriter, err error, message string)`

コード例は、置き換える範囲だけを示す。範囲の外は変えない。

- [ ] **Step 1: 包んだ `ErrNotFound` のテストを `failSprintWeekly` に足す。** `handler_notfound_projectid_test.go` の末尾に足す。 あわせて、Task 1 で書いた表の `wrapped` のコメント（`// failSprintWeekly compares with ==, …`）は置き換えの後は事実と逆になるので、`// The wrapped case of failSprintWeekly is in TestFailSprintWeeklyWrappedNotFound.` に書き換える。

```go
func TestFailSprintWeeklyWrappedNotFound(t *testing.T) {
	w := httptest.NewRecorder()
	failSprintWeekly(w, fmt.Errorf("x: %w", ErrNotFound))
	assertPreambleReply(t, w, 404, "週次ルールが見つかりません。")
}
```

- [ ] **Step 2: このテストが置き換える前は落ちることを確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend && go test -count=1 -run TestFailSprintWeeklyWrappedNotFound ./internal/kanban/
```

期待: FAIL。本文が `アイテムが見つかりません。`。

- [ ] **Step 3: `failNotFound` を足す。** `http_transport.go` の `func fail` の閉じかっこと `func invalid` の間に、前に空行を 1 つ置いて足す。

```go

// failNotFound answers ErrNotFound as 404 with message. Any other error goes through fail.
func failNotFound(w http.ResponseWriter, err error, message string) {
	if errors.Is(err, ErrNotFound) {
		reply(w, 404, map[string]string{"message": message})
		return
	}
	fail(w, err)
}
```

- [ ] **Step 4: 9 個の関数の本体を置き換える。** 波かっこの内側の全部を、表の 1 行にする。関数の宣言の行と、上のコメントは変えない。

| ファイル | 関数 | 本体 |
| --- | --- | --- |
| `coverage_handler.go` | `failCoverage` | `failNotFound(w, err, "カバレッジ記録が見つかりません。")` |
| `perf_handler.go` | `failPerf` | `failNotFound(w, err, "計測記録が見つかりません。")` |
| `item_template_handler.go` | `failItemTemplate` | `failNotFound(w, err, "テンプレートが見つかりません。")` |
| `command_template_handler.go` | `failCommandTemplate` | `failNotFound(w, err, "テンプレートが見つかりません。")` |
| `project_handler.go` | `failProject` | `failNotFound(w, err, "プロジェクトが見つかりません。")` |
| `label_handler.go` | `failLabel` | `failNotFound(w, err, msgLabelNotFound)` |
| `ai_project_conversation_handler.go` | `failProjectAIConversation` | `failNotFound(w, err, msgProjectAIConversationNotFound)` |
| `sprint_weekly_handler.go` | `failSprintWeekly` | `failNotFound(w, err, "週次ルールが見つかりません。")` |
| `sprint_handler.go` | `failSprint` | `failNotFound(w, err, "スプリントが見つかりません。")` |

`sprint_weekly_handler.go` は末尾に改行が無い。`failSprintWeekly` の閉じかっこの扱いはそのままでよい。

- [ ] **Step 5: `code_lines_handler.go` の `deleteCodeLineRecord`。** `DeleteCodeLineRecord` の `if` の中身（`if errors.Is(...)` の行から `fail(w, err)` の行まで）を次にする。外側の `if` と `return` は変えない。

```go
		failNotFound(w, err, "コード行数の記録が見つかりません。")
```

- [ ] **Step 6: 使わなくなった import を消す。** 次の 8 ファイルから `"errors"` の行を消す。

`coverage_handler.go`、`perf_handler.go`、`command_template_handler.go`、`project_handler.go`、`label_handler.go`、`ai_project_conversation_handler.go`、`sprint_handler.go`、`code_lines_handler.go`

`item_template_handler.go` はほかの箇所で `errors` を使うので消さない。

- [ ] **Step 7: ビルドとテストを確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend && go build ./... && go vet ./...
```

```sh
cd /Users/mash/Desktop/scrum-board/backend
LOG=/private/tmp/claude-501/s/584194714422/scratchpad/card382-test.log
go test -count=1 -run 'TestFailSprintWeekly|TestNotFoundFunctions|TestFailSprintBranches|TestDeleteCodeLineRecordErrors|TestRequireProjectIDFromQuery|TestProjectIDCallers' -v ./internal/kanban/ > "$LOG" 2>&1; echo exit=$?
grep -c -- '--- PASS' "$LOG"
grep -E -- '--- FAIL|^FAIL|_test.go:[0-9]+:|\.go:[0-9]+:[0-9]+:' "$LOG"
```

期待: ビルドは成功。テストは `exit=0`、`34`、最後の `grep` は何も出さない。

### Task 3: `queryProjectID` を足して `?projectId=` の確認を置き換える

**Files:**
- Modify: `handler.go`、`roadmap_access.go`、`item_template_handler.go`、`perf_handler.go`

**Interfaces:**
- Produces: `func queryProjectID(w http.ResponseWriter, r *http.Request) (int64, bool)`（存在確認なし）
- Consumes: `optionalQueryProjectID`、`loadRoadmapProject`

- [ ] **Step 1: `queryProjectID` を足す。** `handler.go` の `// requireQueryProjectID requires ...` のコメント行の前（`optionalQueryProjectID` の直後の空行の後）に足し、後ろに空行を 1 つ置く。

```go
// queryProjectID requires ?projectId= to be a positive id. It answers 400 itself.
// It does not check that the project exists.
func queryProjectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		invalid(w, "projectId は正の整数で指定してください。")
		return 0, false
	}
	if !scoped {
		invalid(w, "projectId を指定してください。")
		return 0, false
	}
	return pid, true
}
```

- [ ] **Step 2: `requireQueryProjectID`。** コメント行を次の 1 行にする。

```go
// requireQueryProjectID requires ?projectId= to name an existing project. It answers 400 or 404 itself.
```

本体の先頭の、`optionalQueryProjectID` の行から `!scoped` の `if` の閉じかっこまでを次にする。後ろの `ListProjects` と存在確認は変えない。

```go
	pid, ok := queryProjectID(w, r)
	if !ok {
		return 0, false
	}
```

- [ ] **Step 3: `roadmap_access.go` の `requireRoadmapProject`。** `optionalQueryProjectID` の行から `!ok` の `if` の閉じかっこまでを次にする。`return h.loadRoadmapProject(w, r, pid)` は変えない。

```go
	pid, ok := queryProjectID(w, r)
	if !ok {
		return Project{}, false
	}
```

- [ ] **Step 4: 2 つの関数を消して、呼び出し 9 か所を書き換える。** `queryProjectID` ではなく `requireQueryProjectID` にする（前者は存在確認が無い）。

- `item_template_handler.go`: 関数 `requireItemTemplateProjectID` の全体を消し、`h.requireItemTemplateProjectID(w, r)` の 5 か所（`listItemTemplates`、`createItemTemplate`、`updateItemTemplate`、`reorderItemTemplates`、`deleteItemTemplate`）を `h.requireQueryProjectID(w, r)` にする。
- `perf_handler.go`: 関数 `requirePerfProjectID` の全体を消し、`h.requirePerfProjectID(w, r)` の 4 か所（`listPerfRecords`、`getPerfRecord`、`createPerfRecord`、`deletePerfRecord`）を `h.requireQueryProjectID(w, r)` にする。

- [ ] **Step 5: ビルドとテストを確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend && go build ./... && go vet ./...
```

```sh
cd /Users/mash/Desktop/scrum-board/backend
LOG=/private/tmp/claude-501/s/584194714422/scratchpad/card382-test.log
go test -count=1 -run 'TestFailSprintWeekly|TestNotFoundFunctions|TestFailSprintBranches|TestDeleteCodeLineRecordErrors|TestRequireProjectIDFromQuery|TestProjectIDCallers' -v ./internal/kanban/ > "$LOG" 2>&1; echo exit=$?
grep -c -- '--- PASS' "$LOG"
grep -E -- '--- FAIL|^FAIL|_test.go:[0-9]+:|\.go:[0-9]+:[0-9]+:' "$LOG"
```

期待: ビルドは成功。テストは `exit=0`、`34`、最後の `grep` は何も出さない。

- [ ] **Step 6: 手書きが残っていないことと整形を確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend/internal/kanban
grep -nE 'projectId は正の整数で指定|projectId を指定してください|requirePerfProjectID|requireItemTemplateProjectID' $(ls *.go | grep -v _test)
grep -nE '404, map\[string\]string\{"message": "(カバレッジ|計測|テンプレート|週次|コード行数|スプリント)' $(ls *.go | grep -v _test)
gofmt -l handler_notfound_projectid_test.go http_transport.go handler.go perf_handler.go item_template_handler.go
```

期待: 1 つ目は `handler.go`（`queryProjectID` の 2 行）と `sprint_weekly_handler.go`（`requireSprintWeeklyProjectID` の 1 行）だけ。2 つ目と `gofmt` は何も出さない。

### Task 4: テストが実装の破損で落ちることを確かめる

**Files:** 一時的に `http_transport.go`、`handler.go`、`perf_handler.go`、`item_template_handler.go` を変え、1 つ確かめるごとに控えから戻す。`git checkout` は使わない（未コミットの置き換えが消える）。

控えを取る前に、Task 2 Step 7 のテストのコマンドが `exit=0`、`34` であることを確かめる。控えを取るのは 1 回だけで、控えが既にあれば取り直さない（変異が入ったままのファイルで上書きしないため。中断して再開したときは、先に戻して確かめる）。

```sh
cd /Users/mash/Desktop/scrum-board/backend/internal/kanban
BAK=/private/tmp/claude-501/s/584194714422/scratchpad/card382-bak
[ -e "$BAK" ] && echo "控えがある。上書きせず、先に戻して確かめる" || { mkdir "$BAK" && cp http_transport.go handler.go perf_handler.go item_template_handler.go "$BAK"/; }
```

戻す（`cmp` の後に何も出なければ戻っている）。

```sh
cd /Users/mash/Desktop/scrum-board/backend/internal/kanban
BAK=/private/tmp/claude-501/s/584194714422/scratchpad/card382-bak
cp "$BAK"/http_transport.go "$BAK"/handler.go "$BAK"/perf_handler.go "$BAK"/item_template_handler.go .
for f in http_transport.go handler.go perf_handler.go item_template_handler.go; do cmp "$BAK/$f" "$f" || echo "NOT RESTORED $f"; done
```

変異ごとに、Task 2 Step 7 のテストのコマンドを実行する。どれも、コンパイルエラーではなく、挙げたテストの失敗で `exit=1` になることを確かめる。

- [ ] **Step 1: `failNotFound`。** 次を 1 つずつ。(a) `404` を `418` にする。(b) `message})` を `"x"})` にする。(c) `reply` の次の `return` を消す。期待: それぞれ `TestNotFoundFunctions` と `TestDeleteCodeLineRecordErrors/not_found` が FAIL。(d) `fail(w, err)` を `reply(w, 418, nil)` にする。期待: `TestNotFoundFunctions`、`TestFailSprintBranches`、`TestDeleteCodeLineRecordErrors/other` が FAIL。
- [ ] **Step 2: `failPerf` の文言の取り違え。** `perf_handler.go` の `計測記録が見つかりません。` を `カバレッジ記録が見つかりません。` にする。期待: `TestNotFoundFunctions/failPerf` が FAIL。
- [ ] **Step 3: `queryProjectID`。** 次を 1 つずつ。(a) 「正の整数」の文言を `x` にする。(b) 「指定してください」の文言を `x` にする。(c) `err != nil` の側の `return 0, false` を消す。(d) `!scoped` の側の `return 0, false` を消す。期待: `TestRequireProjectIDFromQuery` が FAIL。
- [ ] **Step 4: `requireQueryProjectID` の戻り値。** `queryProjectID` が `!ok` のときの `return 0, false` を `return 0, true` にする。期待: `TestProjectIDCallers` が FAIL。
- [ ] **Step 5: 呼び出し側の取り違え。** `item_template_handler.go` の 5 か所と `perf_handler.go` の 4 か所で、`h.requireQueryProjectID(w, r)` を 1 か所ずつ `queryProjectID(w, r)` にする（9 回）。期待: 毎回、その関数名の `TestProjectIDCallers/...` が FAIL。
- [ ] **Step 6: 管理者の確認の順。** テンプレートの書き込み 4 関数で 1 つずつ、`requireAdmin` の `if` ブロックを `?projectId=` の確認の `if !ok` ブロックの後ろへ移す（4 回）。期待: 毎回、その関数名の `TestProjectIDCallers/...` が FAIL。
- [ ] **Step 7: 戻っていることを確かめる。** 4 ファイルの `cmp` が成功し、テストのコマンドが `exit=0`、`34`。

### Task 5: 全体の検証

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

- `TestFailSprintWeeklyWrappedNotFound` は、置き換えの後は `TestNotFoundFunctions` の表と同じ確認になるので、表に統合した（`wrapped` の列を消し、全関数で包んだ `ErrNotFound` を確かめる）。そのため、対象のテストの PASS は 34 ではなく 33 になる。
- `TestRequireProjectIDFromQuery` は、落ちたときにどのクエリか分かるように、クエリを `t.Logf` で出す。
