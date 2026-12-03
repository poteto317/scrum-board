# Plan: #271 AIチャット画像キャッシュ

設計: `docs/superpowers/specs/2026-12-04-ai-chat-image-cache-design.md`

## Tasks

- [x] 1. テスト: Cache-Control/Vary/ETag/304/匿名拒否
- [x] 2. `getProjectAIChatImageContent` に添付と同じ HTTP キャッシュヘッダ／304（DB Get はメタ＋バイト同時のまま）
- [x] 3. `go test` 該当
- [x] 4. OpenAPI に If-None-Match / 200・304 ヘッダ
