# #238 board 応答削減 — 実装プラン

## Goal
GET /api/board のみ desc 160 + 空フィールド除去で ≥25% bytes 減。詳細・backlog・archive・PATCH settings の items wire は従来どおり。

## スコープ境界
- **対象**: `GET /api/board`（`loadBoard` → handler `board` の応答）
- **非対象**: backlog/archive 一覧、`listOrderedCards`、PATCH board settings が返す items、item 詳細

## Tasks

### Task 1: Board 専用 list fields
- [x] `boardListDescriptionRunes=160` と `boardCardListFields`（`LEFT(c.description, 160)`、既存 500 と同方式）。OpenAPI「最大 160（LEFT と同方式）」
- [x] `loadBoard` のみ新 fields。backlog/archive は `cardListFields`(500)
- [x] `handler_test` の listShaped / `TestListResponsesTrimDescriptionAndDropSolution` / `TestCardListFieldsDifferFromCardFields` を board 160 と list 500 の二系統＋ drift ガードに更新
- [x] `list_response_trim_integration_test.go` を board vs backlog/archive で期待を分岐

### Task 2: Board 応答 sanitize（handler で一本化）
- [x] `sanitizeBoardItemsForResponse`（仮）を **handler.board**（または board 応答直前の一箇所）で呼び、memoryRepo / MySQL 双方に効かせる
- [x] 落とす: 空文字の solution/closeReason、空/省略可の prTitles、空配列の prUrls/relatedItems
- [x] 生 JSON バイトでキー欠落を断言するテスト（Unmarshal ではなく文字列/ RawMessage）
- [x] 詳細 GET と backlog でキーが残ることの回帰テスト
- [x] ETag: 既存 `TestBoardETag304` が通ること（ボディ変化後も機構維持）

### Task 3: OpenAPI + FE + 計測
- [x] GET /api/board 説明に desc 上限と空フィールド省略を追記
- [x] FE: normalizeItem 不足分のみ（表示 spec で短い description がカードに出ることを確認）
- [x] PR に改善前（269KB）とスナップショット試算 ~29% 減を記載
- [ ] デプロイ後 Basic・projectId=1・5 回・**Accept-Encoding なし**で非圧縮 bytes ≥25% 減を確認（median 参考）

### Task 4: 検証
- [x] `go test ./internal/kanban/…` 該当
- [x] frontend board 関連 spec
