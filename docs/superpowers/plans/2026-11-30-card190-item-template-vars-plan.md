# #190 アイテムテンプレート変数置換 — 実装プラン

設計: `docs/superpowers/specs/2026-11-30-card190-item-template-vars-design.md`

## Goal

アイテムテンプレート適用時に字面 `{{url}}` を空文字へ置換し、未知プレースホルダは残す。BE 変更なし。

## タスク

### 1. 置換ヘルパと単体試験（RED → GREEN）

- [x] `frontend/src/app/item-template.ts` に **export** `resolveItemTemplatePlaceholders(text, vars: { url?: string | null })` を追加。実装は `resolveCommand` と同じ字面 `split('{{url}}').join(...)`（L-048）。未指定（`{}`）・`null` の url は `''`。
- [x] `applyItemTemplate(t)` が title/description に上記を `{ url: '' }` で適用するよう変更。
- [x] `frontend/src/app/item-template.spec.ts` を拡張:
  - `resolveItemTemplatePlaceholders`: `{{url}}`→`''`、複数、`{{unknown}}`/`{{URL}}`/`{{ url }}`/未閉じ`{{url` は残る、`{ url: null }` と `{}` は空置換
  - `applyItemTemplate`: title/description に `{{url}}` を含むと両方空置換；プレースホルダ無しは従来どおり；null テンプレは空
- [x] `command-template.ts` は変更しない（L-048: 同一字面契約をヘルパ側で合わせる）。

### 2. 作成ダイアログ配線試験（L-060）

- [x] `board.spec.ts` のテンプレート適用試験を拡張し、選択テンプレの title/description に `{{url}}` を含め、フォーム期待値を置換後（空）にする。
- [x] `backlog.spec.ts` も同様に拡張する。

### 3. 検証

- [x] `cd frontend && npx vitest run src/app/item-template.spec.ts src/app/board.spec.ts src/app/backlog.spec.ts src/app/command-template.spec.ts`（受入 4 の回帰を含む）。
- [x] BE 変更なしのため Go 試験は不要。

## 知見チェック

- L-044 / L-060 / L-048（設計どおり。Task1 で split/join 字面を揃える）

## 完了条件

設計の受け入れ 1〜6 を**自動試験**（Task1〜3 の vitest）で満たす。コミットは `/commit-ja` に委ねる。
