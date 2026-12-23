# マイグレーションの名前付きロックの定型を 1 つにまとめる 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/380?project=1

## 目的

`backend/internal/kanban` のマイグレーション 10 ファイルには、`GET_LOCK` でロックを取り、取れなければ busy のエラーを返し、`defer` で `RELEASE_LOCK` する同じ形の処理が手書きされている。違うのはロック名、待ち秒数、エラー文言だけである。これをヘルパー 1 つにまとめる。振る舞いは変えない。

## 変えないこと

- ロック名（10 個）。
- 待ち秒数（9 か所は 30、列名の改名だけ 120）。
- busy のエラー文言（10 個）。
- `GET_LOCK` のエラーを包まずに返すこと。結果は `int` で受けるので、`NULL` が返った場合は busy ではなく `Scan` のエラーになる。これも変えない。
- busy やエラーのときは `RELEASE_LOCK` を発行せず、後続の処理もしないこと。
- 取得と解放を `r.DB`（接続プール）で発行すること。
- 解放は呼び出し元の関数の終わりに `defer` で行うこと。呼び出し元の `ctx` を使い、解放の結果とエラーは捨てる。
- 公開している関数名と、`cmd/server/migrations.go` の呼び出し順。

## 変わること（決めたこと）

1. **SQL の書き方。** 9 か所はロック名と待ち秒数を SQL の文字列に直接書いている（`SELECT GET_LOCK('name', 30)`）。列名の改名はロック名をプレースホルダーで渡し、秒数は直接書いている。ヘルパーは両方をプレースホルダーで渡す（`SELECT GET_LOCK(?, ?)` / `SELECT RELEASE_LOCK(?)`）。結果は同じ。接続の設定（`mysqlconfig.ApplyStandardDriverFlags`）が `InterpolateParams = true` なので、ドライバーがクライアント側で値を埋め込み、サーバーに送る文は今の直接書きと同じになる（往復の回数も増えない）。ロック名は引用符などを含まない固定の文字列である。実 MySQL のテストも同じ設定を使う。

## 新しいファイル `backend/internal/kanban/migrate_lock.go`

`migrate_schema.go`（カード #379）はスキーマの確認と「無ければ足す」を持つ。ロックは起動が重なったときの排他で、変更の理由が違うので別のファイルにする。

```go
// migrateLockWaitSeconds は、マイグレーションが名前付きロックを待つ秒数の標準値。
const migrateLockWaitSeconds = 30

// acquireMigrateLock は名前付きロック name を最大 waitSeconds 秒待って取り、解放の関数を返す。
// 取れなければ busyMessage のエラーを返す（release は nil）。GET_LOCK のエラーは包まずに返す。
// 取得と解放は r.DB（接続プール）で発行するので、解放が取得と別の接続になることがある。
// release は ctx をそのまま使い、解放のエラーは捨てる。
func (r MySQLRepository) acquireMigrateLock(ctx context.Context, name string, waitSeconds int, busyMessage string) (release func(), err error) {
	var locked int
	if err := r.DB.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", name, waitSeconds).Scan(&locked); err != nil {
		return nil, err
	}
	if locked != 1 {
		return nil, errors.New(busyMessage)
	}
	return func() {
		_, _ = r.DB.ExecContext(ctx, "SELECT RELEASE_LOCK(?)", name)
	}, nil
}
```

呼び出し側は次の形にする。

```go
release, err := r.acquireMigrateLock(ctx, "scrumboard_perf_records_migrate", migrateLockWaitSeconds, "perf_records migrate lock busy")
if err != nil {
	return err
}
defer release()
```

- エラー文言は全文を渡す。`rename card tables lock busy` のように `migrate lock busy` で終わらないものがあり、ヘルパーで組み立てると文言を grep で追えなくなるためである。
- ロック名は今と同じく呼び出し側に文字列で書く。列名の改名は既存の定数 `renameCardColumnsLock` を渡し、秒数は `120` を直接渡す（30 秒より長い理由のコメントは呼び出し側に残す）。

