# カード #333 テストカバレッジの不足を埋める（プラン）

設計: `docs/superpowers/specs/2026-12-17-card333-coverage-gaps-design.md`

共通: すべて `backend/internal/kanban`。テストは `mysqlTestDB(t, "")` と `mustInit`（`KANBAN_TEST_DSN` が無ければ skip）。DSN 付きのテストは同じ DB に対して並行実行しない（`-p 1`、背景の全件実行の完了を待つ）。本番コードは変えない。

## Task 0: 設計とプランのレビュー

- [x] 設計書 2 周（記述の確かさ、範囲と知見）
- [x] プラン 2 周（要件との対応と実行可能性、タスクの整合と知見）

## Task 1: 基準の失敗集合を取る（追加前）

- [x] `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true' go test -p 1 ./... > <scratchpad>/base333.txt` を、追加前のコードで実行し（出力先はリポジトリ外の絶対パス）、`grep "^--- FAIL" | sed 's/ (.*//' | sort` を `<scratchpad>/base333.names` に保存する（33 件前後は参考値。環境由来）。

## Task 2: API キーの MySQL テスト（新規 `api_key_integration_test.go`）

共通の準備: ユーザーは `CreateUser(ctx, UserCreateInput{LoginName, DisplayName, Password, Role})` で作る。`Password` は `validatePasswordLength` を通る長さ（例 `"member-pass-123456"`）。管理者 1 人と member 2 人を作る。`Disabled` は `UpdateUser(ctx, memberID, UserPatch{Disabled: &true}, adminID)` で、actor を管理者、対象を member にする（本人・最後の管理者は拒否される）。

- [x] `TestMySQLAPIKeyStoresOnlyTheHash`: 平文が `sbk_` 始まり。`user_api_keys` を直接 SELECT し、`key_hash` が `hashAPIKeyPlaintext(平文)`（64 文字）と一致、`key_prefix` が平文の先頭 12 文字、`name`・`key_prefix`・`key_hash` のどれにも平文全体が含まれない。名前: 前後の空白が除かれる、80 文字（rune）は成功、81 文字は `ErrInvalidUserInput`、日本語 80 文字は成功・81 文字は失敗、空・空白だけは `ErrInvalidUserInput`。
- [x] `TestMySQLAPIKeyListAndRevokeAreScopedToTheOwner`: 2 人が各 2 本。`ListAPIKeys` は自分の分だけを `id` の降順（`created_at` は同時刻になりうるので時刻に依存しない）で返す。他人のキーの失効は `ErrNotFound` でキーが残る（一覧と直接 SELECT で確認）。自分のキーを失効すると一覧から消え、`revoked_at` が入り、二重の失効は `ErrNotFound`。
- [x] `TestMySQLUserByAPIKeyHash`: 平文のハッシュで持ち主（`User.ID`）とキー（`APIKey.ID`）が返る。失効後・未知のハッシュは `ErrUnauthorized`。持ち主を `Disabled` にしても検索は返り、`User.Disabled` が真。
- [x] `TestMySQLTouchAPIKeyLastUsed`: 作成直後は `last_used_at` が NULL。`now` を非 UTC のロケーション（`time.FixedZone("JST", 9*3600)` の現在時刻）で渡して Touch し、DB から読んだ値と `UTC()` 同士で比較して厳密に（固定時刻、ナノ秒 0）比較する。DSN の `loc`・セッションの time_zone は UTC 前提。失効済みのキーは、エラーを返さず `last_used_at` が NULL のまま（直接 SELECT で確認）。

## Task 3: コメントの MySQL テスト（新規 `comment_crud_integration_test.go`。既存の `comment_integration_test.go` はページングの仕様なので変えない。SRP レビューで分けた。アーカイブ済み・削除済みは `TestMySQLUpdateCommentRejectsInactiveCards` / `TestMySQLDeleteCommentRejectsInactiveCards` に分けた）

