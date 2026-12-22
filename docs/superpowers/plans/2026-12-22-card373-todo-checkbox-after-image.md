# 画像添付後の Todo 作成の選択 実装プラン

**Spec:** `docs/superpowers/specs/2026-12-22-card373-todo-checkbox-after-image-design.md`

### Task 1

**Files:** `frontend/src/app/project-ai-chat.ts`、`project-ai-chat.html`、`project-ai-chat.spec.ts`

- [ ] spec.ts の保留画像でチェックが無効になることを期待する既存テストを、有効であることの期待へ直し、設計の「テスト」の 3 点を足す。失敗を確認する。
- [ ] `todoCreateLocked` と `todoLocked` を `readonly todoLocked = computed(() => this.actionsLocked() || this.applying() || this.editing() || this.imageBusy());` の 1 つにまとめ、`send()` の参照も直す。
- [ ] `composeInactive` の AI 以外の条件を `composeBusy` に分け、削除ボタンは `composeBusy() || imageBusy()` で無効にする。残量ゼロでチェックを外しても削除できるテストを先に足す。
- [ ] `npm test`、`npm run build`。
