# #193 実装プラン: テンプレート指定の create API

## Task 1 — ドメイン: 置換と templateId 解決

- [x] `resolveItemTemplatePlaceholders` 相当を BE に追加（字面 `{{url}}` のみ→空。#190 と同契約）。単体試験。
- [x] `ItemInput` に `TemplateIDRaw json.RawMessage`（`templateId`）。省略以外の null/不正 → 400。
- [x] `Repository` + memoryRepo に `GetItemTemplate(ctx, projectID, id)`（無ければ `ErrNotFound` → `failItemTemplate`）。
- [x] handler `createItem`: decode 後、`templateId` があれば **先に** project 解決（`ListProjects`+`BoardSettings` / `resolveCreateProjectID`）→ GetItemTemplate → 置換で title/description 上書き → **その後** 既存 validTitle/validDescription ほか。欠番は `failItemTemplate`。検証をテンプレ適用より前に置かない。

## Task 2 — OpenAPI + 試験

- [x] `docs/openapi.yaml` POST /api/items: `templateId`、400、404。`required` から `title` を外す（description は任意のまま明記）。
- [x] BE 試験: 201（置換・上書き・title 省略）、404×2（欠番／他 project）＋ message、400（0/負/null・空雛形）、無し退行、`{{URL}}` 残存。

## 検証

- [x] 該当 `go test`

## 知見チェック

- L-044 / #190 / L-048

## 完了条件

設計受入 1–7。コミットは `/commit-ja`。
