# AI に聞くのチェックボックス縦並び 実装プラン

**Goal:** 2 つのチェックボックスを縦に並べる。
**Spec:** `docs/superpowers/specs/2026-12-22-card371-ai-chat-checkbox-vertical-design.md`

> 実行順: CSS の検査（`check-dialog-modal-open-css.mjs`）を先に足して失敗を確認してから、CSS を直す。

### Task 1

**Files:** `frontend/src/app/project-ai-chat.html` / `.css` / `.spec.ts`、`frontend/scripts/check-dialog-modal-open-css.mjs`

- [ ] spec.ts の `.ai-chat-cross-project` を調べる既存テストの近くに、次を確かめるテストを足し、失敗を確認する: `.ai-chat-options input[type="checkbox"]` が 2 件で、`name` が順に `crossProjectSearch`、`createTodo`。
- [ ] html の 2 つの `label.ai-chat-cross-project` を `<div class="ai-chat-options">` で包む。
- [ ] css に次を足し、`.ai-chat-cross-project` の `margin-right: auto;` を消す。

```css
.ai-chat-options {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.35rem;
  margin-right: auto;
}
```

- [ ] `check-dialog-modal-open-css.mjs` の #290 の検査の書き方に合わせて、`.ai-chat-options` の `flex-direction: column`、`.ai-chat-cross-project` の `margin: 0`、`.ai-chat-cross-project input` の `width: auto` を必須にし、先頭コメントに #371 を足す。CSS を直す前に失敗することを確認する。
- [ ] css に次も足す。

```css
.ai-chat-cross-project {
  margin: 0;
}
.ai-chat-cross-project input {
  flex: none;
  width: auto;
  margin: 0;
  padding: 0;
}
```

（`margin: 0` と `input` の指定は既存の規則へまとめて書く。）

- [ ] 全体の CSS とコンポーネントの CSS を読み込んだ静的 HTML をヘッドレス Chrome で撮影し、2 段の間隔と幅を確かめる。
- [ ] `npm test`、`npx tsc --noEmit -p tsconfig.spec.json`、`npm run build`（CSS の上限超過が出ないこと）。
