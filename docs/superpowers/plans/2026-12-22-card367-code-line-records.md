# コード行数記録ページ（#367）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** プロジェクト（＝リポジトリ）ごとにプロダクト行数とテスト行数を記録し、同じブランチの前回との差分を表示する。

**Architecture:** カバレッジ記録と同じ層構成（repository interface + MySQL/memory 実装 + handler）。行数はローカル/CI のスクリプトが数えて POST し、画面は一覧・差分・削除だけを持つ。

**Tech Stack:** Go (net/http, MySQL), Angular (standalone, signals), Node (ESM, node:test)

設計書: `docs/superpowers/specs/2026-12-22-card367-code-line-records-design.md`

## Global Constraints

- コミットはしない（`/feature` のルール。後段の `/commit-ja` で行う）。
- 行数は 0〜1,000,000,000 の整数。branch 1〜200 文字（trim 後）、commitSha 64 文字以内、note 500 文字以内（rune 数）。一覧は最大 200 件、新しい順。
- 確認した知見: L-001/L-002/L-565（失敗を 0 扱いしない）、L-016/L-022（リンク・読めないファイル）、L-571（古い応答を世代で捨てる）、L-1213（テスト DB の削除リスト）。

---

### Task 1: バックエンド（保存・API）

**Files:**
- Create: `backend/internal/kanban/{code_lines.go,code_lines_migrate.go,code_lines_repo.go,code_lines_handler.go}`
- Create: `backend/internal/kanban/{code_lines_test.go,code_lines_handler_test.go,code_lines_memory_test.go,code_lines_repository_contract_test.go}`
- Modify: `model.go`（`Repository` に `CodeLineRepository` を埋め込む）、`handler.go`（`registerCodeLineRoutes(mux, h)`）、`revision_bump.go`（除外 2 件）、`testdata/routes.golden.txt`、`mysql_test.go`・`project_integration_test.go`（テーブル削除/初期化）、memoryRepo の struct 定義、`backend/cmd/server/migrations.go`・`migrations_test.go`、`database/init/001_schema.sql`

**Interfaces (Produces):**

```go
type CodeLineRecord struct {
	ID, ProjectID            int64     // json: id, projectId
	ProductLines, TestLines  int64     // json: productLines, testLines
	Branch, CommitSha, Note  string    // json: branch, commitSha, note
	CreatedByUserID          int64     // json: createdByUserId
	CreatedByName            string    // json: createdByName
	CreatedAt                time.Time // json: createdAt
}
type CodeLineRecordInput struct {
	ProductLines *int64 `json:"productLines"` // nil は 400
	TestLines    *int64 `json:"testLines"`
	Branch, CommitSha, Note string
}
type PreparedCodeLineInput struct{ ProductLines, TestLines int64; Branch, CommitSha, Note string }
type CodeLineRepository interface {
	ListCodeLineRecords(ctx context.Context, projectID int64) ([]CodeLineRecord, error)
	CreateCodeLineRecord(ctx context.Context, projectID, userID int64, in PreparedCodeLineInput) (CodeLineRecord, error)
	DeleteCodeLineRecord(ctx context.Context, projectID, id int64) error
}
func prepareCodeLineRecordInput(in CodeLineRecordInput) (PreparedCodeLineInput, string)
```

- [ ] **Step 1:** 失敗するテストを書く。検証の表テスト（両行数の nil・-1・0・1e9・1e9+1、branch 空/201、sha 65、note 501）。ハンドラ（401、projectId 欠落/不明、小数 `1.5` と `null` は 400、201、一覧の順と `items: []`、別プロジェクトの DELETE は 404、204）。契約テスト（memory と MySQL。作成→一覧→他プロジェクト削除不可→削除、存在しないプロジェクト/ユーザーは `ErrNotFound`、同時刻は id 降順、201 件で 200 件）。migration は `coverage_migrate_test.go` の形で `code_lines_migrate_test.go`（2 回実行しても成功。`label_test.go` の形で `001_schema.sql` が DDL 定数を含むことも確かめる）と `migrations_test.go` の `startupOrder`。
- [ ] **Step 2:** `cd backend && go test ./...` が未定義で失敗することを確認。
- [ ] **Step 3:** 実装。検証は `coverage.go` の形（branch/sha/note は `NormalizeCoverageBranch` などと同じ規則の関数を `code_lines.go` で共有して呼ぶ）。DDL:

