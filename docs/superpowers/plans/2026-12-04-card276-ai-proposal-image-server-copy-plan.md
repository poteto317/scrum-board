# #276 プラン
**Design:** docs/superpowers/specs/2026-12-04-card276-ai-proposal-image-server-copy-design.md
**Goal:** item_create 適用でサーバコピー、クライアント往復なし（#248 置換）。
- [x] BE endpoint + mux + OpenAPI
- [x] FE attachProposalChatImages → API
- [x] go test コピー成功パス（memory blobs）
## 検証
- go test / check-openapi-routes
