# カード #336 資格情報の変更で API キーも失効する（プラン）

設計: `docs/superpowers/specs/2026-12-18-card336-revoke-api-keys-design.md`

設計とプランのレビュー（各 2 周）は `.claude/dev-flow/review-log.md` に記録する。

MySQL の統合テストは `cd backend && KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true' go test ./... -count=1 -p 1` の形で実行する（DB 名は `scrumboard_numbering_test` でないと `mysqlTestDB` が止まる。`-p 1` は DB のリセットが並行しないようにする。ポートは使う環境に合わせる）。`KANBAN_TEST_DSN is not set` で skip されていないことを、`-v` の出力で確かめる。

## Task 0: ベースライン

- [ ] 実装の前に、上のコマンドを流し、`^--- FAIL` のテスト名を並べ替えて保存する（既知の失敗。実装後の比較に使う）。

## Task 1: 失敗するテストを先に書く（バックエンド）

- [ ] MySQL のテストを、新規ファイル `credential_revocation_integration_test.go`（users 側の資格情報変更の責務なので、API キー契約の `api_key_integration_test.go` とは分ける）に足す。名前は `TestMySQLAPIKeysAre…`・`TestMySQLRevokeSessionsAndAPIKeysForUser`・`TestMySQLCredentialChange…` など。`api_key_integration_test.go` では、無効化済みオーナーの検証を `UpdateUser` から直接の `UPDATE users SET disabled = 1` に変える（`UpdateUser` がキーを失効させるようになったため）。書き方は既存にならう: `r := MySQLRepository{DB: mysqlTestDB(t, "")}`（呼ぶたびに DB を作り直すので、サブテストごとに呼ぶ）→ `mustInit(t, r)` → `apiKeyTestUser(t, r, login, role)`。失効済みの `revoked_at` が変わらないことは `readAPIKeyRow(t, r, id).Revoked` を前後で比べる。管理者の再設定・無効化は、`UpdateUser` の `actorID` に別の管理者を渡す（`validateUserMutation` が最後の管理者や自分自身の無効化を弾くため）。
  - 本人のパスワード変更、管理者の再設定、無効化で、そのユーザーの全キーが失効し、`UserByAPIKeyHash` が `ErrUnauthorized`。別のユーザーのキーは有効。表示名だけの更新では失効しない。失効済みキーの `revoked_at` は変わらない。無効化のあと再有効化してもキーは戻らない。
  - `RevokeSessionsAndAPIKeysForUser` で、全キーが失効し、セッションも消える。
  - キーが 0 件のユーザーでも、パスワード変更・`RevokeSessionsAndAPIKeysForUser` が成功する。
- [ ] HTTP のテストを `api_key_auth_test.go` に足す（`TestAPIKeysCRUDCookieOnly` の書き方にならう: `fresh()` と `NewHandler(repo)`、`seedAPIKey` で平文キー、Cookie 付きは `request(h, …)`、キーは `requestWithAPIKey` / `requestWithBearer`）。`change-password` と `logout-all` は Cookie 付きで呼び、そのあとキーで 401。管理者の再設定・無効化のあとも 401。管理者が自分自身のパスワードを変える（本人の `PATCH`、`currentPassword` 付き）と自分のキーが失効する。本人の `PATCH` をキーで認証して呼ぶと、使ったキー自身が失効し、応答は Cookie の再発行つきの 200。
- [ ] ここまでを実行し、新しいテストが失敗する（またはコンパイルできない）ことを確認する。

## Task 2: 実装（バックエンド）

