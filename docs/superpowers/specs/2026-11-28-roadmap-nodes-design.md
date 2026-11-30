# ロードマップ（ノード ↔ PBI・完了色）設計

## 背景

プロジェクトの機能ノードを一覧し、各ノードに必要な PBI（アイテム）を紐付ける。紐づく PBI の完了状況と、人手の動作確認によりノードを色分けする。

将来は draw-my-map 側でロードマップを管理する想定のため、本リポジトリでは **最小 MVP** に留める（キャンバス・依存線・自由配置・親子は作らない）。

## 決めたこと

ユーザー確認で方針 A を採用（2026-11-28）。

### スコープ

| 項目 | 決定 |
|--|--|
| 単位 | **プロジェクト単位**。ロードマップはノード一覧がその実体（プロジェクトに複数ロードマップは持たない） |
| 見せ方 | **フラット一覧**（縦リスト）。自由配置・グラフ線・浅い階層はしない |
| 権限 | ログイン済みなら **誰でも** 閲覧・編集（ノード CRUD・紐付け・動作確認） |
| 紐付け | ノード ↔ 同一プロジェクトのアイテム（公開番号）。1 アイテムが複数ノードに付くことは **許容** |
| 完了の定義 | 列名 **`Done` のみ**（大文字小文字は既存列名比較に合わせる）。**Close は未完了**（`isFinishedColumnName` は流用しない） |
| 紐付け 0 件 | 常に **未完了** |
| ゴミ箱・アーカイブ | 紐付け行は残すが、状態計算では **生存アイテムのみ**（`deleted_at`/`archived_at` ありは未完了側に数える＝「すべて Done」に含めない） |
| 移行 | draw-my-map 連携・エクスポートは **今回やらない** |

### 表示状態（永続化しない／都度計算）

| 状態 | `status` | 条件 | 色の意図 |
|--|--|--|--|
| 未完了 | `incomplete` | 紐付け 0、または Done 以外の PBI がある | ニュートラル／薄い警告 |
| PBI完了 | `items_done` | 1 件以上あり、すべて Done、かつ未確認 | 進行中（青系など） |
| 動作確認済み | `verified` | 上記 + `verified_at` あり | 完了（緑系など） |

### 動作確認と自動フォールバック

- 人が「動作確認する」を実行すると `verified_at` をセット（前提: すべて Done。でなければ **409**）
- 確認の明示解除（DELETE verify）は任意で用意する
- **自動で落とす**（採用）: 「生存かつ Done の集合」が崩れたら `verified_at` をクリア。対象経路: 紐付け変更、**列をまたぐ**移動（status PATCH / item PATCH の columnId / 列間 reorder。**同一列内の order のみは対象外**）、アーカイブ／ゴミ箱／復元／永久削除。実装は repo の「Done 集合が変わりうる操作の成功後」に共通再評価
- アイテム論理削除・永久削除時: 紐付け行を削除し、残ノードで verified を再評価

### データモデル

テーブルは起動時 `CREATE TABLE IF NOT EXISTS`。あわせて `database/init/001_schema.sql`・MySQL 試験の `Initialize*` / DROP 一覧（**子→親**: `roadmap_node_items` → `roadmap_nodes`、`items` より前）を同変更で更新（L-1213）。

**`roadmap_nodes`**

- `id` BIGINT PK AI
- `project_id` BIGINT NOT NULL（INDEX）
- `title` VARCHAR(200) NOT NULL
- `description` TEXT NULL（上限はアプリで。0〜10000 程度）
- `position` INT NOT NULL DEFAULT 0
- `verified_at` DATETIME(6) NULL
- `created_at` / `updated_at` DATETIME(6)

**`roadmap_node_items`**

- `node_id` BIGINT NOT NULL
- `item_id` BIGINT NOT NULL（内部 ID。API 入出力は公開番号）
- PRIMARY KEY または UNIQUE `(node_id, item_id)`
- INDEX `(item_id)`（status 変更時の逆引き用）

プロジェクト削除時は `DeleteProject` の TX 内で、既存の `item_templates` 削除と同型に両テーブルを掃除（孤児を残さない。L-1298 の「削除可否の件数チェック」とは別作業）。

### API

いずれも認証必須。`projectId` クエリ必須（省略 400、存在しない 404）。

| Method | Path | 概要 |
|--|--|--|
| GET | `/api/roadmap-nodes?projectId=` | 一覧。各ノードに `items[]`（`number`, `title`, **`columnName`**＝JOIN）と計算済み `status`。**閲覧不可（ACL）の item は `items[]` に出さず**、状態計算にも **未完了側**として数える（マスクで title を出さない） |
| POST | `/api/roadmap-nodes?projectId=` | `{ title, description? }` → 201 |
| PATCH | `/api/roadmap-nodes/{id}?projectId=` | title / description / position（未知キー 400） |
| DELETE | `/api/roadmap-nodes/{id}?projectId=` | 204。紐付け行も削除 |
| PUT | `/api/roadmap-nodes/{id}/items?projectId=` | `{ itemNumbers: number[] }` **置換**。他 project・ゴミ箱・アーカイブ・欠番は **400** |
| POST | `/api/roadmap-nodes/{id}/verify?projectId=` | 動作確認。前提未達は 409 |
| DELETE | `/api/roadmap-nodes/{id}/verify?projectId=` | 確認解除 |

OpenAPI を同変更で更新する。

### 画面

- ルート `/roadmap`（`authGuard`）。サイドナビに追加
- **ProjectSession の active project** を `projectId` に使い、切替時は世代ガードで一覧を再読込（backlog と同型）
- 縦リスト: 色帯 + タイトル + 状態ラベル + 紐づく PBI チップ（ACL で見えない番号はチップに出さない）
- 操作: 追加 / 編集 / 削除 / 並べ替え（position）/ PBI 紐付け / 「動作確認する」（`items_done` のときだけ活性）
- PBI チップ → 既存 `/items/:number`

### やらないこと（今回）

- 自由配置・依存線・親子階層・キャンバス
- draw-my-map 連携／移行エクスポート
- 公開 URL、管理者限定への権限分割
- ノード単位の担当者・期限・マイルストーン期日

## 受け入れ条件

1. プロジェクトのロードマップページでノードを追加・編集・削除・並べ替えできる
2. ノードに同一プロジェクトの PBI を紐付け／外せる
3. 状態が色とラベルで分かる（未完了 / PBI完了 / 動作確認済み）
4. 紐づく PBI がすべて Done のときだけ「動作確認」できる
5. Done 以外に戻す／未完了 PBI を足すと、動作確認済みが自動で外れる
6. ログイン済みメンバーなら編集可能

## 実装分割（Scrumboard）

1. ノードの永続化と CRUD API
2. PBI 紐付け API
3. 状態計算と動作確認（status 連動の verified クリア含む）
4. 一覧 UI（`/roadmap`・ナビ・色分け・操作）
5. プロジェクト削除時のノード掃除（**初回必須**・item_templates と同型）

## テスト方針（概要）

- Handler: CRUD、紐付けの project 境界、verify の 200/409、status 変更後の verified クリア
- FE: 状態ラベル／ボタン活性、紐付け・確認の操作経路
- MySQL テストの DROP 一覧に新テーブルを足す（L-1213）
