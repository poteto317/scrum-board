# カード 184: 添付画像リサイズ実装プラン

設計: `docs/superpowers/specs/2026-11-30-card184-attachment-image-resize-design.md`

## 順序

A → B → C → D。コミットしない。

## タスク

- [ ] A. `frontend/src/app/resize-image-for-upload.ts` + `.spec.ts`
  - `fitWithinMaxEdge(w,h,max=1920)` 純関数（jsdom でここを主検証）
  - `shouldPassthroughImage(file,w,h)`: 長辺≤1920 **かつ** size≤5MiB
  - `resizeImageForUpload(file): Promise<File>` — jpeg/png/webp のみ。出力は `type`+拡張子を webp/jpeg に一致。失敗は reject（元 File に戻さない）
  - canvas/`toBlob` は jsdom ではモックまたはスキップ可と明記した結合は任意
  - 検証: `npx ng test --watch=false --include='**/resize-image-for-upload.spec.ts'`
- [ ] B. `frontend/src/app/prepare-attachment-uploads.ts` + `.spec.ts`
  - 順: MIME 分類 → jpeg/png/webp は `resizeImageForUpload`（GIF/PDF は呼ばない）→ 失敗は rejected 相当に数える → 成功 File 列で `planImageUpload` / `isAllowedImageFile`
  - 戻り `{ plan, files: plan.accepted }`（upload に渡すのは accepted）
  - 検証: prepare の unit（モック resize）
- [ ] C. `description-blocks-editor.uploadImages` / `item-comments.uploadDraftImages` を async。busy を prepare 開始から。小 png は素通しで既存 GREEN。
  - 検証: 既存 upload 系 spec
- [ ] D. `ATTACHMENT_IMAGE_HINT` 更新 + `attachment-image.spec.ts`

## 受け入れメモ

小/中/大で別バイトを取ることは範囲外。新規保存は長辺≤1920 で原寸巨大取得を避ける。

## 全体検証

```sh
cd frontend && npx ng test --watch=false --include='**/resize-image-for-upload.spec.ts'
cd frontend && npx ng test --watch=false --include='**/prepare-attachment-uploads.spec.ts'
cd frontend && npx ng test --watch=false --include='**/attachment-image.spec.ts'
cd frontend && npx ng test --watch=false --include='**/description-blocks-editor.spec.ts'
cd frontend && npx ng test --watch=false --include='**/item-comments.spec.ts'
```