```sql
CREATE TABLE IF NOT EXISTS code_line_records (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 product_lines BIGINT NOT NULL,
 test_lines BIGINT NOT NULL,
 branch VARCHAR(200) NOT NULL,
 commit_sha VARCHAR(64) NOT NULL DEFAULT '',
 note VARCHAR(500) NOT NULL DEFAULT '',
 created_by_user_id BIGINT NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_code_line_records_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 INDEX code_line_records_project_created (project_id, created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci
```

`InitializeCodeLineRecords` は DDL の実行だけ（`IF NOT EXISTS` で冪等。列追加が無いのでロック不要）。create は `coverage_repo.go` と同じトランザクション（`ensureProjectExistsTx` → 表示名 → INSERT → created_at）。handler の本文上限は `decodeWithLimit` で 16 KiB。404 の文言は「コード行数の記録が見つかりません。」。
- [ ] **Step 4:** `go vet ./... && go test ./...` が通る。MySQL が使えれば `KANBAN_TEST_DSN` 付きでも流す。

### Task 2: 数えるスクリプトとアップロード・CI

**Files:**
- Create: `scripts/count-code-lines.mjs`, `scripts/count-code-lines.test.mjs`, `scripts/upload-code-lines-record.mjs`, `scripts/upload-code-lines-record.test.mjs`, `.github/workflows/code-lines-upload.yml`

**Interfaces:**
- Consumes: `POST /api/code-line-records?projectId=`、`scrum-board-upload-cli.mjs` の `die, openSession, parseUploadCli, postRecord, resolveLoginConfig`、`assertSafeTransport`
- Produces: `classifyPath(path: string): 'product' | 'test' | null`、`countLines(text: string): number`、`countCodeLines(dir: string): { root, productLines, testLines, files }`（失敗は throw）

- [ ] **Step 1:** `node:test` で失敗するテスト。`classifyPath` の表（`src/a.ts`=product、`src/a.spec.ts`・`a_test.go`・`tests/x.py`・`AppTests/FooTests.swift`・`testdata/x.go`=test、`node_modules/x.js`・`dist/a.js`・`a.min.js`・`x.pb.go`・`README.md`=null）。判定と除外の規則は設計書の 1 項目ごとに最低 1 ケース（`__tests__`・`e2e`・`spec`・`UITests` のディレクトリ、`*.test.*`、`test_*.py`、`*Test.java`・`*Test.kt`・`*Test.swift`・`*Tests.cs`、`vendor`・`build`・`.angular`、`*.min.css`、`*.generated.*` を含む）。`countLines`（空白のみ行、CRLF、末尾改行なし、空文字=0）。一時 git リポジトリで: 未追跡は数えない、symlink と NUL 入りは数えない、サブディレクトリ指定でもルート全体、対象 0 件は throw、git 外は throw、追跡中なのに作業ツリーに無いファイルは throw。アップロードは `--dry-run` がログインせず JSON を出すこと、detached HEAD で `--branch` 無しはエラー、偽サーバーへの送信本文、平文 HTTP（loopback 以外）の拒否、`CODE_LINES_PROJECT_ID` の参照。`upload-scripts-wiring.test.mjs` の共通一覧には足さない（`COVERAGE_PROJECT_ID` のフォールバックを期待するため）。
- [ ] **Step 2:** `node --test scripts/count-code-lines.test.mjs scripts/upload-code-lines-record.test.mjs` が失敗。
- [ ] **Step 3:** 実装。`git -C <dir> rev-parse --show-toplevel` → `git -C <root> ls-files -z -s`。モード `120000`（symlink）と `160000`（submodule）を除く。`lstat` でも通常ファイルでなければ除く。読み取り失敗はそのまま throw。出力は JSON `{ok, id?, productLines, testLines, files, branch}`。引数の順は、`--dry-run` を `resolveLoginConfig` と `assertSafeTransport` より前に分岐して終了し、送信時は先に git からブランチを解決して（detached HEAD はエラー）`values.branch` に入れてから `resolveLoginConfig(values, { projectIdEnv: ['CODE_LINES_PROJECT_ID'], required: 'branch', die })` を呼ぶ。直接実行の判定は `upload-coverage-record.mjs` の `isDirectRun` と同じ形。ワークフローは `on: push(main) + workflow_dispatch`、`coverage-upload.yml` と同じ pin と権限で、env に `SCRUM_BOARD_BASE_URL`・`SCRUM_BOARD_LOGIN_NAME`・`SCRUM_BOARD_LOGIN_PASSWORD`(secret)・`CODE_LINES_PROJECT_ID` を渡し、どれかが空なら shell で `exit 0`。`CODE_LINES_PROJECT_ID: ${{ vars.CODE_LINES_PROJECT_ID || vars.COVERAGE_PROJECT_ID }}`、`node scripts/upload-code-lines-record.mjs --branch "${GITHUB_REF_NAME}" --commit "${GITHUB_SHA}" --note "ci"`（Go のセットアップ不要、`actions/setup-node` も不要）。
- [ ] **Step 4:** テストが通る。`node scripts/upload-code-lines-record.mjs --dry-run` をこのリポジトリで実行し、数字が妥当か確認。

