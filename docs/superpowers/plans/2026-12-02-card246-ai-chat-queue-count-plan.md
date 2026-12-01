# AIチャット待機件数表示プラン（#246）

**Goal:** 待機キュー件数を送信ステータス付近に出す。

### Task 1
- [ ] `queuedCount` signal + `syncQueuedCount()`（`clearSendQueue` 内集約 + enqueue push + drain shift）
- [ ] copy: `queuedSendCountMessage(n)` → `待機中 N 件`
- [ ] html: `queuedCount()≥1` でステータス付近表示（sending 非依存）
- [ ] バックエンド変更なし

### Task 2
- [ ] spec: 追送で DOM「待機中 1 件」、完了で消滅
- [ ] spec: resetScope（projectId 変更）で消滅
- [ ] `project-ai-chat.spec.ts` 緑
