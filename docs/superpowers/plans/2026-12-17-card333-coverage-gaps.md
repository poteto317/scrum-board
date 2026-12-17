# カード #333 テストカバレッジの不足を埋める（プラン）

設計: `docs/superpowers/specs/2026-12-17-card333-coverage-gaps-design.md`

## Task 0: 設計とプランのレビュー

- [ ] 設計書・プランをサブエージェントでレビューする（設計 2 周、プラン 2 周）

## Task 1: API キーの MySQL テスト

- [ ] `backend/internal/kanban/api_key_integration_test.go` を作る。ユーザーは `CreateUser`（`UserCreateInput`）で 2 人作る。
- [ ] `TestMySQLAPIKeyStoresOnlyTheHash`: 作成した平文が `sbk_` 始まり、`key_hash` が `hashAPIKeyPlaintext(平文)` と一致、`key_prefix` が平文の先頭 12 文字、テーブルのどの列にも平文が無い。名前の前後の空白が除かれ、空・81 文字は `ErrInvalidUserInput`。
- [ ] `TestMySQLAPIKeyListAndRevokeAreScopedToTheOwner`: 2 人が各 2 本。`ListAPIKeys` は自分の分だけを新しい順に返す。他人のキーの失効は `ErrNotFound` でキーが残る。自分のキーを失効すると一覧から消え、二重の失効は `ErrNotFound`。
- [ ] `TestMySQLUserByAPIKeyHash`: 平文のハッシュで持ち主とキーが返る。失効後・未知のハッシュは `ErrUnauthorized`。持ち主を `Disabled` にしても検索は返り、`User.Disabled` が真。
- [ ] `TestMySQLTouchAPIKeyLastUsed`: 作成直後は `LastUsedAt` が nil、Touch 後に入る。失効済みのキーは更新されない。

## Task 2: コメントの MySQL テスト

- [ ] `backend/internal/kanban/comment_integration_test.go` を作る。アイテムは `CreateItem`、コメントは `CreateComment`。
- [ ] `TestMySQLUpdateComment`: 本文が変わる、`nil` なら変わらない、別アイテムの ID・未知の ID は `ErrNotFound`、アーカイブ済み・削除済みのアイテムは `ErrNotFound` で本文が変わらない。
- [ ] `TestMySQLDeleteComment`: 削除でき二度目は `ErrNotFound`、別アイテムの ID では残る、アーカイブ済みのアイテムでは残る。
- [ ] `TestMySQLGetComment`: 取得でき、別アイテムの ID は `ErrNotFound`。

## Task 3: 検証

- [ ] `gofmt -l`、`go vet ./...`、`go test ./...`（DSN なし）。
- [ ] DSN 付きで追加テストを単独で実行して通す。全体の DSN 実行を基準（33 件）と比較し、新しい失敗が無いこと。
- [ ] 変異: `revoked_at IS NULL` の除去、`user_id` の条件の除去、`ensureActiveItemForWrite` の除去（または条件の緩和）で、対応するテストが落ちること。
- [ ] `docs/verification.md` に、追加したテストを書く。
- [ ] カバレッジ（`-coverprofile`）で、対象関数が 0% でなくなったことを確かめる。