### Task 3: 画面

**Files:**
- Create: `frontend/src/app/{code-lines.ts,code-lines.html,code-lines.css,code-lines.spec.ts,code-lines-diff.ts,code-lines-diff.spec.ts}`
- Modify: `api-record.ts`, `api.ts`, `app.routes.ts`, `app.html`, `header-menu.ts`, `recent-pages.ts`, `app.spec.ts`, `header-menu.spec.ts`, `api-requests.spec.ts`

**Interfaces:**

```ts
export type CodeLineRecord = { id: number; projectId: number; productLines: number; testLines: number;
  branch: string; commitSha: string; note: string; createdByUserId: number; createdByName: string; createdAt: string };
// api: listCodeLineRecords(projectId) -> {items}, deleteCodeLineRecord(id, projectId)
export type CodeLineRow = CodeLineRecord & { total: number; productDiff: number | null;
  testDiff: number | null; totalDiff: number | null; ratio: number | null };
export function buildCodeLineRows(newestFirst: readonly CodeLineRecord[]): CodeLineRow[];
export function formatDiff(diff: number | null): string; // '+1,200' / '-30' / '±0' / '—'
```

- [ ] **Step 1:** 失敗するテスト。純関数（同じブランチの次に古い記録との差、他ブランチを飛ばす、前が無ければ null、product 0 は ratio null、formatDiff の 4 形）。ページ（一覧と差分の表示、0 件、失敗と再読み込み、削除後に差分が再計算、削除失敗、プロジェクト切り替えで古い応答を捨てる）。一覧系テストに `/code-lines`（「コード行数」、`/perf` の次）と API 2 件を追加。
- [ ] **Step 2:** `cd frontend && npm test` が失敗。
- [ ] **Step 3:** 実装。`coverage.ts` の読み込み・切り替え・削除の世代管理にならい（内訳とグラフは持たない）、`rows = computed(() => buildCodeLineRows(items()))`。見出し eyebrow `CODE LINES`、h1「コード行数」、0 件は「コード行数の記録はまだありません。」とアップロード用スクリプト名。列: 記録日時 / ブランチ / プロダクト / テスト / 合計 / テスト比 / コミット / メモ / 記録者 / 操作。行数セルは `1,234 (+12)`。コミットは先頭 7 文字（`title` に全体）。サイドメニューは `/perf` の直後、折りたたみ時の SVG は `nav-icon-code-lines`（行の形のアイコン）。
- [ ] **Step 4:** `npm test && npm run build` が通る。

### Task 4: 文書

**Files:** Modify `docs/openapi.yaml`（3 操作とスキーマ `CodeLineRecord`・`CodeLineRecordInput`）、`docs/api.md`（revision を進めない一覧）、`README.md`（使い方と CI 変数。226 行付近の「手入力のほか」の古い記述は範囲外なので触らない）

- [ ] **Step 1:** 追記。
- [ ] **Step 2:** `python3 scripts/check-openapi-routes.py` が通る。
