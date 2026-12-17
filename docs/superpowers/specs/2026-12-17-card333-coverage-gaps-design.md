# カード #333 テストカバレッジの不足を埋める（設計）

カード: 「毎週日曜：テストカバレッジを確認し、足りないテストケースを作成する」。別アイテムの起票はしない。このカードの範囲は、足りないテストを書くことだけで、本番コードの挙動は変えない。

## カバレッジの確認結果（2026-12-17、main fdc4ea41）

- バックエンド（`go test -cover`、DB なし）: kanban 48.8%、server 59.1%、aichat 77.3%、aiformat 97.9%、mysqlconfig 100%。DB なしの値が低いのは、MySQL を通るテストが `KANBAN_TEST_DSN` 無しでは skip されるため。
- 使い捨ての MySQL（`KANBAN_TEST_DSN`）で `-coverprofile` を取り、0% の関数を洗い出した。MySQL 版のリポジトリ関数のうち、**テストが 1 つも通っていない** ものから、重要度で次を選ぶ。
  - `api_key.go`: `CreateAPIKey` / `ListAPIKeys` / `RevokeAPIKey` / `UserByAPIKeyHash` / `TouchAPIKeyLastUsed`（認証に直結する。ハンドラのテストはメモリ実装越しで、SQL は通っていない）
  - `comment.go`: `GetComment` / `UpdateComment` / `DeleteComment`（`CreateComment` は他のテストが通る）
- 選ばないもの: `cmd/server/main.go` の `main` / `run` / `env`（プロセスの起動。単体で固定する価値が低い）、GCS 版の `BlobStorage`（外部サービスが要る）、AI チャットの MySQL 関数群（別カードの範囲が大きい。次回以降の週に回す）。
- フロントエンドは、カバレッジの計測ツール（`@vitest/coverage-v8`）が入っておらず取得できない。ツールの導入は依存の追加なので、このカードでは行わない（記録のみ）。

## 決めたこと

1. 追加するのは MySQL の統合テスト 2 ファイル（`api_key_integration_test.go`、`comment_integration_test.go`）。既存の `mysqlTestDB(t, "")` と `mustInit` を使い、`KANBAN_TEST_DSN` が無ければ skip する。
2. API キーで固定する挙動:
   - 作成: 平文は `sbk_` で始まり、DB には SHA-256 のハッシュだけが保存され、平文は保存されない（`key_hash` が平文と一致しない）。名前は前後の空白を除き、空・81 文字以上は `ErrInvalidUserInput`。
   - 一覧: 自分の失効していないキーだけを新しい順に返す。他人のキーと失効済みは含まない。
   - 失効: 自分のキーは失効できる（二重の失効は `ErrNotFound`）。他人のキーの失効は `ErrNotFound` で、キーは残る。
   - 認証の検索: 平文のハッシュで持ち主とキーを返す。失効後・未知のハッシュは `ErrUnauthorized`。`Disabled` の持ち主は検索自体は返り、ミドルウェアが弾く（検索で `Disabled` が分かること）。
   - 最終使用: `TouchAPIKeyLastUsed` で `last_used_at` が入る。失効済みのキーには入らない。
3. コメントで固定する挙動:
   - 更新: 本文が変わり、`body == nil` なら変わらない。別のアイテムの ID では `ErrNotFound`。アーカイブ済み・削除済みのアイテムでは `ErrNotFound`（`ensureActiveItemForWrite`）。
   - 削除: 削除でき、二度目は `ErrNotFound`。別のアイテムの ID では `ErrNotFound` でコメントが残る。アーカイブ済みのアイテムでは `ErrNotFound` で残る。
   - 取得: 存在するコメントを返し、別のアイテムの ID は `ErrNotFound`。
4. 本番コードは変えない。テストが本番の不具合を見つけた場合は、このカードでは直さず、失敗するテストを残さずに設計書へ記録して報告する（別カードの起票はこのカードでは行わない）。
5. 検証: `KANBAN_TEST_DSN` 付きで追加したテストが通ること、DSN なしでは skip されて全体が通ること、既存の失敗（基準の 33 件）が増えないこと。変異（`revoked_at IS NULL` を外す、`user_id` の条件を外す）で追加したテストが落ちること。

## 範囲外

- 上の「選ばないもの」と、フロントエンドのカバレッジ計測の導入。
- API キーの失効の仕様変更（パスワード変更時の失効など）。これは別のカード（セキュリティの起票済み）の範囲。