準備: アイテムは `CreateItem(ctx, ItemInput{ColumnID: 1, Title: ...})`、コメントは `CreateComment`。削除済みは `DeleteItem`、アーカイブ済みは `UPDATE items SET archived_at=UTC_TIMESTAMP(3) WHERE id=?` の直接 UPDATE で作る（状態の設定だけ SQL。`archive_integration_test.go` に同じ作りがあれば合わせる）。

- [x] `TestMySQLUpdateComment`: 元と異なる本文で本文が変わる。別アイテムの ID・未知の ID は `ErrNotFound` で本文が変わらない（直接 SELECT）。アーカイブ済み・削除済みは `TestMySQLUpdateCommentRejectsInactiveCards` が `ErrNotFound` と本文の不変を確かめる。`body == nil` と同一本文は期待値にせず、実挙動を一時的に確かめて設計書の「見つかった不具合」へ記録する（テストには残さない）。
- [x] `TestMySQLDeleteComment`: 削除でき二度目は `ErrNotFound`、別アイテムの ID では `ErrNotFound` で残る。アーカイブ済み・削除済みは `TestMySQLDeleteCommentRejectsInactiveCards`。
- [x] `TestMySQLGetComment`: 取得でき、別アイテムの ID・未知の ID は `ErrNotFound`。

## Task 4: 検証と記録

- [x] `gofmt -l`、`go vet ./...`、`go test ./...`（DSN なし）。
- [x] DSN 付きで追加テストを単独で実行して通す。続けて `go test -p 1 ./...` の失敗名の集合を Task 1 の `base333.names` と `diff` し、差分が空であること。
- [x] 変異（1 つずつ入れて追加テストが落ちることを確かめ、`git checkout` で戻す）:
  1. `UserByAPIKeyHash` の `revoked_at IS NULL` を外す → `TestMySQLUserByAPIKeyHash`
  2. `RevokeAPIKey` の `revoked_at IS NULL` を外す → `TestMySQLAPIKeyListAndRevokeAreScopedToTheOwner`（二重の失効）
  3. `TouchAPIKeyLastUsed` の `revoked_at IS NULL` を外す → `TestMySQLTouchAPIKeyLastUsed`
  3b. `TouchAPIKeyLastUsed` で `now.UTC()` を `now` に変える → 生き残る（等価変異。ドライバが接続の `loc`（UTC）へ変換するため。実測で確認）
  4. `RevokeAPIKey` の `user_id` 条件を外す → `TestMySQLAPIKeyListAndRevokeAreScopedToTheOwner`（他人のキーの失効）
  5. `ListAPIKeys` の `user_id` 条件を外す → `TestMySQLAPIKeyListAndRevokeAreScopedToTheOwner`（一覧）
  6. `getCommentFrom` の `AND item_id=?` を外す → `TestMySQLGetComment` と `TestMySQLUpdateComment`（`UpdateComment` は UPDATE の前にこれで別アイテムを弾く。UPDATE 側の `item_id` 条件は到達できない冗長条件なので変異にしない）
  7. `DeleteComment` の `AND item_id=?` を外す → `TestMySQLDeleteComment`
  8a. `UpdateComment` の `ensureActiveItemForWrite` を外す → `TestMySQLUpdateCommentRejectsInactiveCards`（アーカイブ済み・削除済み）
  8b. `DeleteComment` の `ensureActiveItemForWrite` を外す → `TestMySQLDeleteCommentRejectsInactiveCards`（アーカイブ済み・削除済み）
- [x] `-coverprofile` を DSN 付きで取り直し、`go tool cover -func` で対象関数が 0% でなくなったことを確かめ、0% 関数の表（選ぶ・選ばない・理由）を設計書の該当節へ書き足す。
- [x] 設計書の「見つかった不具合」を実測で埋める。
- [x] `docs/verification.md` のバックエンドのテストの節に、追加した MySQL テストの名前を 1 行ずつ足す（既存の書式に合わせる）。

## Task 5: マージ後

- [ ] カード #333 へコメントを残す。内容: 追加したテスト名、見つかった不具合（あれば）、フロントエンドのカバレッジ計測ツールを導入していない旨。
