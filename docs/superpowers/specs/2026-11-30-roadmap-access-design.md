# ロードマップ公開 URL と権限の細分化 設計

## 背景

現状はログイン済みなら誰でもロードマップを閲覧・編集できる（#194）。カード #202 は未ログイン公開と編集権限の分離。

## 決めたこと

推奨案を採用（2026-11-30。キュー継続のため未回答は推奨案採用）。

### 方針

| 項目 | 決定 |
|--|--|
| 単位 | **プロジェクトごと**（`projects` に設定列） |
| 閲覧 | `roadmapView`: `members`（既定）\| `public` |
| 編集 | `roadmapEdit`: `members`（既定）\| `admins` |
| 公開 URL | 既存の `/roadmap?project=<id>`。`public` 時は未ログインでも画面表示＋読取 API |
| 動作確認専用ロール | **今回やらない**（admins/members の二値のみ） |
| 既定 | 既存互換: members / members |

### データ

`projects` に追加:

- `roadmap_view` VARCHAR(16) NOT NULL DEFAULT `'members'`
- `roadmap_edit` VARCHAR(16) NOT NULL DEFAULT `'members'`

migrate + schema + MySQL DROP 対象外（列追加）。Initialize で ALTER 冪等（L-1213 相当の列追加）。

`Project` JSON に `roadmapView` / `roadmapEdit`。PATCH project で更新（未知値 400）。管理者のみ設定変更可。

### API

| 操作 | `members` 閲覧 | `public` 閲覧 |
|--|--|--|
| GET nodes / edges / export | 認証必須 | **匿名可** |
| POST/PATCH/DELETE/PUT/verify | 認証 + edit ポリシー | 同左 |

編集ポリシー:

- `members`: ログイン済みなら可（現状）
- `admins`: `RoleAdmin` のみ。member は **403**（`msgEditForbidden` = 「編集権限がありません。」）

公開 GET でも ACL 不可視 PBI はマスク（匿名は CanView で制限付き）。

### 認証ミドルウェア

ロードマップ読取 GET（`/api/roadmap-nodes`・`/api/roadmap-edges`・`/api/roadmap-export`）は **sessionOptional**（L-462 と同型）。ミドルウェアは cookie なしでもハンドラへ渡し、ハンドラが `roadmapView=public` のときのみ 200、それ以外は 401。

変更系は sessionOptional に含めない（常にログイン必須 → その後 `requireRoadmapEdit`）。

### 画面

- 設定（プロジェクト編集 or ロードマップ画面の設定）で view/edit を選択（admin のみ）
- `public` 時は共有用パスを表示（現行 URL）
- 編集不可ユーザーは追加・編集・削除・verify・エッジ・エクスポートを無効（export は閲覧扱い → **読取可なら export 可**）

### 受け入れ

1. 既定では未ログインは 401（現行）
2. `roadmapView=public` で未ログイン GET nodes が 200
3. `roadmapEdit=admins` で member の mutate が 403、admin は 200
4. 設定変更は admin のみ
5. OpenAPI 更新

## 実装分割

1. DDL + Project 型 + migrate
2. 認可ヘルパ + GET 公開化 + mutate 403 + 試験
3. Project PATCH 設定 + OpenAPI
4. FE 設定 UI + ボタン無効化

## 知見

- L-901 副経路認可
- L-040 切替（設定変更後の再読込）
