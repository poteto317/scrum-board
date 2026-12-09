# カード #299 パフォーマンス計測記録 — 実装プラン

**Goal:** `/perf` ページとサイドメニュー「計測」、`/api/perf-records`、upload スクリプトを追加する（設計: `docs/superpowers/specs/2026-12-09-card299-perf-records-design.md`）。

**Architecture:** coverage_records と同型の縦スライス（model/normalize → migrate/repo/memory → handler/routes → OpenAPI/checker → FE page/nav → upload script）。feature 段階ではコミットしない。

**知見:** L-040, L-001, L-044, L-002, L-901, L-934, L-974, L-968, L-1452, L-029, L-653

## Task 0: 範囲外の起票（実装前・済ならスキップ）

- [x] 推移グラフ・比較 UI / GHA 定期計測 / samples 遅延取得を同プロジェクト Todo に起票（#309 / #310 / #311）

## Task 1: バックエンド型・正規化・永続化

Files:

- `backend/internal/kanban/perf.go`（新規: 定数、`PerfSample` / `PerfRecord` / `PerfRecordInput` / `PreparedPerfInput`、`preparePerfRecordInput`）
- `backend/internal/kanban/perf_test.go`（境界テスト）
- `backend/internal/kanban/perf_migrate.go` + test
- `backend/internal/kanban/perf_repo.go`（`ListPerfRecords` / `CreatePerfRecord` / `DeletePerfRecord`）+ memory 実装
- `backend/internal/kanban/model.go`（Repository に上記 3 メソッドを追加）
- `database/init/001_schema.sql` に `perf_records`
- `backend/cmd/server/main.go` で `InitializePerfRecords`

- [ ] DDL: `project_id` FK **ON DELETE CASCADE**、INDEX `(project_id, created_at DESC, id DESC)`、`samples_json` JSON NOT NULL
- [ ] `label`/`path`: trim 後 1〜上限。空白のみ 400。`method`: trim 後空は省略。`note`/`source` 空は **JSON null**（DB NULL）
- [ ] `samples` 1〜100。`medianMs` 整数 0〜600000。任意 `p95Ms`/`ttfbMs`/`bytes`/`gzipBytes` は **ポインタ／省略可**（`0` と省略を区別。送ったら範囲チェック）
- [ ] List は `project_id` 絞り `created_at DESC, id DESC` LIMIT 200（保存件数の自動削除なし）
- [ ] Create 応答: `id`, `projectId`, `label`, `note`, `source`, `samples`, `createdAt`, `createdByUserId`, `createdByName`
- [ ] `go test ./internal/kanban/ -count=1`（perf 関連）成功

## Task 2: HTTP ハンドラ・配線・OpenAPI

Files:

- `backend/internal/kanban/perf_handler.go` + tests
- `backend/internal/kanban/handler.go`（ルート。EXEMPT にしない。COOKIE_ONLY にしない＝coverage と同 security）
- `docs/openapi.yaml`
- `scripts/check-openapi-routes.py`（coverage と同じ期待 security。追加パスを登録）

- [ ] `GET/POST /api/perf-records?projectId=`、`DELETE /api/perf-records/{id}?projectId=`
- [ ] テスト: 401、projectId 必須 400、存在しない project 404、バリデーション 400、201/200/204、**他プロジェクトの記録が list に混ざらない・他プロジェクト id の DELETE は 404**
- [ ] create body 上限 256KiB
- [ ] OpenAPI: 成功ステータス・requestBody・schemas を実装一致（L-968/L-974）
- [ ] `python3 scripts/check-openapi-routes.py` 成功

## Task 3: フロントエンド（ページ・ナビ）

Files:

- `frontend/src/app/perf.ts` / `.html` / `.css` / `.spec.ts`
- `frontend/src/app/api.ts`
- `frontend/src/app/app.routes.ts`（`path: 'perf'`, `canActivate: [authGuard]`, lazy `PerfPage`）
- `frontend/src/app/app.html` / `app.spec.ts`
- `frontend/src/app/header-menu.ts` / `.spec.ts`（`/perf` → `'board'`）

- [ ] `<app-active-project-context />` を置く
- [ ] 手動追加フォーム無し。loading / error / ready-empty 分離（L-002）
- [ ] 一覧列: 記録日時・label・sample 件数・source・note・記録者・削除
- [ ] samples: **行展開のみ**。展開列 path / medianMs / method / p95Ms / ttfbMs / bytes / gzipBytes
- [ ] Api: `listPerfRecords(projectId)` / `deletePerfRecord(id, projectId)`（POST は FE から呼ばない）
- [ ] プロジェクト切替再取得 + endSwitch（L-040）。削除は世代・busy ガード（L-653）。**204 成功後だけ一覧から外し、失敗時は行を残す（L-001）**
- [ ] サイドバー「計測」、`routerLink="/perf"`
- [ ] テスト断言: ルート+authGuard、ナビ文言「計測」、フォーム非表示、一覧と展開、切替で `listPerfRecords` 再呼出、削除失敗で件数維持
- [ ] 検証コマンド（coverage 同型）:

```sh
cd frontend && npx ng test --watch=false --browsers=ChromeHeadless \
  --include='**/perf.spec.ts' --include='**/app.spec.ts' --include='**/header-menu.spec.ts'
```

## Task 4: upload スクリプト

Files:

- `scripts/upload-perf-record.mjs`（`--file` 必須。`--project-id` または `COVERAGE_PROJECT_ID`/`PERF_PROJECT_ID` 必須。認証は `upload-coverage-record.mjs` 同型）
- `scripts/upload-perf-record.test.mjs`（`--help`、秘密非出力、正常系のリクエスト組み立てまたはモック POST）
- README に短い使い方 1 段落

- [ ] `POST /api/perf-records?projectId=` に `--file` JSON を送る
- [ ] 秘密をログに出さない（L-029）
- [ ] `node scripts/upload-perf-record.mjs --help`
- [ ] 正常系テストが通る

## 検証（全体）

```sh
cd backend && go test ./internal/kanban/ -count=1
cd ../frontend && npx ng test --watch=false --browsers=ChromeHeadless \
  --include='**/perf.spec.ts' --include='**/app.spec.ts' --include='**/header-menu.spec.ts'
python3 scripts/check-openapi-routes.py
node --test scripts/upload-perf-record.test.mjs
```
