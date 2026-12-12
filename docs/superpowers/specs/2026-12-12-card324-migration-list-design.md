# 起動時のマイグレーションを、名前と順序を持つ一覧にする（カード #324）

## 目的

`backend/cmd/server/main.go` の `run()` は、`repo.X(...)` を 43 回呼び、2 回目以降を `if err == nil` でつないでいる。
順序はコードの並びとコメントだけで決まり、失敗してもどの段階かを示す名前が無い。
呼び出しを一覧にし、失敗した段階の名前がエラーに出るようにする。

## 決めたこと

1. 一覧は新しいファイル `backend/cmd/server/migrations.go` に置く（`buildHandler` のある `wiring.go` とは分ける）。
   - `type migrationStep struct { name string; run func(context.Context) error }`
   - `func migrationSteps(repo kanban.MySQLRepository, getenv func(string) string) []migrationStep`
   - `func runMigrations(ctx context.Context, steps []migrationStep) error`
2. 段階の名前は、呼ぶメソッドの名前と同じにする（例: `InitializeItemPositions`）。ログの名前からコードをそのまま検索できる。
3. 順序は今の並びのまま。今あるコメント（順序の理由）は、一覧の該当する行へ移す。
4. `runMigrations` は順に実行し、最初の失敗で止める。失敗は `fmt.Errorf("migration %s: %w", name, err)` で返す。
   `main` が今も `slog.Error("server stopped", "error", err)` で出すので、ここでは二重に出力しない。
5. `SeedAdminFromEnv` は `getenv` を渡すクロージャにして、一覧の最後に置く（今も最後の段階）。
6. `kanban.BumpBoardRevisionBestEffort` は一覧に入れない。エラーを返さない後処理で、全段階が成功したときだけ呼ぶ今の扱いを変えない。
7. 2 分の `migrationCtx` は変えない。
8. `README.md` の構成一覧に `cmd/server/migrations.go`（起動時マイグレーションの一覧と実行）の 1 行を足す。

## テスト（`backend/cmd/server/migrations_test.go`）

1. 一覧の名前の並びが、置き換える前の呼び出しの並び（テストに書く 43 個）と一致する。
2. 各段階の `run` が、名前と同じ `MySQLRepository` のメソッドである（`runtime.FuncForPC` で関数名を取る）。
   クロージャの `SeedAdminFromEnv` は、つながらない DB を渡して実行し、`count users` のエラーになることで確かめる。
3. `runMigrations` は、失敗した段階の名前を含むエラーを返し、`errors.Is` で元のエラーが取れ、後の段階を実行しない。
4. 全段階が成功すれば `nil` で、一覧の順に実行する。
5. `SeedAdminFromEnv` の段階は、渡した `getenv` で `AUTH_USER` と `ADMIN_INITIAL_PASSWORD` を読む（件数 0 を返す偽の DB を使う）。

## 変えないもの

- 各マイグレーションの中身と順序、起動の失敗の扱い。
- 変わるのは、失敗時のエラーの文言の先頭に `migration <名前>: ` が付くことだけ。

## 対象外

- マイグレーションの適用済み管理（版の記録）、並行起動の排他、中身の整理。
- 同じ順序を手で並べているテスト（`kanban` パッケージの移行の統合テスト）の置き換え。`cmd/server` の一覧は `kanban` から参照できないため。コメントの参照先だけを `migrations.go` に直す。

## 受け入れ条件

1. 一覧の並びが今の呼び出しの並びと一致し、比べるテストがある。
2. 失敗時に、段階の名前がログに出る。
3. `go vet ./...` と `go test ./...` が通る。実 MySQL に対してサーバーが起動し、マイグレーションが完走する。
   - 1 回目: `database/init/001_schema.sql` を適用した直後の新しい DB。`users` が空なので `AUTH_USER` と `ADMIN_INITIAL_PASSWORD` を指定する。
   - 2 回目: 1 回目の起動後の DB。
