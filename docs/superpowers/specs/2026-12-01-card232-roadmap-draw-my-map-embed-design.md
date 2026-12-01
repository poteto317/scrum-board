# #232 ロードマップ削除 + draw-my-map 埋込 — 設計

## 背景

既存のロードマップ（ノード／エッジ編集 UI）は品質が低く継続改善しない。代わりに draw-my-map のマップを Scrum Board の「ロードマップ」枠に埋め込む。

## 決めたこと（推奨採用）

| 項目 | 決定 |
| --- | --- |
| 置き換え | `/roadmap`・ナビ「ロードマップ」は残す。中身は draw-my-map の埋込 |
| 連携 URL | **https の draw-my-map 共有閲覧 URL**（パスに `/share/` を含む）のみ許可。それ以外（編集画面など）は **PATCH 拒否** |
| 配信 | `GET /api/roadmap-embed?projectId=`（既存クエリ名に合わせる）。閲覧＝`allowRoadmapView`。未設定は **200 `{ "embedUrl": null }`**。list/board の Project JSON には embed URL を載せない |
| 設定 | `PATCH /api/projects/{id}` に `drawMyMapEmbedUrl`（string\|null）。認可は **`requireRoadmapEdit`**（`roadmapEdit`）。view/edit の admin 専用フィールドとは分離し `Empty()` に含める |
| 画面範囲 | ノード／エッジ編集 UI は削除。**roadmapView / roadmapEdit のアクセス設定 UI は管理者向けに維持**。中央は embed。export ボタンは残す |
| API 削除 | nodes/edges/verify CRUD 削除。`sessionOptional` からそれらを外し **`/api/roadmap-embed` を追加**。OpenAPI / api.md 追随（README は触らない） |
| export | 残置。空でも **200 + JSON**。FE はノード件数に依存せず呼べる |
| DB | `projects.draw_my_map_embed_url` を migrate + `001_schema` 冪等追加。nodes/edges テーブルは **DROP しない** |
| CSP | `frame-src https:` を **`frontend/src/index.html` meta・`frontend/nginx.conf`・`deploy/nginx.conf`** に追加（任意 https。ホスト固定は非ゴール） |
| 非ゴール | SSO、双方向同期、自動リンク、自動インポート、テーブル DROP、embed ホスト allowlist |

## 受け入れ

1. ナビから埋込ページ。未設定は案内＋（roadmapEdit 可）URL 入力。設定後 iframe
2. https 以外・`/share/` を含まない URL は PATCH 拒否。描画もしない
3. 旧 CRUD は 404。export は 200。`roadmap-embed` 未設定は embedUrl null
4. ゲストは roadmap-embed で URL 取得→iframe
5. project 切替で埋込が切り替わり switching が終わらない状態にならない
6. テスト緑・OpenAPI 一致

## 主な変更箇所

- FE: `roadmap.*` 置換（アクセス設定＋embed＋export）。nginx CSP
- BE: CRUD 削除、roadmap-embed、PATCH フィールド＋`requireRoadmapEdit`、migrate、middleware
- docs: openapi / api.md のみ

## 知見

- L-203、URL 検証、CSP、project 切替の busy 解除
