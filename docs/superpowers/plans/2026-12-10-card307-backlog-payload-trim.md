# プラン: #307 backlog GET を board と同型に軽量化

設計: `docs/superpowers/specs/2026-12-10-card307-backlog-payload-trim-design.md`

## Task 1 — 赤テスト

- [ ] GET backlog description = `boardListDescriptionRunes`（160）。既存 500 期待を更新
- [ ] GET backlog raw JSON: `solution` 無し、空の prUrls/relatedItems/prTitles/closeReason 無し（`strings.Contains`。Item Unmarshal だけでは欠落と空を区別できない）
- [ ] detail はフル description + solution 維持
- [ ] MySQL 統合: backlog=`boardListDescriptionRunes`、ordered/archive は引き続き `listDescriptionRunes`（差が残る）
- [ ] archive 一覧の 500／テストは触らない

## Task 2 — 実装

- [ ] `listBacklogCards` → `boardCardListFields`
- [ ] memoryRepo backlog 一覧形 → board 160
- [ ] `handler.backlog`: `filterBoardItems` の**後**に各 item を `boardItemMap` → `replyJSONWithETag`（既存 ETag 304 意味論を維持。値は変わってよい）
- [ ] PUT `/api/backlog/order` 応答には `boardItemMap` を**適用しない**
- [ ] OpenAPI backlog: board と同型に「LEFT 160・solution 常無・空キー省略」を description に書く

## Task 3 — 検証

- [ ] `go test ./internal/kanban/ -count=1 -run 'ListResponses|Backlog|CardList|Trim'`
- [ ] `python3 scripts/check-openapi-routes.py`
- [ ] OpenAPI backlog 本文に 160 / solution 省略の prose があることを確認
