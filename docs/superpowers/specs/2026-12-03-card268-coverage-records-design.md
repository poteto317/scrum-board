# カード #268 テストカバレッジ記録ページ（左サイドメニュー・プロジェクトごと）設計

## 背景

左サイドメニューから、プロジェクトごとにテストカバレッジを手入力で記録・一覧するページが欲しい。既存の製品機能にはカバレッジ記録 UI/API は無い（#239 は Go cover を PR に載せる設計のみ）。

## カードを閉じる条件

1. 左サイドメニューに「カバレッジ」があり、`/coverage` へ遷移する（アーカイブ・繰り返しと同列）。
2. 記録は **現在のアクティブプロジェクト** にだけ紐づく（プロジェクト切替で一覧が入れ替わる。URL に `/projects/:id` は設けない。既存の `ProjectSession.activeId` パターン）。
3. ログイン済みでそのプロジェクトを閲覧できるユーザーが一覧できる。同じユーザーが記録の追加と削除ができる（編集は今回しない。直すときは消して入れ直す）。
4. 1 件の記録は少なくとも: カバー率（％）、対象ブランチ、コミット（任意）、メモ（任意）、記録日時、記録者。
5. OpenAPI とマイグレーション・テストがある。

## 決めたこと（推奨採用）

| 項目 | 決定 |
|---|---|
| メニュー名 | 「カバレッジ」 |
| URL | `/coverage`（クエリ `?project=` は既存深リンク方針に合わせ任意対応はしない。プロジェクト切替はヘッダー） |
| カバー率 | 全体 1 つ。`0`〜`100`、小数第 1 位まで（内部は `DECIMAL(4,1)` または百分率×10 の整数。実装は `float64` で丸め） |
| ブランチ | 必須。最大 200 文字 |
| コミット | 任意。SHA など最大 64 文字（空可） |
| メモ | 任意。最大 500 文字 |
| 記録日時 | サーバが `created_at`（UTC）を付与。クライアント指定なし |
| 記録者 | セッションのユーザー ID。表示は displayName |
| 権限 | プロジェクトを閲覧できるログインユーザーが list/create/delete。管理者以外でプロジェクト外は 404/403（既存の project アクセス判定に揃える） |
| 一覧順 | 新しい記録が上（`created_at DESC, id DESC`） |
| 上限 | 一覧は直近 200 件まで（ページングなし。超えたら古いものは残るが UI は 200） |

## API

サイドバー同型（アーカイブ等）に合わせ、**クエリ `projectId`** を使う（`/api/projects/{id}/…` ネストは使わない）。

- `GET /api/coverage-records?projectId={id}` → `{ items: CoverageRecord[] }`
- `POST /api/coverage-records?projectId={id}` 本文 `{ percent, branch, commitSha?, note? }` → 201 + record
- `DELETE /api/coverage-records/{id}?projectId={id}` → 204

`CoverageRecord`: `id, projectId, percent, branch, commitSha, note, createdByUserId, createdByName, createdAt`

存在しないプロジェクトは既存どおり **404**（`failProject` 系）。

## データ

テーブル `coverage_records`（`project_id` FK **ON DELETE CASCADE**、index `(project_id, created_at DESC)`）。マイグレーションは既存の `*_migrate.go` 流儀（`recurring_rules` と同型）。

## UI

- `CoveragePage`（Angular standalone、`authGuard`）。`<app-active-project-context />` を置く。
- プロジェクト切替: `bindProjectSwitchReload` + `reloadForProjectSwitch` / `loadGeneration` / 応答後 `projectSession.endSwitch()`（アーカイブ同型。L-040）。
- 上部に追加フォーム（％・ブランチ・コミット・メモ・追加ボタン）。一覧テーブルに削除。
- **busy / saving:** 追加・削除中はボタン無効（連打防止。L-653）。プロジェクト切替中（`projectSwitching`）も追加・削除不可。
- **mutate の世代:** POST/DELETE にも `actionGeneration`（または同等）を使い、切替後に戻った応答で一覧を汚さない（L-040）。
- サイドバー: `app.html` にリンク追加、`app.spec` の期待一覧を更新。`app.routes.ts` に lazy route。
- `header-menu.ts` の `resolvePageKind` に `/coverage` を追加（`'board'`）。`header-menu.spec.ts` も更新。

## 知見

- L-040: 切替 reload + mutate 世代 + endSwitch
- L-001 / L-044: 成功応答後だけ一覧を更新。境界（percent 0/100、空 branch）で拒否
- L-002: 空一覧は成功の空配列（エラーと混同しない）
- L-901: list/create/delete とも同じプロジェクト閲覧判定
- L-653 / L-408: 追加連打・削除確認または即削除＋ busy
- L-934: クエリ名は `projectId`

## 範囲外（起票済み）

- CI / 自動アップロード → #281
- 推移グラフ・パッケージ別内訳 → #282
- 記録のインプレース編集、カバレッジファイルのアップロード解析

## 起動・OpenAPI

- `coverage_records` の `Initialize*` を `cmd/server/main.go` に登録。
- `docs/openapi.yaml` を更新（`update-api-doc` skill）。

## テスト

- migrate / repo: プロジェクト分離、一覧順、上限、percent 境界
- handler: 認証・他プロジェクト・バリデーション
- frontend: `app.spec` メニュー、`resolvePageKind('/coverage')`、route+authGuard（`archive.spec` 同型）、フォーム送信で API を呼ぶ
