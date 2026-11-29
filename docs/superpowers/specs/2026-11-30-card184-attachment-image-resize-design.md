# カード 184: 添付画像を表示向けに縮小して保存する

## 決めたこと

- **クライアントでアップロード直前に縮小・再圧縮する**（長辺最大 **1920px**、出力は **image/webp** 優先、非対応時は **image/jpeg**）。サーバー側の派生サムネイル生成は今回やらない。
- 保存は **1 ファイルのまま**（既存 `…/content` URL）。本文の小中大は従来どおり CSS のみ。ライトボックスも同じ URL（1920px 相当で細部は読める）。
- **処理順（必須）**: 各候補について (1) MIME がリサイズ対象の画像か判定 → (2) 対象なら `resizeImageForUpload`（async）→ (3) 得た `File` で `planImageUpload` / `isAllowedImageFile`（**縮小後**の `size` と `type`）→ (4) `uploadImagesInOrder`。`planImageUpload` は同期のままにし、縮小をその前の async 段に置く（内部へ押し込めない）。
- 縮小前が 5MiB 超でも、縮小後が上限内なら許可。縮小後も超える／非画像で超過なら既存どおり拒否。UI ヒントは「大きい画像はアップロード前に縮小します。縮小後も 5MiB を超えるものは送れません」に更新する。
- **リサイズ対象**: `image/jpeg`・`image/png`・`image/webp`。**`image/gif` と PDF は素通し**（リサイズしない。GIF はアニメ維持）。
- 出力 `File` は **`type` と拡張子の両方**を WebP/JPEG に合わせる（許可判定が `type` を見るため）。
- 既に保存済みの巨大画像の再エンコード・マイグレーションは範囲外。

## 背景

本文表示は sm/md/lg でも同一 content URL をフルサイズ取得している。アップロード時に表示向きサイズへ落とすと、詳細画面の初回転送が小さくなる。

## 設計

### フロント

- 新規モジュール（例: `frontend/src/app/resize-image-for-upload.ts`）:
  - 入力: `File`（対象 MIME のみ呼び側が渡す）
  - 出力: `Promise<File>`
  - **素通し条件**: 長辺 ≤1920 **かつ** `size ≤ 5MiB` のときのみ元ファイルを返す。寸法は小さいが 5MiB 超なら再圧縮必須。
  - 手順: `createImageBitmap`（可能なら）または `Image` + canvas。EXIF Orientation はブラウザの `createImageBitmap` / 描画に任せ、追加の手動回転はしない。長辺 > 1920 なら等比縮小。`canvas.toBlob('image/webp', 0.82)`、失敗時 JPEG 0.85（**PNG 透過は JPEG フォールバックで失われることを許容**）。寸法計算は純関数にして単体テストする。
  - **失敗時**（decode / `toBlob` null 等）: そのファイルは拒否（既存の拒否通知）。元ファイルへフォールバックしない（壊れた／巨大なまま送らない）。
  - **例外**: 実行環境に `createImageBitmap` が無いときだけ、`size ≤ 5MiB` なら元ファイルを素通しする（寸法を測れないテスト環境・古いランタイム向け。デコード失敗とは別）。
- **共通入口**: `description-blocks-editor.uploadImages` と `item-comments.uploadDraftImages` の直前だけから共有 async ヘルパを呼ぶ（貼り付け・D&D・ファイル選択は既にここ経由）。busy / uploadGuard はリサイズ開始から掛ける（既存「処理中」を流用可）。
- **ヒント**: `ATTACHMENT_IMAGE_HINT`（および `imageUploadPlanNotice` 経由）を更新。
- テスト: 寸法計算の純関数；upload 入口の結合は既存 spec を更新。jsdom 制約はプランに書く。

### バックエンド

- 変更なし。OpenAPI 変更なし。

## 受け入れ

- 新規アップロードの JPEG/PNG/WebP は長辺 ≤1920 相当で保存され、本文の転送量が小さくなる（小/中/大で別バイトを取ることは範囲外。同一 content URL）。
- GIF・PDF は従来どおり素通し。
- ライトボックスは同一 URL で細部が読める（1920px）。
- 既存添付の URL・表示サイズ UI は壊さない。

## 範囲外

- サーバー生成の表示用／原寸の二重保存
- 既存添付の一括再エンコード
- 動画・非画像の新規対応
- CDN / 別ホスト
