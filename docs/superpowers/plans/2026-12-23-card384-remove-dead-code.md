# 使われていないコードの削除 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** どこからも参照されていないコードと、スペックからしか呼ばれていない関数を消す（振る舞いは変えない）。

**Architecture:** 消すと検証が抜けるスペックを先に本番の関数へ移し、そのあとでフロントエンド、バックエンド、テストの補助の順に消す。Task はコミットの単位。

**Tech Stack:** Go、Angular（Vitest）、MySQL 8.4（実 MySQL テストは `KANBAN_TEST_DSN`）。

設計書: `docs/superpowers/specs/2026-12-23-card384-remove-dead-code-design.md`（対象と「触らない場所」の一覧はこちらが正）。

## Global Constraints

- 本番が呼ぶ関数の中身と名前、画面の見た目、API の応答、SQL、エラー文言は変えない。
- テストが見ている id・公開フィールド・テスト用のフックは消さない。
- ファイル全体の `gofmt` はしない（整っていないファイルが元からある）。CSS とテンプレート、過去の設計書・プランは変えない。
- コミットはしない（開発フローの後の手順で行う）。
- 気をつける知見: L-296、L-717、L-309、L-1611、L-730。

パスはリポジトリのルートからの相対。実 MySQL の個別テストは次の `DSN` を使う。

```sh
DSN="KANBAN_TEST_DSN=scrum:scrum_dev@tcp(127.0.0.1:3308)/scrumboard_numbering_test?parseTime=true"
# 実行の形: env "$DSN" go test ...
```

---

### Task 1: スペックを本番の関数を対象に書き直す（消す前）

**Files:**
- Modify: `frontend/src/app/description-link.spec.ts`
- Modify: `frontend/src/app/sidebar-width-prefs.spec.ts`

**Interfaces:**
- Consumes: `buildAttachmentMarkup(itemNumber, attachmentId, alt)`、`readSavedSidebarWidthPx(storage?): number | null`（どちらも既存）
- Produces: テストだけ。

- [ ] **Step 1: 基準を取る。** `cd frontend && npm test -- --watch=false`。全件成功を確かめ、テストの総数を控える（以下 N）。

- [ ] **Step 2: `description-link.spec.ts` を書き直す。** import から `sanitizeAttachmentAlt,` を消し、ケース `sanitizes alt and builds markup` を次にする。

```ts
  it('sanitizes alt and builds markup', () => {
    expect(buildAttachmentMarkup(2, 9, 'a]b\nc')).toBe(
      '![abc](/api/items/by-number/2/attachments/9/content)',
    );
    expect(buildAttachmentMarkup(2, 9, '  ')).toBe(
      '![image](/api/items/by-number/2/attachments/9/content)',
    );
  });
```

- [ ] **Step 3: `sidebar-width-prefs.spec.ts` を書き直す。** import の `SIDEBAR_WIDTH_DEFAULT_PX,` を消し、`readSidebarWidthPx,` を `readSavedSidebarWidthPx,` にする。ケース `reads default then persisted value` と `treats non-numeric saved values as unset and clamps finite out-of-range` を次にする（`applySavedSidebarWidthCss` の確認は残す）。

```ts
  it('reads null when unset, then the persisted value', () => {
    expect(readSavedSidebarWidthPx()).toBeNull();
    writeSidebarWidthPx(300);
    expect(readSavedSidebarWidthPx()).toBe(300);
  });

  it('treats non-numeric saved values as unset and clamps finite out-of-range', () => {
    localStorage.setItem(SIDEBAR_WIDTH_PX_KEY, 'nope');
    expect(readSavedSidebarWidthPx()).toBeNull();
    applySavedSidebarWidthCss();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe('');
    localStorage.setItem(SIDEBAR_WIDTH_PX_KEY, '9999');
    expect(readSavedSidebarWidthPx()).toBe(SIDEBAR_WIDTH_MAX_PX);
    applySavedSidebarWidthCss();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe(
      `${SIDEBAR_WIDTH_MAX_PX}px`,
    );
  });
```

- [ ] **Step 4: 消す前のコードで通す。**

