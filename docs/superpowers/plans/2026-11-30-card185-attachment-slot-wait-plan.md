# 実装プラン: 添付 GET のスロット待ち（#185）

> 注記（#329）: `attachmentSlotWait` のパッケージ変数は、#329 で定数 `attachmentContentSlotWait` と `handler.attachmentSlotWait`（`WithAttachmentSlotWait`）に置き換えた。以下は当時の記録。

設計: `docs/superpowers/specs/2026-11-30-card185-attachment-slot-wait-design.md`

## タスク

1. [x] `attachmentSlotWait`（既定 3s）を `attachment_slots.go` に追加。
2. [x] `withAttachmentSlot(w, r, wait time.Duration, fn)` に変更（wait<=0 即 default、wait>0 は Timer 待ち）。混雑／キャンセル文言は定数共有。
3. [x] POST は `wait=0`。GET content の blob 配信だけ `attachmentSlotWait`。304 はスロット外。
4. [x] テスト: GET 待ち切れ 503、GET 待ち成功 200、POST 即 503。cancel／満杯中 304 は手動／後続でも可（今回は待ち経路を優先）。
5. [x] `go test ./internal/kanban/ -count=1 -run 'AttachmentConcurrent|AttachmentUploadBusy'` を通す。

## 受け入れ

- 枠 4・複数同時 GET でも、各リクエストが待ち上限内に枠を取れれば 503 で欠けない（単体で枠 1＋待ちを固定）。
- POST 混雑時は即 503。
- 20 枚の実機確認は手動（自動は枠数を減らした競合で代替）。
