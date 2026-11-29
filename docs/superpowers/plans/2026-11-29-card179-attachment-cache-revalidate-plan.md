# カード179 実装プラン: 添付 Cache-Control 再検証

**Goal:** 添付配信を `private, no-cache` + 既存 ETag にし、オンライン再取得時は必ず権限確認を通す。OpenAPI とテストを同期する。

**設計:** `docs/superpowers/specs/2026-11-29-card179-attachment-cache-revalidate-design.md`

**知見:** L-1121, L-1232

## Task A: Cache-Control 定数とコメント

**Files:** `backend/internal/kanban/attachment_handler.go`

- [x] `attachmentCacheControl` を `private, no-cache` にする
- [x] コメントを「max-age 中も毎回確認」ではなく「no-cache で毎回再検証し、304 で本文を省く」に直す

## Task B: テスト更新

**Files:** `backend/internal/kanban/attachment_cache_test.go`

- [x] ファイル先頭コメントを #179 / no-cache に合わせる
- [x] `TestAttachmentContentIsCachedForAnHourWithAnETag` を再検証必須の名前・期待値に変更
- [x] 304 系テストの `Cache-Control` 期待を `private, no-cache` に変更
- [x] 回帰をテスト名で固定（期待値のみ更新・リネームは `IsCachedForAnHour` のみ）: `TestAttachmentContentAnswers304WithoutABodyWhenTheETagMatches`、`TestAttachmentContent304DoesNotOpenTheBlob`、`TestAttachmentContentRevalidationStillChecksTheAttachmentAndTheCaller`、`TestAttachmentContentErrorsAreNotCached`
- [x] 可能なら: ログイン済みだが閲覧不可の利用者 + `If-None-Match` で 403（304 にならない）を 1 ケース追加。既存ヘルパで重い場合は「未ログイン 401/403 で代用、ACL 403 は commentParentItem 経路と同一」とコメントで明記

## Task C: OpenAPI

**Files:** `docs/openapi.yaml`

- [x] 添付 content の 200 / 304 応答ヘッダ description を `private, no-cache` に更新し、「private キャッシュ可・利用前に毎回再検証」と書く（L-044）

## Task D: 検証

**完了の代理検証:** httptest で `Cache-Control: private, no-cache` と既存 304／権限／no-store 回帰。ブラウザ E2E は本カード外。

- [x] `cd backend && go test ./internal/kanban/ -count=1 -run 'TestAttachmentContent|TestEtagMatches'`
- [x] `python3 scripts/check-openapi-routes.py`