```sh
cd frontend && node scripts/run-ng-test.mjs --watch=false --include='**/description-link.spec.ts' --include='**/sidebar-width-prefs.spec.ts'
```

期待: 全件成功。

- [ ] **Step 5: 壊して落ちることを確かめる。** 次の 2 つを同時に入れて Step 4 のコマンドを実行する（別のファイルなので、失敗はケースごとに区別できる）。
  - `description-link.ts` の `sanitizeAttachmentName` から `.replace(/[\r\n]/g, '')` を外す。期待: `sanitizes alt and builds markup` が失敗する。
  - `sidebar-width-prefs.ts` の `readSavedSidebarWidthPx` の `return clampSidebarWidthPx(n);` を `return n;` にする。期待: `treats non-numeric saved values ...` が失敗する。

  確かめたら 2 つとも Edit で戻し、`git diff --stat` に `.spec.ts` の 2 ファイルだけが出ることと、Step 4 が再び成功することを確かめる。

### Task 2: フロントエンドの削除

**Files（すべて `frontend/src/app/`）:**

| ファイル | 消すもの |
| --- | --- |
| `item-link.ts` | `itemSolutionAppPath` |
| `sprint-detail-helpers.ts` | `isSprintMetaDirty` とその直前のコメント。5 行目の `import { validateSprintGoalScalars } from './sprint-meta';`（次の `export { ... } from './sprint-meta';` は残す） |
| `sprint-detail-helpers.spec.ts` | import の `isSprintMetaDirty,`、ケース `isSprintMetaDirty detects goal and velocity drift` |
| `related-item.ts` | `httpUrlValidator`、`@angular/forms` の import の行 |
| `related-item.spec.ts` | `FormControl` の import の行、import の `httpUrlValidator,`、ケース内の `control` を使う 5 行。ケース名を `compares items by identity` にする（`sameRelatedItem` の確認は残す） |
| `description-link.ts` | `sanitizeAttachmentAlt` |
| `sidebar-width-prefs.ts` | `readSidebarWidthPx`（`SIDEBAR_WIDTH_DEFAULT_PX` は `app.ts` が使うので残す） |
| `header-menu.ts` | `isItemVisible` |
| `api-keys-settings.ts` | 型 `ApiKeysSettings` |
| `item-autosave.ts` | import の `ItemInput` |
| `item-solution.ts` | `rxjs` の import の `map,` |
| `project-ai-chat-stream.ts` | `import { errorMessage } from './api-error';` |

- [ ] **Step 1:** 表のとおりに消す。
- [ ] **Step 2: 確かめる（4 つは互いに独立なので同時に実行する）。**

```sh
cd frontend && npm test -- --watch=false
```
期待: 全件成功。総数は N − 1（`isSprintMetaDirty` のケースの分）。約 15 秒。

```sh
cd frontend && npm run build
```
期待: 成功。CSS の予算の警告（`board.css`、`item-detail.css`）は元からある。

```sh
cd frontend && npx tsc --noEmit --noUnusedLocals -p tsconfig.app.json
cd frontend && npx tsc --noEmit --noUnusedLocals -p tsconfig.spec.json
```
期待: どちらも `TS6133` 以外のエラーが無い（`TS6133` が残るので終了コードは 0 にならない）。件数は app が 11 → 7、spec が 19 → 15。app に残るのは `backlog.ts` の 3 件（`auth`、`closeCommandMenuWhenRowHidden`、`endDragWhenRowGone`）、`board.ts` の 2 件（`auth`、`releaseDragOnDestroy`）、`header-menu-session.ts` と `list-filter-session.ts` の `saveInFlight`。

- [ ] **Step 3: 語の検索。**

```sh
rg -n -w 'itemSolutionAppPath|isSprintMetaDirty|httpUrlValidator|sanitizeAttachmentAlt|readSidebarWidthPx|ApiKeysSettings' frontend/src
rg -n -w 'isItemVisible' frontend/src
```
期待: 1 つ目は 0 件。2 つ目は 2 件（`header-menu.component.ts` のメソッドと `header-menu.component.html`）。

