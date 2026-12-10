# #48 AIクレジット方針決定 — 文書化プラン

設計: `docs/superpowers/specs/2026-12-10-card48-ai-credits-decision-design.md`

## タスク

### 1. 文書化（プロダクトコード変更なし）

- [x] 設計書・本プランをリポジトリに置く
- [x] カード更新（両方必須）:
  1. `GET /api/items/by-number/48?projectId=1` で現行 description を取得
  2. `PATCH /api/items/{id}` で **description** は既存本文の末尾に方針追記（全置換に注意）
  3. 同 PATCH で **solution** に設計「決めたこと」全文（A 不採用・B 採用、`remainingTokens = max(0, limit - used)`、`unlimited`、`approximate`、Admin API 非使用、#50/#51/#54/#58）
- [x] 読み取り照合（不一致は記録のみ・コードは直さない）:
  - `BuildAICreditsView` / OpenAPI: `remainingTokens`・`unlimited`・`approximate`
  - `PUT /api/ai/credits` が admin 上限設定であること
  - Admin／組織残高 API 呼び出しがコードに無いこと

### 2. 検証

- [x] git 差分は設計・プランの Markdown のみ（カードは API）
- [x] 新規テスト不要（調査カード）

## コミット責務

1. docs: #48 方針決定の設計・プラン
