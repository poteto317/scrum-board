# #308 board 一覧アイテムを専用 DTO でエンコードする

## 背景

`GET /api/board`（および同じ `listPreviewItemMaps` を使う backlog GET / PUT order）は、空フィールド省略のためだけにアイテムごとに `json.Marshal(Item)` → `json.Unmarshal` → `map[string]any` を作り、その後エンドポイント側で全体を再度エンコードしている。本番計測では board が最遅エンドポイントだった。

`replyJSONWithETag` で再エンコードするのは board GET と backlog GET のみ。`reorderBacklog`（PUT order）は `reply` のまま（ETag なし）。

## 目的

アイテム単位の Marshal/Unmarshal ラウンドトリップをやめ、一覧専用の `boardItemDTO` へ詰め替えてエンコードする。共有の `Item` 構造体のタグは触らない（L-1600）。ワイヤ上のキー集合・値の意味は現行 `boardItemMap` と同じにする。キー順は契約外（struct 宣言順になる）。ETag が変わることは許容する。

## 決めたこと

1. **専用 DTO**: `boardItemDTO` を `board_response.go` に置く。`solution` フィールドは持たない（値があってもキーを出さない。現行 `delete(m,"solution")` と同じ）。
2. **省略フィールド**: `closeReason` / `prUrls` / `prTitles` / `relatedItems` に `omitempty`。encoding/json は len==0 のスライスも省略する。追加の nil 代入は不要。
   - `closeReason` 空文字・空の `prUrls` / `relatedItems` → キー無し（現行どおり「無し」）。
   - `prTitles` は board が一覧で enrich しないため通常は未同梱。`omitempty` でキーを出さず、`[]` 常時化や件数メタは入れない（L-1940: 未同梱を「無し」と混同して説明しない）。
3. **その他フィールド**: `labels`・時刻・ACL・`canEdit` 等は共有 `Item` の json タグと同じ（`labels` に omitempty を付けない＝空は `[]`）。
4. **呼び出し面**: `listPreviewItemMaps` と `boardResponseBody.Items` だけを `[]boardItemDTO` に変える。`boardResponse` は引き続き `boardResponseBody`（columns / items / settings）を返す。`handler.board` / `backlog` / `reorderBacklog` は同じヘルパを使い続ける。
5. **エラー戻り**: 詰め替えは失敗しない。`listPreviewItemMaps` と `boardResponse` から `error` を削除し、handler の mapErr / boardResponse err 分岐も削除する。
6. **テスト**: 既存の `TestListResponsesTrimDescriptionAndDropSolution` 等が通ること。受け入れ固定: `boardItemMap` を削除し、アイテムごとの Marshal→Unmarshal が無いこと（ファイル全体の `json.Marshal` 禁止ではない）。
7. **OpenAPI**: 応答キー集合は変えないので契約変更不要。

## 非目標

- description の長さや SQL 側の trim 変更
- FE の変更
- Item への omitempty 追加
- ETag アルゴリズムの意図的変更（キー順による変化は許容）

## 受け入れ

- board / backlog / backlog order の JSON で、solution キーは値の有無に関わらず無い
- 空の `closeReason` / `prUrls` / `relatedItems` /（未 enrich の）`prTitles` キーが無い
- 上記以外で値が入っているフィールドは現行どおり出る
- `board_response.go` にアイテム単位の Marshal→Unmarshal が無い
- `go test ./internal/kanban/...` が通る

## 知見

- L-1600: 共有 Item に omitempty を足さない → 一覧専用 DTO
- L-1940: 空の prUrls/relatedItems/closeReason は「無し」。prTitles の省略は未同梱維持であり「無し」と同一視して説明しない