### Task 3: バックエンドの削除

**Files（すべて `backend/internal/kanban/`）:**
- Modify: `sprint.go`、`roadmap_access.go`、`header_menu.go`、`pr_url.go`、`api_key.go`、`user.go`、`history_import_test.go`、`item_acl_test.go`
- Test: `sprint_batch_integration_test.go`

**Interfaces:**
- Produces: `func scanSprintItem(rows *sql.Rows) (SprintItem, error)`（引数 `lead ...any` が無くなる。残る呼び出し `scanSprintItem(rows)` は変えない）

- [ ] **Step 1: `scanSprintItem` の宛先の順を固定する確認を足す（書き換える前）。** 今の実 MySQL テストは `ID` と閲覧・編集の列、作成者を見るが、`Number`・`Title`・`ColumnID` と、閲覧・編集の入れ替わりを見ていない（2 つの列が同じ値のため）。新しいケース `TestMySQLSprintDetailMembersKeepTheirColumns` にする（既存の `TestMySQLSprintMembersCarryWhatVisibilityTakes` は可視性に使う列を見るケースなので混ぜない）。`scanSprintItem` を通るのは詳細だけで、一覧の項目は番号・題名・列を読まないので、詳細だけを確かめる。

```go
// The list members are ACL stubs; only the detail reads the number, title and column.
func TestMySQLSprintDetailMembersKeepTheirColumns(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	mustInit(t, r)
	// New items get the same id and number; move the numbers so that a swap of the two shows.
	if _, err := db.Exec("UPDATE item_number_sequence SET next_number=100"); err != nil {
		t.Fatal(err)
	}
	sprint, ids := mysqlSprintWithItems(t, r, "columns", 2)
	// The two access levels differ too, for the same reason.
	if _, err := db.Exec("UPDATE items SET view_access='open', edit_access='restricted' WHERE id=?", ids[0]); err != nil {
		t.Fatal(err)
	}
	members := mysqlSprintDetailItems(t, r, sprint.ID)
	if len(members) != len(ids) {
		t.Fatalf("members: %+v", members)
	}
	for i, member := range members {
		want, err := r.GetItem(ctx, ids[i])
		if err != nil {
			t.Fatal(err)
		}
		if member.ID != want.ID || member.Number != want.Number || member.Title != want.Title || member.ColumnID != want.ColumnID ||
			member.ViewAccess != want.ViewAccess || member.EditAccess != want.EditAccess {
			t.Fatalf("detail member %d: %+v, want id=%d number=%d title=%q column=%d view=%s edit=%s", i, member, want.ID, want.Number, want.Title, want.ColumnID, want.ViewAccess, want.EditAccess)
		}
	}
}
```

項目の id と番号はどちらも 2 から始まるので、番号をずらさないと 2 つの取り違えを検出できない（L-730）。閲覧と編集の値も同じ理由で違える。

- [ ] **Step 2: 書き換える前のコードで通す。**

```sh
cd backend && env "$DSN" go test -count=1 -v -run '^(TestMySQLSprintDetailMembersKeepTheirColumns|TestMySQLSprintMembersCarryWhatVisibilityTakes|TestRepositoryNullColumnsBecomePointers)$' ./internal/kanban/
```
期待: 3 件とも `--- PASS`（`SKIP` は不可）。

- [ ] **Step 3: 壊して落ちることを確かめる。** `scanSprintItem` の `&it.Number` と `&it.ColumnID` を一時的に入れ替えて Step 2 を実行する。戻してから、`&it.ID` と `&it.Number`、`&it.ViewAccess` と `&it.EditAccess` でも同じことをする。期待: どれも `TestMySQLSprintDetailMembersKeepTheirColumns` が `detail member 0` の行で失敗する。Edit で戻す。

- [ ] **Step 4: `sprint.go` を直す。** `loadSprintItemsBySprint` を直前のコメントごと消し、`scanSprintItem` とそのコメントを次にする（`slices` の import は `slices.Chunk` が使うので残す）。

