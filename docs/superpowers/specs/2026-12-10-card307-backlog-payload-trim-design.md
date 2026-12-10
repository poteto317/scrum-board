# 設計: #307 GET /api/backlog の説明切り詰めと空フィールド除外をボードに揃える

## 背景

本番計測（projectId=1、非圧縮 KB）で backlog が board より約 41% 大きかった（カード記載）。原因は (1) description を `LEFT(..., 500)` で返す（board は 160）、(2) GET が `boardItemMap` を通さず、空のプレビュー不要キーを残す。バックログ UI は説明を表示せず、クライアント絞り込みだけが description を参照する。

## 受け入れ条件

1. `GET /api/backlog` の description 上限が board と同じ（`boardCardListFields` / MySQL `LEFT` 160。ルーン近似は board OpenAPI と同注記）。
2. `GET /api/backlog` の各 item が `boardItemMap` と同規則: **`solution` キーは常に無し**。空の `closeReason` / `prUrls` / `prTitles` / `relatedItems` はキー省略。
3. 既存の逆契約テスト（backlog=500・solution キー必須）を board 同型へ更新する。
4. ETag の **304 意味論**（ボディ一致で 304）は維持。ボディ形が変わるので ETag 値は変わってよい。
5. クライアント絞り込みが 161 文字目以降だけにヒットするケースは board と同じ制限として許容する（一致集合の変化は仕様）。

## 決めたこと

- `listBacklogCards` を `boardCardListFields` にすると PUT `/api/backlog/order` の内部読込 description も 160 になる（許容）。
- `handler.backlog`（GET）と `reorderBacklog`（PUT）の応答はどちらも `listPreviewItemMaps`（=`boardItemMap`）を通す。GET だけ省略すると FE の `sameJson` / reorder 後の `items.set` で形が食い違う。
- 単体用 `memoryRepo` の backlog 一覧形も board と同じ 160／solution 空に揃える（handler テストが緑になる）。
- OpenAPI backlog に board 同型の切り詰め・省略を書く。
- FE: backlog は当該キーを必須参照していない（表示なし・filter は title/description 文字列）。normalizeItem 追加は不要。
- 詳細 GET・archive の 500 は変えない。

## 対象外

- archive 一覧の 500 文字
- PUT order 応答への空フィールド省略
- board 側のさらなる削減
- FE のフィルタ UI／normalizeItem 導入
