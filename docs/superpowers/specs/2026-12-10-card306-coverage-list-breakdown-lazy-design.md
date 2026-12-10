# 設計: #306 coverage 一覧から packages 一括返却を外し、選択時に遅延取得する

## 背景

`GET /api/coverage-records?projectId=` は直近 200 件（`coverageListLimit`）すべてについて `packages_json` をデコードし、各行の `packages`（最大 500）を返す。CoveragePage のグラフとテーブルはサマリーだけを使い、内訳パネルは `pickBreakdownRecord` が選んだ **1 件**を見る（明示選択が無いときは `hasBreakdown` な最新行を自動選択する）。登録が増えると最大 200×500 の JSON が `/coverage` 開くたびに DB→Go→クライアントへ流れ重い。

## 受け入れ条件

1. 一覧 API は全行の `packages` 配列をデコード・返却しない（`packages_json` 列自体を SELECT しない）。
2. 一覧は内訳件数 `packageCount` を返す（空／null／`[]` は 0）。
3. 行選択（および自動選択の対象）で詳細 API から内訳を取得し、取得完了後にだけパネルへ出す。
4. 下記テスト観点を BE / FE で固定する。

### テスト観点

- 一覧: 各行 `packages` は常に `[]`、`packageCount` が DB 件数と一致（null / `[]` / 複数件）
- 一覧クエリが `packages_json` を SELECT しない（repo テストまたは SQL 検証）
- 詳細 GET: 存在する id+project → `packages` フル・`packageCount` 一致；他プロジェクト／欠落 → 404
- 不正 `packages_json` の詳細は既存 decode 失敗扱い（5xx）。一覧の件数式が読めない行は `packageCount=0`（詳細で初めて失敗しうる非対称を許容し文書化）
- FE: `hasBreakdown` が `packageCount>0` で一覧行を内訳ありと判定
- FE: list 成功後の自動選択対象と明示 `selectRecord` の両方で詳細 GET が走る
- FE: 選択 A→B で A の遅延応答が B にマージされない（要求 id + detailGeneration）
- FE: 詳細未取得中はパネルに空内訳を出さない（loading または非表示）
- create 応答は現状どおり `packages` 付きフル（回帰）

## 決めたこと

### API 契約（list / detail / create）

| 面 | `packages` | `packageCount` |
| --- | --- | --- |
| 一覧 GET | 常に `[]`（キーは残す。省略しない＝クライアントの必須キー扱いを壊さない） | 必須・非負。内訳の有無はこれだけを見る |
| 詳細 GET | フル配列（最大 500） | 必須・`len(packages)` と同値 |
| 作成 POST 応答 | フル配列（現状どおり） | 必須・`len(packages)` と同値 |

OpenAPI は共通 `CoverageRecord` に `packageCount` を足し、一覧 operation の description で「list では `packages` は常に空。内訳は GET by id」と明記する。list 専用 schema は作らない（差分最小化。意味の差は上表と description）。

代替で棄てた案: (a) 直近 N 件だけ packages 同梱 → まだ重い／契約が行ごとに揺れる。(b) list で `packages` キー省略 → 既存 FE の `packages?.length` と OpenAPI required を広く壊す。(c) list 専用 DTO 型 → 今回のスコープでは過剰。

### バックエンド

- `ListCoverageRecords`: `packages_json` を SELECT しない。件数は SQL の式（例: `COALESCE(JSON_LENGTH(packages_json), 0)`。空文字・`'null'` は 0 になるよう式を組む）。応答は `Packages: []` + `PackageCount`。
- 新設 `GetCoverageRecord(ctx, projectID, id)` と `GET /api/coverage-records/{id}?projectId=`。DELETE と同型の path id / project スコープ / 404 文言。decode は既存 `decodeCoveragePackagesJSON` + legacy kind を再利用。
- `CoverageRecord` に `PackageCount int`（`json:"packageCount"`）を追加。create でもセットする。

### フロントエンド

- `hasBreakdown(record)`: `(record.packageCount ?? 0) > 0 || (record.packages?.length ?? 0) > 0`。
- 詳細キャッシュ方針: **items 行へ packages / packageCount をマージ**（別 Map キャッシュは持たない）。
- `ensureBreakdown(id)`（名称任意）: 対象行が `packageCount>0` かつ `packages.length===0` のときだけ GET。`detailGeneration` を進め、応答時に **要求した id と世代**が現行と一致するときだけマージ。
- トリガ: (1) list / project-switch 成功後に `pickBreakdownRecord` 相当の対象 id へ `ensureBreakdown`。(2) `selectRecord(id)` でも同じ。
- 詳細未取得中: `breakdownLoading`（または id 付き busy）。パネルは loading 表示、空の kind 一覧は出さない。失敗時は `actionError` 系で短文、パネルは出さない。
- グラフ・テーブルは一覧サマリーのみ（現状どおり）。

## 対象外

- perf-records の samples 遅延（#311）
- 一覧のページング変更・limit 変更
- `packages_json` スキーマ移行や別テーブル化
- 作成時の 500 件上限の変更
- 不正 JSON の一覧時点での検知・修復