```go
// scanSprintItem scans one row of sprintMemberColumns.
func scanSprintItem(rows *sql.Rows) (SprintItem, error) {
	var it SprintItem
	var createdBy sql.NullInt64
	if err := rows.Scan(&it.ID, &it.Number, &it.Title, &it.ColumnID, &it.ViewAccess, &it.EditAccess, &createdBy); err != nil {
		return SprintItem{}, err
	}
	it.CreatedByUserID = nullInt64Ptr(createdBy)
	return it, nil
}
```

`loadSprintItemACLStubsBySprint` のコメントは次にする。

```go
// loadSprintItemACLStubsBySprint loads ACL fields only (no title/number/column); item_numbers is
// joined to keep the same members as the detail, but not read. It reads the members of all the
// given sprints, sprintBatchSize sprint ids per statement, keyed by sprint id in position order.
// A sprint without members has no entry.
```

- [ ] **Step 5: ほかを消す。**

| ファイル | 消すもの |
| --- | --- |
| `roadmap_access.go` | `requireRoadmapView` |
| `header_menu.go` | `normalizeGetWorkspaceHeaderMenu` |
| `pr_url.go` | `normalizePRURL` |
| `api_key.go` | `mintAPIKeyForTests` とその直前のコメント、import の `"fmt"` |
| `user.go` | `ErrForbidden` |
| `history_import_test.go` | `fieldChanges` |
| `item_acl_test.go` | `ptrID` |

- [ ] **Step 6: 確かめる。** `cd backend && go build ./... && go vet ./...` が成功し、Step 2 のコマンドが 3 件とも `--- PASS`。

```sh
rg -n -w 'loadSprintItemsBySprint|requireRoadmapView|normalizeGetWorkspaceHeaderMenu|normalizePRURL|mintAPIKeyForTests|fieldChanges|ptrID|ErrForbidden' backend
rg -n -w 'sanitizeAttachmentAlt' backend
```
期待: 1 つ目は 0 件。2 つ目は 5 行（Go の同名の関数とそのテスト。対象外なので残る）。

### Task 4: テストの補助の重複の整理

**Files（`backend/internal/kanban/`）:**
- Modify: `board_meta_handler_test.go`、`etag_reply_test.go`

- [ ] **Step 1: `board_meta_handler_test.go` を直す。**
  - `requestWithHeader` を直前のコメントごと消す。
  - `TestBoardMetaETag304` の 2 か所の `requestWithHeader(` を `requestWithETag(` にする（引数は同じ）。
  - import の `"net/http"` と `"net/http/httptest"` を消す。

- [ ] **Step 2: `etag_reply_test.go` の `requestWithETag` にコメントを足す。**

```go
// requestWithETag sends a request as the default admin session, with If-None-Match when
// ifNoneMatch is not empty.
```

- [ ] **Step 3: 確かめる。**

```sh
cd backend && go test -count=1 -v -run '^(TestBoardMetaETag304|TestBoardETag.*|TestIfNoneMatchSatisfied)$' ./internal/kanban/
rg -n -w 'requestWithHeader' backend
```
期待: テストは全件 `PASS`（`TestBoardMetaETag304` が実行されている）。検索は 0 件。

### Task 5: 全体の確認

- [ ] **Step 1: 次の 2 つを実行する（独立なので同時でよい。フロントエンドの全件と build は Task 2 のあと変えていないので繰り返さない）。**

```sh
/private/tmp/claude-501/s/584194714422/scratchpad/gotest.sh
```
期待: `listed` と `ran` が同じ数、`fail=0`、`rc=` がすべて 0（最後の値は kanban 以外のパッケージ）。

```sh
/private/tmp/claude-501/s/584194714422/scratchpad/gotest.sh mysql   # バックグラウンドで実行する。約 2 分
```
期待: `listed` と `ran` が同じ数、`skip=0`（DSN が渡っている）、`fail=0`、`rc=` がすべて 0。失敗があれば「単独で再実行」の結果が成功であること。

- [ ] **Step 2:** `git diff --check` が何も出さないことと、`git status --short` に出るのが Task 1〜4 の表のファイルと設計書・プランだけであることを確かめる。
