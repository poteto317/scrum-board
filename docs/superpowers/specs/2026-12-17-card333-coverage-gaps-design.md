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

1. 追加するのは MySQL の統合テスト。`api_key_integration_test.go` は新規、コメントは新規 `comment_crud_integration_test.go`（既存の `comment_integration_test.go` はカスケードとページングの仕様で、更新・削除・取得の関数は通していない。変更理由が違うので同居させない）。既存の `mysqlTestDB(t, "")` と `mustInit` を使い、`KANBAN_TEST_DSN` が無ければ skip する。ユーザーはリポジトリの `CreateUser`、アイテムは `CreateItem` で作る（直接 INSERT しない）。`Disabled` は `UpdateUser` で設定する。
2. API キーで固定する挙動:
   - 作成: 平文は `sbk_` で始まり、`key_hash` が平文の SHA-256 の 16 進（64 文字）と一致し、`key_prefix` が平文の先頭 12 文字と一致する。どの列にも平文は入っていない。名前は前後の空白を除き、空・81 文字以上は `ErrInvalidUserInput`。
   - 一覧: 自分の失効していないキーだけを新しい順に返す。他人のキーと失効済みは含まない。
   - 失効: 自分のキーは失効できる（二重の失効は `ErrNotFound`）。他人のキーの失効は `ErrNotFound` で、キーは残る。
   - 認証の検索: 平文のハッシュで持ち主とキーを返す。失効後・未知のハッシュは `ErrUnauthorized`。`Disabled` の持ち主は検索自体は返り、ミドルウェアが弾く（検索で `Disabled` が分かること）。
   - 最終使用: `TouchAPIKeyLastUsed` で `last_used_at` が入る。失効済みのキーにはエラーを返さず、`last_used_at` は NULL のまま（`ListAPIKeys` は失効分を返さないので、`user_api_keys` を直接 SELECT して確かめる）。
3. コメントで固定する挙動:
   - 更新: 元と異なる本文を渡すと本文が変わる。`body == nil` または同じ本文の場合、`ApplyStandardDriverFlags` は `clientFoundRows` を立てておらず `RowsAffected` が 0 になるため、`ErrNotFound`（404）になることを実測で確認済み（「見つかった不具合」節）。この挙動はテストで固定しない（不具合を固定してはいけない）。別のアイテムの ID では `ErrNotFound`。アーカイブ済み・削除済みのアイテムでは `ErrNotFound`（`ensureActiveItemForWrite`）。
   - 削除: 削除でき、二度目は `ErrNotFound`。別のアイテムの ID では `ErrNotFound` でコメントが残る。アーカイブ済み・削除済みのアイテムでは `ErrNotFound` で残る。
   - 取得: 存在するコメントを返し、別のアイテムの ID は `ErrNotFound`。
4. 本番コードは変えない。テストが本番の不具合を見つけた場合は、このカードでは直さず、失敗するテストを残さずに設計書へ記録して報告する（別カードの起票はこのカードでは行わない）。
5. 検証: `KANBAN_TEST_DSN` 付きで追加したテストが通ること、DSN なしでは skip されて全体が通ること、既存の失敗が増えないこと（`KANBAN_TEST_DSN` 付きで `go test -p 1 ./...` を追加前に流した失敗テスト名の集合（33 件、環境由来）と、追加後の集合を比較する）。変異で追加したテストが落ちること: `revoked_at IS NULL` を外す（`UserByAPIKeyHash`・`RevokeAPIKey`・`TouchAPIKeyLastUsed` の各々）、`user_id` の条件を外す、コメントの `item_id` 条件を外す、`ensureActiveItemForWrite` を無効化する。失敗集合の比較は、テスト名の差分が 0 件であることを合格条件にする。

## テストの作法（反映した知見）

- 順序: 複数キーは `created_at` が同時刻になりうるので、新しい順の期待値は `id` の降順にする（時刻に依存しない）。
- 時刻: `last_used_at` は非 UTC のロケーションの時刻で渡し（実装の `UTC()` 変換を検証する）、DB から読んだ値と `UTC()` 同士で比較する。タイムゾーンを固定して緑にしない（L-7620）。
- 挙動の固定: 疑わしい挙動（同一本文の更新）は期待値にしない。

## 0% 関数の一覧と選択

DSN 付き `go test -p 1 -coverprofile` で 0% だった主な関数と、このカードでの扱い。

| 関数 | 扱い | 理由 |
| --- | --- | --- |
| `CreateAPIKey` `ListAPIKeys` `RevokeAPIKey` `UserByAPIKeyHash` `TouchAPIKeyLastUsed` | 追加（実測 77.8〜100%） | 認証に直結。ハンドラのテストはメモリ実装越し |
| `GetComment` `UpdateComment` `DeleteComment` | 追加（実測 100% / 76.9% / 80.0%） | 書き込みの SQL と、アーカイブ済み・削除済みの拒否が未検証 |
| `cmd/server` の `main` `run` `env` | 選ばない | プロセスの起動。単体で固定する価値が低い |
| GCS 版 `BlobStorage`（`NewGCSBlobStorage` `Put` `Get` `Delete`） | 選ばない | 外部サービスが要る |
| AI チャットの MySQL 関数（`ai_chat.go`、`ai_project_chat_image_repo.go`、`ai_project_conversation*.go` ほか） | 次回以降 | 範囲が大きい。別の週に回す |
| `attachment.go` の `ListAttachments` `ListAttachmentObjectKeys*` `stripAttachmentFromBodiesTx` | 次回以降 | 添付の周辺。別の週に回す |
| `card_command_template_repo.go` の `ListCommandTemplateDefaults` `ReplaceCommandTemplateDefaults` | 次回以降 | 同上 |

残りの未到達（失敗しているテストが原因の 0% を含む）は、次週以降に回す。DSN 付き全件の失敗 33 件は環境由来で、追加前後で同一。

## 見つかった不具合

確認済み（使い捨て MySQL）: `UpdateComment` は、本文が現在と同じ場合も `body == nil` の場合も `ErrNotFound`（404）を返す。コメントは存在する。原因は、`UPDATE` の `RowsAffected` が値の変わった行数で、DSN に `clientFoundRows` が無いため 0 になること（`changed == 0` で `ErrNotFound`）。ユーザーが本文を変えずに保存すると 404 になる。このカードでは直さず、テストでも固定しない。報告に含める（別カードの起票は #333 の範囲外）。

変異の結果: 10 種のうち 9 種を検出。生き残った 1 種は `TouchAPIKeyLastUsed` の `now.UTC()` → `now` で、go-sql-driver が `time.Time` を接続の `loc`（UTC）へ変換して送るため等価（実装の `.UTC()` は冗長）。非 UTC 入力のテストは、その変換がどこかで行われることを固定する。

## フロントエンドのカバレッジ計測ツールの記録先

導入しない旨を、カード #333 のコメントに残す。

## 範囲外

- 上の「選ばないもの」と、フロントエンドのカバレッジ計測の導入。
- API キーの失効の仕様変更（パスワード変更時の失効など）。これは別のカード（セキュリティの起票済み）の範囲。
