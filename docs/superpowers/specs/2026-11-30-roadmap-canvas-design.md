# ロードマップ（キャンバス配置・依存線・親子）設計

## 背景

#194 でプロジェクト単位のフラット一覧・PBI 紐付け・完了色が入った。カード #200 は「自由配置・依存線・浅い親子」を後続として切り出したもの。最終的なキャンバス体験は draw-my-map へ寄せる想定だが、移行までの間に本リポジトリで最小のキャンバス操作を用意する。

## 決めたこと

設計確認の推奨案を採用（2026-11-30。キュー継続のため未回答は推奨案採用）。仕様レビュー第 1 周の指摘も反映。

### 方針（推奨案 B）

| 項目 | 決定 |
|--|--|
| 方針 | **簡易キャンバス**を `/roadmap` に追加（一覧は残す） |
| 永続化 | ノードに `canvasX` / `canvasY` / 任意の `parentId`。依存は表 **`roadmap_node_edges`**（REST は `/api/roadmap-edges`） |
| 親子 | **1 段のみ**（親の親は拒否）。完了状態の継承はしない。**折りたたみ UI は今回やらない**。親子はデータ・編集モーダル・一覧の親タイトル表示・キャンバス上の軽い視覚ヒント |
| 依存線 | 有向エッジ（from → to）。自己ループ・重複禁止。循環は **許可**（MVP では検出しない） |
| 一覧 | 既存の縦リストを **既定ビュー**。キャンバスはトグルで切替。一覧行に親タイトルを小さく表示（編集はモーダル） |
| 権限 | #194 と同じ（ログイン済みなら編集可） |
| やらない | ズーム／ミニマップ、自動レイアウト、折りたたみ、draw-my-map 同期（#201）、公開 URL（#202）、マイルストーン |

### データモデル

**`roadmap_nodes` に追加**

- `canvas_x` INT NOT NULL DEFAULT 0
- `canvas_y` INT NOT NULL DEFAULT 0
- `parent_id` BIGINT NULL（同 project の別ノード。自己参照禁止。親が既に親を持つ場合は 400）

起動時 migrate と `database/init/001_schema.sql`・MySQL DROP 一覧を同変更で更新（L-1213）。DROP 順は子→親: **`roadmap_node_edges` → `roadmap_node_items` → `roadmap_nodes`**（`items` より前）。

`main.go` の Initialize 呼び出しと `mysql_test.go` の Initialize*/DROP/`boot()` を同差分で確認する（L-1213）。

**`roadmap_node_edges`**

- `id` BIGINT PK AI
- `project_id` BIGINT NOT NULL
- `from_node_id` / `to_node_id` BIGINT NOT NULL
- UNIQUE `(from_node_id, to_node_id)`
- INDEX `(project_id)` / `(to_node_id)`
- `DeleteProject` の **TX 内**および **ノード DELETE** で当該ノードを端点とする行を削除。memoryRepo も同型（L-1298）
- **親ノード DELETE**: 子の `parent_id` を **NULL にクリア**してから親を消す（削除拒否はしない）

### API

いずれも認証必須（`withSessionAuth`。未認証 401。L-901）。`projectId` クエリ必須（省略 400、存在しない 404）。#194 と同型。Handler 試験で edges の 401 を固定する。

既存ノードの GET 一覧／単体応答の `RoadmapNode` に **`canvasX` / `canvasY` / `parentId`（nullable）** を追加。PATCH でも同フィールドを更新可（未知キー 400）。

| Method | Path | 概要 |
|--|--|--|
| GET | `/api/roadmap-edges?projectId=` | `{ edges: [{ id, fromNodeId, toNodeId }] }` |
| PUT | `/api/roadmap-edges?projectId=` | `{ edges: [{ fromNodeId, toNodeId }] }` **置換**。空配列は **全消去を許可**。他 project・欠番・自己ループ・重複は **400** |

OpenAPI を同変更で更新。エッジはノード一覧と別 GET（N+1 回避）。

### 画面

- `/roadmap` に「一覧 / キャンバス」切替
- キャンバス: パン可能な平面、ノード矩形（既存の状態色）、依存線（SVG）、ドラッグで座標 PATCH（デバウンス）
- **エッジ作成 UI**: from/to を順にクリックして追加（「線を引く」ドラッグジェスチャは今回やらない）
- 親子: 編集モーダルで親を選択（なし可）。キャンバス上は親 ID がある子に軽い枠色差のみ
- ProjectSession・世代ガードは #194 と同型（L-040）。座標デバウンス PATCH は適用前に世代照合し、プロジェクト切替で in-flight を破棄する（FE 試験で固定）

### 受け入れ条件

1. キャンバスでノードをドラッグすると座標が永続化し、再読込後も位置が残る
2. 依存線を追加・削除（空 PUT 含む）でき、再読込後も残る。自己ループは 400
3. 親を 1 段まで設定でき、2 段目は 400。親削除後、子の `parentId` は null
4. ノード削除でそのノードを端点とする edges が消える
5. 一覧ビューの既存 CRUD・PBI・verify 動作は退行しない
6. プロジェクト削除で nodes / items 紐付け / edges が消える

## 実装分割

1. DDL・migrate・model（座標・parent・edges）+ MySQL DROP/Initialize 更新
2. API（ノード GET/PATCH 拡張・edges GET/PUT・削除時掃除）+ Handler / memory 試験
3. FE キャンバス UI + 一覧トグル + 試験
4. OpenAPI

## テスト方針（概要）

- Handler: 座標/parent PATCH、parent 2 段 400、親削除後の parent クリア、edges 置換・空配列・自己ループ 400、ノード削除で edge 消滅、DeleteProject で edge 消滅
- FE: ビュー切替、ドラッグ後の PATCH、from/to エッジ追加、一覧退行（verify 活性など）
- MySQL: DROP 順と Initialize* に `roadmap_node_edges` を含める（L-1213）

## 知見

- L-1213 Initialize/DROP
- L-1298 DeleteProject TX 孤児掃除（edges 含む）
- L-040 世代ガード
- L-901 副経路認証
