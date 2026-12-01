# AIチャット送信中入力プラン（#245）

> **For agentic workers:** 設計 `docs/superpowers/specs/2026-12-02-card245-ai-chat-send-while-busy-design.md` に従う。コミットしない。

**Goal:** 送信直後に下書きを空にし、応答中も入力・FIFO キュー送信できる。

**Architecture:** `project-ai-chat.ts` の `composeInactive` / `send` / 完了フック。キューはコンポーネント private。

**Tech Stack:** Angular signals、Vitest。

**知見:** L-037/L-040/L-038/L-001。

---

### Task 1: 失敗するテスト

**Files:** `frontend/src/app/project-ai-chat.spec.ts`

- [ ] send 後・応答前に draft が空
- [ ] sending 中 `#ai-chat-input` が disabled でない（deleting 等では依然 disabled）
- [ ] 二通目は一通目完了後に API（abort しない）
- [ ] resetScope / 会話切替でキュー破棄（旧ジョブ未 POST）
- [ ] imageBusy 中 send() が no-op
- [ ] 消化時 credits ブロックでジョブ破棄＋ error
- [ ] 既存の「503/429 で draft 保持」「resend fail で editing 保持」等を受付直後クリア前提に更新

### Task 2: composeInactive と即クリア

**Files:** `project-ai-chat.ts` / `.html`（必要なら）

- [ ] `composeInactive` から `sending` 除去
- [ ] 画像添付・履歴編集は sending 中ロック維持（`imageAttachInactive` 等に sending）
- [ ] `send` 入口で `imageBusy` return
- [ ] キャプチャ後すぐ `draft.set('')` と pending クリア・editing 解除
- [ ] drain は autoApply 完了を待たない
### Task 3: FIFO キュー

**Files:** `project-ai-chat.ts`

- [ ] `sendQueue` と `sendCaptured` / `drainSendQueue`
- [ ] sending 中は enqueue
- [ ] onDone/onError 後に drain（conversation・credits・imageBusy・composeBlocked 再検証。失敗ジョブは error＋破棄、次を試行）
- [ ] resetScope / selectConversation / startNew / delete / destroy で clear
- [ ] 連投での cancelSendRequest 置換をやめる（明示キャンセル・scope 破棄以外）

### Task 4: 回帰

- [ ] `node scripts/run-ng-test.mjs --include=src/app/project-ai-chat.spec.ts` 緑
