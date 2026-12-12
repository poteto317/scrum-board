# カード #317 実装プラン: 起動時の全行ロックをやめる

設計書: docs/superpowers/specs/2026-12-12-card317-startup-backlog-lock-design.md

実 MySQL のテストは、使い捨ての MySQL 8.4 を起動し（開発用の DB は使わない）、`KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:<起動したポート>)/scrumboard_numbering_test?parseTime=true'` を付けて実行する。付けないとスキップされる。DB 名は `scrumboard_numbering_test` でなければならない（`mysqlTestDB` が検査する）。`items` の列とインデックスは `database/init/001_schema.sql` に既にあるので、`InitializeBacklogPositions` の ALTER は走らない。テストの前提として、それでも `InitializeBacklogPositions` を 1 回先に呼ぶ。

## Task 1: 判定関数の切り出し（振る舞いを変えない）

- [ ] `backlog_migration.go` に `backlogPositionsNeedBackfill(n, distinct int) bool`（`n >= 2 && distinct == 1`）を足し、既存の `if n < 2 || distinct != 1` をこの関数の否定に置き換える。ロックの挙動はまだ変えない。
- [ ] 表のテスト（`backlog_migration_test.go`、実 MySQL 不要）: `(0,0)`、`(1,1)`、`(2,1)`、`(2,2)`、`(3,1)`、`(3,2)` → `false,false,true,false,true,false`。
- [ ] `go test ./internal/kanban -run BacklogPositionsNeedBackfill -count=1` が緑。

## Task 2: 失敗するテスト（実 MySQL）

新規の `backlog_init_integration_test.go` に足す（既存の `backlog_integration_test.go` は変えない）。共通の準備: `mustInit(t, r)` のあと `r.InitializeBacklogPositions(ctx)` を 1 回呼ぶ。「保持」は別の `db.BeginTx` で `SELECT id FROM items WHERE id=1 FOR UPDATE` を実行し、テストの終わりに rollback する。結果の比較は、`SELECT id, backlog_position, updated_at FROM items ORDER BY id` の前後の一致で行う。

- [ ] `TestMySQLBacklogInitSkipsRowLocksWhenNoBackfillNeeded`（表: ①`n>=2 && distinct>1`、②`n==1`）。
  - ①: シードカード（id=1）に加えてカードを 2 件 `CreateItem` する（`nextBacklogPosition` で位置が異なる）。`ReorderBacklog` は使わない。準備のあとに `n >= 2` かつ `COUNT(DISTINCT backlog_position) > 1` を SELECT で確かめる。
  - ②: カードを足さない（シードの 1 件のまま）。`COUNT(*)==1` を SELECT で確かめる。
  - 保持している間に、`context.WithTimeout(ctx, 3*time.Second)` で `InitializeBacklogPositions` を呼び、成功を確かめる。`errors.Is(err, context.DeadlineExceeded)` なら失敗。比較は前後の一致。
  - Task 1 の後なので、ビルドは通る。現状のコードでは `lockAllCards` が保持された行を待ち、`context deadline exceeded`（ロック待ち）で赤になる。コンパイルエラーでないことを、出力で確かめる。
- [ ] `TestMySQLBacklogInitLocksWhenBackfillNeeded`（対のテスト）: `UPDATE items SET backlog_position=0, updated_at=updated_at` で全行を同じ値にし、保持している間に短い timeout で呼ぶと `errors.Is(err, context.DeadlineExceeded)` になる。保持を rollback したあと、前後の `(id, backlog_position, updated_at)` が同じ。このテストは現状のコードでも緑（ロックを取る既存の挙動を固定する）。下見を誤って常にスキップする変異で赤になる。
- [ ] `TestMySQLBacklogInitRechecksAfterWaitingForLocks`（並行）: 全行を同じ値にし、別トランザクションが 1 行を保持している間に起動側を goroutine で始め、既存の `waitForRowLockWaits`（`SHOW GLOBAL STATUS`）でロック待ちになったことを確かめる。固定の sleep は使わない。保持側が `backlog_position=id*10` に書き換えて commit したあと、起動側が nil で終わり、位置が上書きされていないこと。
- [ ] 0 件の起動（保持は使わない）: `FOREIGN_KEY_CHECKS` はセッション変数なので、`db.Conn(ctx)` で専用の接続を 1 本取り、その接続で `SET FOREIGN_KEY_CHECKS=0`、`DELETE FROM items`、`SET FOREIGN_KEY_CHECKS=1` の順に実行して閉じる（子表に孤児行が残るが、DB は次のテストが作り直す）。そのあと、`InitializeBacklogPositions` が成功し、`items` が空のままであること（受け入れ条件 3 の 0 件）。1 件は ② が受け持つ。
- [ ] 既存の `TestMySQLBacklogBackfillAllZeroPreservesUpdatedAt`（受け入れ条件 2）と `TestMySQLBacklogInitializeIdempotent`（受け入れ条件 4）はそのまま緑のまま。

## Task 3: 実装

- [ ] `*sql.DB` と `*sql.Tx` の両方で判定できるよう、最小のインターフェース `backlogRowQuerier` と、読み取りと判定をする `backlogNeedsBackfill(ctx, q)` を置く。`backfillIdenticalBacklogPositions` の先頭で、トランザクションの外（`db`）の下見をして、不要なら `return nil`。
- [ ] トランザクションの中は、`lockAllCards` の後の最初の通常 SELECT で再判定する。下見の値は持ち越さない（同じ関数を通す）。
- [ ] 関数のコメントに、二段の理由（下見はロックしない、最終判断はロック後、スナップショットの順序）を書く。

## Task 4: 検証

- [ ] `gofmt -l <変更したファイル>`、`go vet ./...`。
- [ ] 実 MySQL を付けて `go test ./internal/kanban -run 'Backlog' -count=1`。Task 2 のテストがすべて緑。
- [ ] 変異の確認: ① 下見を外す → `SkipsRowLocks` が赤。② 下見を常にスキップ（`return nil`）→ `LocksWhenBackfillNeeded` と `AllZeroPreservesUpdatedAt` が赤。③ ロック後の再判定を外す → `RechecksAfterWaitingForLocks` が赤。変異は戻す。
- [ ] 構造の確認: `backlogNeedsBackfill` の呼び出しが下見（`db`）とロック後（`tx`）の 2 か所であることを `grep` で確かめる。
- [ ] `go test ./... -count=1 -p 1`（実 MySQL を付ける。`cmd/rewrite-origins` のテストが同じ DB を読むので、パッケージを直列にする）。

## Task 5: 文書

- [ ] `docs/` を `backlog_position` / `InitializeBacklog` で grep 済み。`docs/superpowers/specs/2026-11-14-product-backlog-design.md` に起動時の補正の記述があるが、ロックの有無は書かれておらず、今回の変更と食い違わない。文書は変更しない。
