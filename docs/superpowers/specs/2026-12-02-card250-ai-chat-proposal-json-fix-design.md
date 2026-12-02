# #250 AIチャット提案保存失敗の修正 — 設計

## 背景

本番で Todo 作成提案を含む AI チャット送信が「処理に失敗しました」になる。挨拶など提案なしは成功する。Cloud Run ログは `project ai chat storage failed stage=append`。

## 原因

- `mysqlconfig.ApplyStandardDriverFlags` が `InterpolateParams=true`
- `proposalSourceImageIDsJSON` が `json.Marshal` 結果を `[]byte` のまま `INSERT ... source_image_ids` へ渡す
- interpolate 時に binary charset 文字列になり、MySQL が `Error 3144: Cannot create a JSON value from a string with CHARACTER SET 'binary'` で拒否
- #248 で `source_image_ids` を書き始めた以降、`item_create` 提案を含むターンだけ append が失敗する

## 決めたこと

1. `proposalSourceImageIDsJSON` の成功時戻りは **`string` のみ**（`string(raw)`）。`[]byte` や「driver 依存の別型」は使わない。既存の `history.go` / `list_filter.go` が JSON を `string(payload)` で渡している先例に揃える。
2. 非 `item_create` は従来どおり SQL NULL（`nil`）。
3. 回帰テストは **MySQL 統合テスト**で、DSN に `InterpolateParams=true`（本番 `ForServer` 相当）を付けたうえで `item_create` 提案つき `AppendProjectAITurn` が成功することを必須とする。単体の「INSERT 文字列固定」だけでは AC を満たさない。
4. `storage failed` の slog（非 SSE の `projectChatStorageFailed` と SSE 経路の同文言の両方）に、**MySQL の errno / SQLState などドライバが返す短いコード**を載せる。ユーザー本文・モデル文・SQL 全文はログに出さない（既存の「err 本文に検索語が混ざりうる」方針を維持しつつ、3144 再発はコードで判別できるようにする）。
5. スコープ外: `InterpolateParams` 自体の無効化、他 JSON カラムの横断監査（別カード可）。

## 受け入れ条件

1. `InterpolateParams=true` の MySQL で、`item_create` 提案（空の `source_image_ids` を含む）付きターンが保存できる
2. 提案なしチャットは従来どおり成功
3. append 失敗時、SSE / 非 SSE 両方のログに MySQL errno（または同等の短いコード）が残る
4. 上記 1 を満たす自動テストが `go test ./internal/kanban` に含まれる

## 知見

- JSON カラム + `InterpolateParams=true` + `[]byte` バインド → charset binary → Error 3144。対策は JSON を `string` で渡す（リポジトリ内先例あり）。
