# #251 アイテム追加時の画像貼り付け — プラン

## Goal

ボード／バックログの作成モーダルで画像（＋既存添付で許されるファイル）をペースト／選択し、作成後に `description` 添付する。

## 設計

`docs/superpowers/specs/2026-12-02-card251-create-item-image-paste-design.md`

## 知見

- L-1610、clipboardFilesToAttach、prepareAttachmentUploads、uploadImagesInOrder、ATTACHMENT_IMAGE_BUSY_HINT、AI chat remainingSlots

## Tasks

### 1. `prepareAttachmentUploads` に任意 `max`

- [x] 第2引数を `resize` 関数 **または** `{ max?: number; resize? }` に拡張。`planImageUpload(prepared, max ?? default)`。
- [x] 既存 spec 通過＋`max` で overflow になるケースを追加。

### 2. 共有ヘルパ `create-item-pending-attachments.ts`（単体テスト）

- [x] pending は `File[]`（name 表示のみ。blob URL 不要）。
- [x] `appendPreparedPending(pending, plan): { pending, hint }` — accepted 連結、`imageUploadPlanNotice`。
- [x] `removePendingAt` / `clearPending`。
- [x] `remainingAttachmentSlots(len)` — `ATTACHMENT_IMAGE_BATCH_MAX` を attachment-image から export して再利用。

### 3. board: モーダル paste／選択／作成後アップロード

- [x] state 名は設計どおり: `pendingFiles`, `pendingHint`, `pendingBusy`, `createAttachError`。prepare 世代トークン（完了時不一致なら append しない）。
- [x] `openItem`: pending/hint/busy クリア＋世代++。`close` では pending を消さない（テストで固定）。
- [x] textarea `(paste)`: files ありなら `preventDefault` → busy ガード → prepare(`max: remaining`) → append。
- [x] ファイル選択も同パイプライン。プレビュー＋削除。
- [x] `addItem`: `pendingBusy` 中は return＋`ATTACHMENT_IMAGE_BUSY_HINT`。
- [x] create 成功: `files = pendingFiles.slice()`、`itemNumber = card.number`、`projectId = card.projectId`（無ければ当時 active）をローカル固定 → pending クリア → modal null →  
  `uploadImagesInOrder` + **`api.uploadAttachment(itemNumber, file, 'description', projectId)`**（positional。内部 id 禁止）。
- [x] 失敗: **`createAttachError.set(...)` を scope 判定より前**。scope 外でも clear しない（UI 更新スキップのみ可）。`if (still) set` 禁止。reorderError 不使用。
- [x] テンプレ: paste・preview・page alert（CTA 無し dismiss）。
- [x] テスト行列（AC 対応）:
  - AC1: paste → pending
  - AC2: ファイル選択 → preview／削除で外れる
  - AC3: create 成功後 `uploadAttachment` が number+description+projectId で呼ばれる
  - AC4: upload 失敗で `createAttachError`（作成結果は残る）
  - AC5: open で pending クリア／close だけでは残る
  - AC6: busy 中の再 paste／再選択／submit 拒否＋BUSY_HINT
  - L-1610: upload 失敗コールバック内で project 切替しても set が先（握りつぶし無し）

### 4. backlog: board と同仕様

- [x] 同 state 名・同フロー・同テンプレ。
- [x] board と同じ AC テスト行列（AC1–6 + L-1610）。

### 5. 検証

- [x] 変更したフロントの単体テスト。create フロー既存テストが壊れないこと。

## 非目標

- backend 変更、説明 markdown 埋め込み、ドロップ UI、新規 API
