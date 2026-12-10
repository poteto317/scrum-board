# プラン: #306 coverage 一覧 packages 遅延取得

設計: `docs/superpowers/specs/2026-12-10-card306-coverage-list-breakdown-lazy-design.md`

## 注意（知見）

- L-037: 詳細応答は要求 id + detailGeneration で捨てる
- L-203 / 契約: list の `packages:[]` は「未同梱」であり「内訳無し」ではない。有無は `packageCount`
- OpenAPI は handler 変更と同時更新（update-api-doc skill）

## Task 1 — 失敗するテスト（BE）

- [ ] list: 複数 packages を持つ行 → GET list の各 `packages` は `[]`、`packageCount` は件数
- [ ] list: DB が null の行 → `packageCount=0`；DB が `[]` の行 → `packageCount=0`（2 ケース）
- [ ] list repo: 発行 SQL（または Query 引数／カラム）に `packages_json` を結果列として含まない（件数式のみ）
- [ ] GET `/api/coverage-records/{id}?projectId=` 成功 → `packages` フルかつ `packageCount == len(packages)`
- [ ] 他 project / 欠落 id → 404
- [ ] 不正 `packages_json` → 詳細 GET は 5xx（既存 decode 失敗）。一覧では当該行 `packageCount=0`（非対称を固定）
- [ ] create 応答に `packages` と `packageCount=len(packages)`（回帰）

## Task 2 — Repo / model

- [ ] `CoverageRecord` に `PackageCount int \`json:"packageCount"\``
- [ ] `ListCoverageRecords`: `packages_json` を結果列に出さず件数式のみ。`Packages=[]` + `PackageCount`
- [ ] `GetCoverageRecord(ctx, projectID, id)` + Repository interface
- [ ] memory stub: List も `Packages=[]`+`PackageCount`、Create で count セット、Get 実装（handler テストが緑になる対称）
- [ ] create で `PackageCount=len(packages)`

## Task 3 — Handler / OpenAPI

- [ ] `getCoverageRecord` + mux `GET /api/coverage-records/{id}`
- [ ] list ハンドラで nil packages → `[]`、`packageCount` を応答に含める
- [ ] `docs/openapi.yaml`: `packageCount` required、list description（packages 常空・内訳は GET by id）、`GET .../{id}` 追加
- [ ] Done 条件: OpenAPI 本文に `packageCount` と list の「常に空」説明があることを確認（routes チェック＋該当箇所 grep）

## Task 4 — 失敗するテスト（FE）

- [ ] `hasBreakdown` が `packageCount>0` で true（packages 空でも）
- [ ] list 成功後の自動選択で `getCoverageRecord` が呼ばれる
- [ ] 明示 `selectRecord` でも `getCoverageRecord` が呼ばれる（自動選択と分離）
- [ ] project-switch 成功後も ensureBreakdown が走る
- [ ] select 切替で古い詳細がマージされない
- [ ] 詳細未取得中は空内訳パネルを出さない（loading）
- [ ] 詳細失敗で actionError 短文・パネル非表示

## Task 5 — FE 実装

- [ ] `api.getCoverageRecord(id, projectId)`
- [ ] `CoverageRecord.packageCount`
- [ ] `hasBreakdown` / `pickBreakdownRecord` 更新
- [ ] `ensureBreakdown`: ゲートは `packageCount>0 && packages.length===0`。detailGeneration + 要求 id。items へマージ
- [ ] トリガ: list 成功後・project-switch 成功後・`selectRecord`
- [ ] loading / 失敗 UI（actionError・パネル非表示）

## Task 6 — 検証

- [ ] `go test ./internal/kanban/ -count=1`（coverage 関連）
- [ ] FE coverage / coverage-breakdown の vitest
- [ ] `python3 scripts/check-openapi-routes.py`
- [ ] OpenAPI に `packageCount` と list description があることを確認
