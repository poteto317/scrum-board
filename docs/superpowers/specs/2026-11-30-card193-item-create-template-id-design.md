# #193 テンプレート指定の create API

## 背景

#168 はクライアントが雛形を埋めて通常の `POST /api/items` を呼ぶ。#192 も FE 適用。サーバ側で `templateId` から title/description を埋める経路が無い。

## 決めたこと

| 事項 | 採用 | 理由 |
| --- | --- | --- |
| API | 既存 `POST /api/items` に任意 `templateId`（JSON number・正の整数のみ） | 新エンドポイント不要 |
| 不正 `templateId` | 0・負・非整数・**JSON null** → **400**（invalid）。キー省略のみ「無し」。未知フィールドは既存どおり 400 | decode / 明示検証 |
| 埋める欄 | `titleTemplate` / `descriptionTemplate` を FE `#190` の `resolveItemTemplatePlaceholders` と同契約（字面 `{{url}}` のみ→空。`{{URL}}` / `{{ url }}` / 未閉じは残す）で置換し、**リクエストの title/description を上書き** | FE と同契約 |
| title 省略 | `templateId` ありなら適用後の title で `validTitle`（空雛形なら 400） | 雛形が正本 |
| project 解決 | **handler 内**で create 前に `resolveCreateProjectID` 相当を呼び、その project に属するテンプレだけ許可 | repo 挿入前に所属検証 |
| 欠番・他 project | **404**、`failItemTemplate`（本文 `テンプレートが見つかりません。`）。汎用 `fail(ErrNotFound)` は使わない | 取り違え防止・文言統一 |
| GET by id | 追加しない。create 内で repo 取得 | 一覧 API で足りる |
| 権限 | createItem 既存どおり | 管理 CRUD は別 |
| FE | **範囲外**（型追加もしない）。既存 #168/#192 のクライアント埋めは廃止しない | API のみ |
| OpenAPI | `templateId` 追加、**400**（不正値）と **404**（欠番）を追記 | 受入固定 |

## 振る舞い

1. `templateId` 無し → 現行どおり（title 必須）。
2. `templateId` 有り → handler で project 解決 → その project のテンプレ取得 → #190 契約で置換して title/description 上書き → 既存バリデーション → CreateItem。
3. テンプレ欠番／別 project → **404**（作成しない）。不正値 → **400**。

## 受け入れ条件

1. `templateId` 付き・title 省略で、雛形（字面 `{{url}}` のみ空置換）の title/description が **201**。`{{URL}}` 等は残ることを BE 試験で 1 件固定。
2. リクエストに別の title/description があってもテンプレ結果で上書きされる。
3. 存在しない / 他 project の `templateId` は **404**（上記文言）で作成されない。
4. `templateId` 無しの既存 create は退行しない。
5. 不正 `templateId`（0・負）と、適用後 title が空の雛形は **400**。
6. OpenAPI に `templateId`・400・404 を記載。`title` は **required から外す**（`templateId` 時は省略可。無し時は handler の validTitle が守る）。
7. BE 試験で 1–5 を固定（L-044 / #190 契約）。

## 範囲外

- AI 提案 JSON への templateId 永続
- FE 作成ダイアログを templateId POST に切り替えること・`ItemInput` FE 型追加
- 既存 #168 / #192 のクライアント埋め経路の廃止（併存）

## 知見

- L-044 / #190（字面 `{{url}}`）/ L-048 相当の契約固定

## アプローチ比較（採用: A）

- **A（採用）**: POST /api/items + templateId
- **B**: POST /api/items/from-template — 冗長
- **C**: FE のみ — 要件外
