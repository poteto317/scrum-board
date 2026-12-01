# スプリント作成 期間・終了日・週次（#247）Implementation Plan

> **For agentic workers:** 設計書 `docs/superpowers/specs/2026-12-02-card247-sprint-create-duration-design.md` に従う。各 Task は **失敗テスト → 実装 → 緑**。コミットは `/commit-ja` まで作らない。

**Goal:** 作成 UI で 1〜4 週／カスタム終了日／期限なし週次を選べ、サーバは `end_date` NULL 可・週次ルール・`run-weekly` を提供する。

**Architecture:** migrate → create/`weekly` upsert → ルール GET/PATCH → `run-weekly`（Asia/Tokyo）→ UI → OpenAPI。

**Tech stack:** Go/MySQL、Angular、scheduler token、`*_test.go` / `sprints.spec.ts`、`docs/openapi.yaml`。

### Task 1 — migrate + モデル
- [ ] RED: migrate 後に既存スプリント行の id/dates 不変（L-456）、`end_date` NULL 挿入可
- [ ] `sprint_migrate.go`: NULL 可、`weekly_rule_id`、`sprint_weekly_rules`
- [ ] `Sprint` JSON: `endDate` string \| null
- [ ] GREEN: `sprint_migrate_test.go`

### Task 2 — POST create + weekly（前提: Task1）
- [ ] RED: `sprint_handler_test.go` — 期限あり OK；`weekly` 無し + end null → 400；`weekly:true` でルール＋第1回（base 水曜→次日曜、end null）；再 POST は upsert でルール1件のまま；期限あり activate/complete 退行（L-062）
- [ ] 実装: 検証→DB（L-930）。upsert は project のルール行を1本化
- [ ] GREEN

### Task 3 — ルール GET/PATCH（前提: Task2）
- [ ] RED: GET `?projectId=`；PATCH enabled false；他 PJ id → 404（L-934）。handler は検証先行（L-930）
- [ ] GREEN

### Task 4 — run-weekly（前提: Task2）
- [ ] RED: clock 注入。Tokyo 非日曜 → 件数不変；日曜 → +1；再実行 → 増えない（L-590: 期待件数をテスト名／コメントに固定）
- [ ] `POST /api/sprints/run-weekly` + scheduler auth
- [ ] GREEN: 実行コマンド例 `go test ./internal/kanban/ -count=1 -run Weekly`

### Task 5 — 作成 UI（前提: Task2–3）
- [ ] RED: `sprints.spec.ts` — 2週で end 計算引数；カスタム；`weekly:true`；作成中 disabled（L-001）
- [ ] 期間 select、1〜4 は end readonly
- [ ] GREEN

### Task 6 — 一覧ルール＋OpenAPI（前提: Task3–5）
- [ ] RED: 無効化失敗で表示維持（L-001）；activate/complete UI 退行スモーク
- [ ] `docs/openapi.yaml`（update-api-doc）
- [ ] GREEN: 関連 test
