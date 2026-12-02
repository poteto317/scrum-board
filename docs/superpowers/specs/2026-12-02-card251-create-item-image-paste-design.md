# #251 アイテム追加時の画像貼り付け — 設計

## 背景

ボード／バックログの「アイテム追加」モーダルでは説明がプレーン textarea で、画像を貼れない。詳細画面や AI チャットには貼り付け→添付の経路がある。

## 決めたこと

1. **対象 UI**: ボードとバックログの作成モーダルの両方（同仕様）。
2. **貼り付け**: 説明 textarea で `clipboardFilesToAttach`。ファイルがあれば `preventDefault` し、下記 3 のパイプラインへ。テキスト＋HTML 同時は文字優先（`clipboardFilesToAttach` 既存仕様）。**ドロップ専用ゾーンは作らない**（本カードでは textarea への drop も足さない）。
3. **pending 追加パイプライン**（AI chat の remainingSlots と同型）:
   - `pendingFiles`（`File[]`）をクライアント保持。
   - 新規ファイルだけを `prepareAttachmentUploads(files, { max: ATTACHMENT_IMAGE_BATCH_MAX - pendingFiles.length })` へ（`prepareAttachmentUploads` に任意 `max` を足す。未指定時は従来どおりバッチ上限）。
   - `accepted` を pending 末尾へ追加。`imageUploadPlanNotice` を **モーダル内** `pendingHint` signal に出す（`formError` とは別）。
   - `prepare` 中は `pendingBusy=true`。再 paste／再選択／**作成 submit** を拒否し、ヒントは `ATTACHMENT_IMAGE_BUSY_HINT`。
4. **プレビュー**: ファイル名一覧＋削除（pending から外す）。ファイル選択ボタンも同じ一覧へ足す（paste と同パイプライン）。
5. **クリア**: **開く**ときだけ pending / pendingHint / pendingBusy をクリア。閉じるだけでは消さない（下記 6 の snapshot 後にローカル変数へ移すため）。
6. **作成後の順序**（L-1610）:
   1. `createItem` 成功
   2. `const files = pendingFiles.slice()`（snapshot）→ pending を空に
   3. モーダルを閉じる（主成功を先に確定）
   4. `uploadImagesInOrder` + `uploadAttachment(itemId, file, { field: 'description', projectId })`。`projectId` は作成結果アイテム（または当時の active projectId）。
   5. 失敗時は **失敗メッセージを先にセット**してから scope（プロジェクト切替・画面離脱）を見る。握りつぶし禁止。主成功は取り消さない。
7. **添付失敗の表示**: ページ級の専用 signal（例: `createAttachError`）＋ CTA 無しの `role=alert`。**`reorderError` / `reorder-alert` は使わない**（並び替えの「最新を読み込む」と衝突）。`formError`（dialog 内）にも載せない。dismiss で消せる。
8. **受け付ける種類**: 詳細添付と同じ（`planImageUpload` / 画像＋PDF 等）。カード文言の「画像」に寄せず既存添付契約に揃える。
9. **非目標**: 作成前のサーバ保存、説明 markdown 埋め込み、ドロップ UI、新規 backend API。

## 受け入れ条件

1. ボード／バックログの追加モーダルで、許可されるファイルをペーストするとプレビューに載る
2. 同じモーダルのファイル選択でも同一プレビューに載り、削除で pending から外れる
3. 追加成功後、そのアイテムに添付として残る
4. 作成成功・添付失敗時は作成結果が残り、ページ級 alert（CTA 無し）で失敗が分かる
5. モーダルを **改めて開く**と未送信プレビューは空
6. prepare 中の再 paste／再選択／作成は busy ヒントで拒否される

## 知見

- L-1610（主成功確定 → 副次失敗は別表示。失敗 set を scope チェックより前）
- `clipboardFilesToAttach` / `prepareAttachmentUploads` / `uploadImagesInOrder` / `ATTACHMENT_IMAGE_BUSY_HINT`
- AI chat: `remainingSlots` + busy 中の送信拒否