- [ ] `api_key.go` に、`*sql.Tx` を受ける `revokeAPIKeysForUser(ctx, tx, userID)` を足す。引数の型を `*sql.Tx` にして、`*sql.DB` を渡せないようにする（トランザクション外に出る変異を型で防ぐ。実装中のレビューで、当初の `execer` interface は不要として削除した）。`user.go` には、セッションの削除とキーの失効をまとめる `revokeCredentialsForUser(ctx, tx, userID)` を置き、`ChangeOwnPassword`・`UpdateUser`・`RevokeSessionsAndAPIKeysForUser` の 3 経路がこれを呼ぶ（`UPDATE user_api_keys SET revoked_at = UTC_TIMESTAMP(3) WHERE user_id = ? AND revoked_at IS NULL`。0 件はエラーにしない。`RevokeAPIKey` の `ErrNotFound` を流用しない）。
- [ ] `user.go`: `ChangeOwnPassword` と `UpdateUser`（`passwordChanged` または `next.Disabled && !cur.Disabled` のとき。セッションを消す条件と同じ）で、セッションの削除と同じトランザクションで `revokeAPIKeysForUser` を呼ぶ。1 つのトランザクションでセッションの削除とキーの失効を行う公開メソッド `RevokeSessionsAndAPIKeysForUser(ctx, userID)` を足す。ロックの順序は全経路で `users`（`SELECT id FROM users WHERE id=? FOR UPDATE`。`ChangeOwnPassword`・`UpdateUser` は既に取っている）→ `sessions` → `user_api_keys` に統一する（L-811）。
- [ ] `model.go` の `Repository` に `RevokeSessionsAndAPIKeysForUser(ctx, userID) error` を足す。**同じ手順の中で**、`users_memory_test.go` のメモリ実装にも足す（足さないと全テストがコンパイルできない）: `m.apiKeys` を走査し、`UserID` が一致して `RevokedAt == nil` のものに現在時刻を入れる（0 件でも nil）。メモリ実装の `ChangeOwnPassword`（`DeleteSessionsForUser` を呼んでいる箇所）と `UpdateUser`（同じく、パスワード変更・無効化の分岐。条件は本番と同じ `patch.Password != nil` にそろえ、空文字は事前に `ErrInvalidUserInput` で弾かれる前提とする）でも同じ失効を行う。`revoked_at` の時刻は、本番は `UTC_TIMESTAMP(3)`、メモリは現在時刻で違うので、テストは時刻の値を検証せず、`Revoked` が入っているかだけを見る。`RevokeAPIKey` は 0 件で `ErrNotFound` を返すので使わない。
- [ ] `auth_handler.go` の `logoutAll` で、`DeleteSessionsForUser` の代わりに `RevokeSessionsAndAPIKeysForUser` を呼ぶ。失敗したら `fail` で返す。
- [ ] Task 1 のテストが通る。
- 既知の制約（設計書に書く）: 失効のあとに、処理中の別のリクエストが `CreateAPIKey` で作ったキーは有効のまま残る（窓は処理中の 1 リクエスト分。同じ操作をもう一度行えば閉じる）。`CreateAPIKey` の変更とテストでの固定は範囲外。
- 原子性のテスト（実装時に追加）: 別接続でキーの行ロックを握り、期限つき ctx で失効の UPDATE を失敗させ、全体がロールバックされることを確かめる。トリガーは権限（SUPER）が要るので使わない。

## Task 3: フロントエンド（テスト先行）

- [ ] `settings.spec.ts` に、パスワード変更の成功で `listAPIKeys` が再度呼ばれて一覧が更新され、文言が「パスワードを変更しました。他の端末のセッションと API キーは無効です。」になるテストを足す。実装前に失敗することを確認する。
- [ ] `settings.ts`（346 行目付近の成功の文言）の `changePassword` 成功時に、作成直後に 1 度だけ表示するキーのバナーを閉じ（`dismissMintedKey()`。失効したキーの平文を画面に残さない）、`reloadAPIKeys()` を呼び、文言を変える。失敗時はどちらも呼ばない。`settings.spec.ts` に、バナーが消えるテストと、失敗時に再取得しないテストも足す。

## Task 4: 文書

- [ ] `SECURITY.md`: Password change の節（40〜44 行目付近）に、パスワード変更・管理者の再設定・無効化・全端末ログアウトで、そのユーザーの API キーも失効する（取り消せない、再有効化でも戻らない、Firebase ユーザーは全端末ログアウト・再設定・無効化のときだけ）ことを足す。User API key の行（24 行目付近）に、失効のきっかけを足す。
- [ ] `docs/openapi.yaml`: `POST /api/auth/logout-all`、`POST /api/auth/change-password`、`PATCH /api/users/{id}`（「全セッション削除」と書いてある説明）の説明に、キーも失効することを足す。スキーマは変えない。
- [ ] `docs/verification.md` に、確認項目（失効の対象と対象外、取り消せないこと、キーの作り直し、実行したテスト名 `TestMySQLAPIKeys…`）を足す。

## Task 5: 検証

- [ ] `cd frontend && npm test -- --watch=false && npm run build`（`package.json` の `test` と `build` を確認する）。
- [ ] `cd backend && go vet ./... && ` 上の DSN つきの `go test ./... -count=1 -p 1`。失敗したテスト名を Task 0 の保存と比べ、新しい失敗が 0 件であること。
- [ ] 失効の SQL を壊す変異（`user_id` 条件の削除、`revoked_at IS NULL` の削除、`UpdateUser` の無効化の分岐の削除、`logoutAll` を `DeleteSessionsForUser` に戻す）で、テストが落ちることを確認する。
