# ロードマップ → draw-my-map 連携（エクスポート）設計

## 背景

#194 / #200 で scrum-board 上にロードマップ（ノード・PBI・座標・親子・依存線）が揃った。カード #201 の題は「連携・移行」だが、**今回スコープは一方向の書き出し（エクスポート）のみ**。ライブ同期はしない。

## 決めたこと

設計確認の推奨案を採用（2026-11-30。キュー継続のため未回答は推奨案採用）。仕様レビュー第 1 周の指摘も反映。

### 方針（推奨案 A: 一方向エクスポート）

| 項目 | 決定 |
|--|--|
| 方向 | **scrum-board → draw-my-map のみ**（一方向） |
| 形式 | draw-my-map **MapDocumentV3** JSON（`version: 3`, `layoutMode: "manual"`）を **HTTP 応答ボディそのもの**にする（専用ラッパ無し） |
| 配送 | `GET /api/roadmap-export?projectId=`。画面からダウンロード |
| 同期 | **ライブ同期・Webhook・draw-my-map API 呼び出しはしない** |
| 逆方向 | draw-my-map → scrum-board は **今回やらない** |
| 権限 | #194 と同じ（認証必須・ログイン済み） |

### 対応表

| scrum-board | draw-my-map |
|--|--|
| ノード `id` | `nodes[].id`（数値のまま） |
| `title` | `label` |
| `canvasX` / `canvasY` | `x` / `y`（未設定は 0） |
| `parentId` | `parentId`（**常にキーを出す**。ルートは `null`） |
| 固定 | `width: 180`, `height: 72`, `importance: "medium"` |
| `description` | **捨てる**（やらないことへ） |
| PBI + status | `note`（下記フォーマット）。ACL 不可視 PBI は行に出さない |
| `roadmap_node_edges` | `relations[]`（下記） |
| `verifiedAt` | status が verified のときだけ note 末尾に 1 行 `verifiedAt: <RFC3339 UTC>` |

**note フォーマット（固定）**

```
status: <incomplete|items_done|verified>
#<number> <title> (<columnName>)
…
verifiedAt: 2026-11-30T06:00:00Z   ← verified のときだけ最終行
```

- 1 行目は常に `status: …`
- PBI 行は `items[]` の出現順。`columnName` は API の値をそのまま括弧に入れる
- PBI 0 件なら status 行のみ（verifiedAt 行は条件付き）

**relations**

- `fromId` = `fromNodeId`, `toId` = `toNodeId`（向き保持）
- `kind: "dependency"`, `directed: true`
- エッジは `(fromNodeId, toNodeId)` 昇順で並べ、`id` は `max(全 node.id)+1` から **連番で +1**

複数ルート可（仮想ルートは作らない）。

### API

| Method | Path | 概要 |
|--|--|--|
| GET | `/api/roadmap-export?projectId=` | MapDocumentV3 JSON 本体。`Content-Type: application/json`。`Content-Disposition: attachment; filename="roadmap-{projectId}-{YYYYMMDD}.json"`（日付は **UTC** の `YYYYMMDD`） |

- 認証必須（`withSessionAuth`。未認証 401 を Handler 試験で固定。L-901）
- `projectId` 省略 400、不存在 404
- OpenAPI に追加（応答スキーマは MapDocumentV3 相当の説明）
- note 用の PBI 集合は **GET `/api/roadmap-nodes` と同じ enrich（CanView）結果**を使う（別経路で生タイトルを載せない）

### 画面

- `/roadmap` に「draw-my-map 用に書き出す」ボタン
- クリックで API 取得 → ブラウザダウンロード
- 失敗時は `actionError`。プロジェクト切替中は無効。**ダウンロード in-flight 中に世代が進んだら結果を破棄**（L-040、FE 試験で固定）

### やらないこと

- draw-my-map リポジトリへのコード変更
- 双方向同期・定期同期・OAuth
- Freemind / XMind / OPML
- ノード `description` のマップ反映
- エクスポート後に scrum-board データを消すフロー

### 受け入れ条件

1. 認証ユーザーが MapDocumentV3 JSON をダウンロードできる
2. 座標・親子（`parentId: null` 含む）・依存線が反映される
3. 閲覧不可 PBI のタイトルが note に出ない
4. 未認証は 401
5. 構造スナップショット試験で `version` / `layoutMode` / nodes / relations 形を固定（draw-my-map 実機 E2E は手動）

## 実装分割

1. 純関数 `BuildDrawMyMapDocument(nodes, edges)` + 単体試験
2. GET `/api/roadmap-export` + Handler 試験（401/400/404・ACL）
3. OpenAPI
4. FE ダウンロード + spec（切替中無効）

## 知見

| ID | 守ること |
|--|--|
| L-901 | export を session 認証に載せ、401 試験。note は一覧 enrich と同じ ACL |
| L-040 | 切替中ボタン無効 + in-flight 応答の世代破棄を試験 |