## 置き換える場所

すべて `backend/internal/kanban`。秒数の「30」は `migrateLockWaitSeconds` を渡す。

| ファイル | 関数 | ロック名 | 秒 | busy の文言 |
| --- | --- | --- | --- | --- |
| `coverage_migrate.go` | `InitializeCoverageRecords` | `scrumboard_coverage_records_migrate` | 30 | `coverage_records migrate lock busy` |
| `perf_migrate.go` | `InitializePerfRecords` | `scrumboard_perf_records_migrate` | 30 | `perf_records migrate lock busy` |
| `recurring_migrate.go` | `InitializeRecurringRules` | `scrumboard_recurring_rules_migrate` | 30 | `recurring_rules migrate lock busy` |
| `sprint_migrate.go` | `InitializeSprints` | `scrumboard_sprints_migrate` | 30 | `sprints migrate lock busy` |
| `header_menu_migrate.go` | `InitializeHeaderMenu` | `scrumboard_workspace_header_menu_migrate` | 30 | `workspace_header_menu migrate lock busy` |
| `related_item_migrate.go` | `InitializeRelatedItems` | `scrumboard_item_related_items_migrate` | 30 | `item_related_items migrate lock busy` |
| `table_rename_migrate.go` | `RenameCardTablesToItems` | `scrumboard_rename_card_tables_to_items` | 30 | `rename card tables lock busy` |
| `list_filter_migrate.go` | `InitializeListFilter` | `scrumboard_workspace_list_filter_migrate` | 30 | `workspace_list_filter migrate lock busy` |
| `pr_link_migrate.go` | `InitializePRLinks` | `scrumboard_item_pr_links_migrate` | 30 | `item_pr_links migrate lock busy` |
| `column_rename_migrate.go` | `RenameCardColumnsToItems` | `renameCardColumnsLock`（`scrumboard_rename_card_columns_to_items`） | 120 | `rename card columns lock busy` |

コンパイル上の注意:

- 呼び出し元の関数の先頭で `err` が宣言されるので、`related_item_migrate.go` の `_, err := r.DB.ExecContext(...)` と `table_rename_migrate.go` の末尾の `_, err := r.DB.ExecContext(...)` は `=` に変える。
- `related_item_migrate.go` は `fmt` を使わなくなるので import を消す。ほかの 9 ファイルは `fmt` を使い続ける。

## 触らない場所と理由

`GET_LOCK` を使う本番コードは、上の 10 か所のほかに次の 3 か所がある。

| 場所 | 理由 |
| --- | --- |
| `board_revision_migrate.go` の `InitializeBoardRevision` | `*sql.Conn` で同じ接続に固定し、解放は呼び出し元の `ctx` が終わっていても実行できる別の `ctx`（5 秒）を使う。接続と解放の扱いが違う。 |
| `ai_project_chat_migrate.go` の `acquireProjectAIChatMigrateLock` / `releaseProjectAIChatMigrateLock` | `*sql.Conn` を使い、エラーを包み、`NULL` も busy にし、解放に失敗したら接続を捨てる。 |
| `ai_project_chat_image_repo.go` の `acquireNamedLock` | マイグレーションではなくアップロードの排他。`*sql.Conn` を使い、解放の結果を確かめる。 |

テスト（`ai_project_conversation_migrate_test.go`、`ai_project_chat_image_lock_test.go`）の中の `GET_LOCK` は、上の 2 つ目と 3 つ目を検証するもので、変えない。

## テスト

10 か所のロック名・秒数・文言・解放を確かめる既存のテストは無い（既存のテストはマイグレーションが成功することだけを確かめ、busy や解放は見ていない）。そこで、**置き換える前に** `migrate_lock_test.go` を足し、置き換える前のコードで通ることを確かめる。置き換えの後も同じテストを変えずに通す。

