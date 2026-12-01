# AIチャット画像→作成アイテム添付（#248）Implementation Plan

> 設計: `docs/superpowers/specs/2026-12-02-card248-ai-chat-image-item-attach-design.md`

**Goal:** `item_create` 適用時に同一 turn のチャット画像を新規アイテムへ添付する。

**Architecture:** 提案に `source_image_ids` を保存 → FE が createItem 後に chat content GET → uploadAttachment。チャット画像行は削除しない。

**Tech stack:** Go/MySQL JSON 列、Angular proposal-card、既存 attachment multipart。

**知見:** L-001（作成と添付結果分離）、L-456（既存提案行）、L-044（添付上限は個別失敗）、適用中の再入場は既存 proposal-card ガードを維持。

### Task 1 — source_image_ids（BE）
- [ ] RED: migrate 後既存提案の ID/中身不変（L-456）；新規提案に user 画像 ID が入る（`ai_project_proposal*_test`）
- [ ] 同一 turn 複数 item_create → 各提案に同じ ID 配列
- [ ] GET 会話／提案に `sourceImageIds`；OpenAPI
- [ ] GREEN

### Task 2 — FE 適用後コピー（前提: Task1）
- [ ] RED `project-ai-proposal-card.spec.ts`: 1 枚・複数枚で uploadAttachment 回数と内容；画像なし 0 回；一部/全失敗でも item 残し＋失敗表示（L-001）；上限超過は個別失敗（L-044）
- [ ] chat image 行が消えないこと（表示用 GET が残る／delete しない）
- [ ] applyFromAuto 同一経路；適用中再入場は既存ガード
- [ ] GREEN

### Task 3 — 複数 item_create（前提: Task2）
- [ ] RED/GREEN: 同一 turn 2 proposals → 両アイテムに同枚数（自動／手動のどちらかで固定）