- DB を使わない偽の `database/sql` ドライバー（`sql.OpenDB`）で、実行された文を順に記録する。記録するときは、引数を `?` の位置に埋めた形（文字列は `'...'`、整数はそのまま）にする。置き換える前の直接書きと、置き換えた後のプレースホルダーが同じ記録になる。
- 行を返す型は `migrate_lock_test.go` に `migrateLockFakeRows` として足す。値を `driver.Value` で持ち、`nil` を渡すと `NULL` を返せるようにする。既にある `lockFakeRows`（`ai_project_chat_image_lock_test.go`）は値が `int64` で `NULL` を返せないので使わず、変えもしない。
- 10 か所を表にして並べ（関数、ロック名、秒数、busy の文言）、それぞれ次を確かめる。
  - `GET_LOCK` が 0: エラー文言が一致し、実行した文は `GET_LOCK` の 1 つだけ。
  - `GET_LOCK` がエラー: 返るエラーの文言がドライバーのエラーと同じ（包んでいない）で、実行した文は 1 つだけ。
  - `GET_LOCK` が `NULL`: busy の文言ではなく `Scan` のエラーになり、実行した文は 1 つだけ。
  - `GET_LOCK` が 1 で、次の文が失敗: 実行した文は `GET_LOCK`、失敗した文、`RELEASE_LOCK` の順の 3 つで、ロック名が合っている。解放が処理より後（関数の終わり）であることと、エラーで抜けても解放されることを確かめる。
  - `GET_LOCK` が 1 で、次の文が失敗すると同時に呼び出し元の `ctx` が取り消される: 実行した文は `GET_LOCK` と失敗した文の 2 つだけで、`RELEASE_LOCK` は無い。`database/sql` は終わった `ctx` の文をドライバーに渡さないので、解放が呼び出し元の `ctx` を使っていることを確かめられる。
- 偽のコネクターは `Connect` の回数を数え、どのケースでも 1 回であることを確かめる。取得と解放を `r.DB`（接続プール）で発行していれば、順に実行する文は 1 本の接続を使い回す。接続を固定する形（`r.DB.Conn`）に変わると 2 回になる。
- 足したテストは、実装を壊すと落ちることを確かめる（ロック名を 1 文字変える、`release()` を `defer` なしですぐ呼ぶ、解放の `ctx` を `context.WithoutCancel(ctx)` にする、接続を `r.DB.Conn` で固定する）。
- ヘルパーの SQL が実 MySQL で通ることは、10 か所を実行する既存のマイグレーションのテスト（`KANBAN_TEST_DSN` つき）で確かめる。
- `go build ./... && go vet ./... && go test -count=1 ./...`。

## 気をつける知見

- L-296（リファクタリングで検証が抜ける）: 名前と文言を 1 件ずつ書き写すので、置き換える前にテストを書く。
- L-449（包みの中で走ることを「呼ばれたか」だけで確かめない）: 文の順序まで確かめる。
- L-7600（変更の理由が違う経路を 1 つのヘルパーに載せない）、L-309（共通化しない判断は根拠ごと記録する）: `*sql.Conn` の 3 か所は載せず、理由を「触らない場所と理由」に書いた。
- L-1208（名前付きロックをプール越しに取る）: 今の 10 か所が当てはまる。このカードでは直さない（範囲外）。

## 範囲外

- **解放が取得と別の接続になりうる弱点。** `r.DB` は接続プールなので、`RELEASE_LOCK` が別の接続で実行されるとロックは解放されず、取った接続が閉じるまで残る。直すには `*sql.Conn` に固定し、後続の処理の接続の使い方も決める必要があるので、別のカードで扱う。
- 解放が呼び出し元の `ctx` を使うこと（`ctx` が終わると解放できない）。
- **待ち秒数とドライバーの読み取り期限の食い違い。** サーバーの接続は `mysqlconfig.ForServer` で `ReadTimeout` が 10 秒なので、`GET_LOCK` の 30 秒や 120 秒の待ちは、途中で読み取りのタイムアウトになると考えられる（コードから読んだもので、実行しては確かめていない）。振る舞いを変えるので、このカードでは秒数も期限も変えない。
- `*sql.Conn` を使うロックの共通化。
