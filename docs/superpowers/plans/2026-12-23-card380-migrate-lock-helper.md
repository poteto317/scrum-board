# マイグレーションの名前付きロックの共通化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** マイグレーション 10 か所の `GET_LOCK` → busy → `defer RELEASE_LOCK` の手書きを、ヘルパー 1 つの呼び出しに置き換える（振る舞いは変えない）。

**Architecture:** `backend/internal/kanban/migrate_lock.go` に `acquireMigrateLock` を足し、解放の関数を返す。置き換える前に、DB を使わない偽の `database/sql` ドライバーのテストで 10 か所の今の振る舞いを固定し、置き換えの後も同じテストを変えずに通す。

**Tech Stack:** Go 1.26、`database/sql`、MySQL（実 MySQL テストは `KANBAN_TEST_DSN`）。

設計書: `docs/superpowers/specs/2026-12-23-card380-migrate-lock-helper-design.md`

## Global Constraints

- ロック名、待ち秒数（9 か所は 30、列名の改名は 120）、busy のエラー文言は変えない。
- `GET_LOCK` のエラーは包まずに返す。結果は `int` で受ける（`NULL` は `Scan` のエラー）。
- 取得と解放は `r.DB`（接続プール）で発行する。解放は呼び出し元の `ctx` を使い、結果とエラーは捨てる。
- 解放は呼び出し元の関数の終わりに `defer` で行う。`defer` の位置は busy の判定の直後のまま。
- 公開している関数名と `cmd/server/migrations.go` は変えない。
- `board_revision_migrate.go`、`ai_project_chat_migrate.go`、`ai_project_chat_image_repo.go`、既存のテストは変えない。
- コミット・push・stash はしない。
- 気をつける知見: L-296、L-449、L-7600、L-309、L-1208。

---

### Task 1: 今の振る舞いを固定するテストを、置き換える前のコードに足す

**Files:**
- Create: `backend/internal/kanban/migrate_lock_test.go`

**Interfaces:**
- Consumes: `MySQLRepository` の 10 個の公開メソッド（どれも `func(context.Context) error`）。
- Produces: テストだけ（`TestMigrateLock`）。ヘルパーは直接呼ばないので、置き換える前のコードでコンパイルできる。

- [ ] **Step 1: テストを書く。**

```go
package kanban

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

// migrateLockFake is a database/sql driver without a database. GET_LOCK answers lockValue (or
// lockErr), RELEASE_LOCK succeeds, and every other statement fails with errMigrateLockWork.
// It records the statements with their arguments filled in, so SQL with inlined values and SQL
// with placeholders record the same text.
type migrateLockFake struct {
	lockValue driver.Value
	lockErr   error
	onWork    func() // runs when a statement other than the lock ones is executed
	opened    int
	sqls      []string
}

var errMigrateLockWork = errors.New("work failed")

func (f *migrateLockFake) Connect(context.Context) (driver.Conn, error) {
	f.opened++
	return migrateLockFakeConn{f}, nil
}
func (f *migrateLockFake) Driver() driver.Driver { return nil }

func (f *migrateLockFake) record(query string, args []driver.NamedValue) string {
	for _, a := range args {
		v := fmt.Sprint(a.Value)
		if s, ok := a.Value.(string); ok {
			v = "'" + s + "'"
		}
		query = strings.Replace(query, "?", v, 1)
	}
	f.sqls = append(f.sqls, query)
	return query
}

func (f *migrateLockFake) work() error {
	if f.onWork != nil {
		f.onWork()
	}
	return errMigrateLockWork
}

type migrateLockFakeConn struct{ f *migrateLockFake }

func (c migrateLockFakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not supported")
}
func (c migrateLockFakeConn) Begin() (driver.Tx, error) { return nil, errors.New("not supported") }
func (c migrateLockFakeConn) Close() error              { return nil }

func (c migrateLockFakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if strings.HasPrefix(c.f.record(query, args), "SELECT GET_LOCK(") {
		if c.f.lockErr != nil {
			return nil, c.f.lockErr
		}
		return &migrateLockFakeRows{val: c.f.lockValue}, nil
	}
	return nil, c.f.work()
}

func (c migrateLockFakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if strings.HasPrefix(c.f.record(query, args), "SELECT RELEASE_LOCK(") {
		return driver.RowsAffected(0), nil
	}
	return nil, c.f.work()
}

// migrateLockFakeRows is one row with one value; a nil val is NULL.
type migrateLockFakeRows struct {
	val  driver.Value
	done bool
}

func (r *migrateLockFakeRows) Columns() []string { return []string{"v"} }
func (r *migrateLockFakeRows) Close() error      { return nil }
func (r *migrateLockFakeRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.val
	return nil
}

// Every migration that takes its named lock through the pool keeps its lock name, wait time,
// busy message and release behavior.
func TestMigrateLock(t *testing.T) {
	migrations := []struct {
		name string
		run  func(MySQLRepository, context.Context) error
		lock string
		wait int
		busy string
	}{
		{"InitializeCoverageRecords", MySQLRepository.InitializeCoverageRecords, "scrumboard_coverage_records_migrate", 30, "coverage_records migrate lock busy"},
		{"InitializePerfRecords", MySQLRepository.InitializePerfRecords, "scrumboard_perf_records_migrate", 30, "perf_records migrate lock busy"},
		{"InitializeRecurringRules", MySQLRepository.InitializeRecurringRules, "scrumboard_recurring_rules_migrate", 30, "recurring_rules migrate lock busy"},
		{"InitializeSprints", MySQLRepository.InitializeSprints, "scrumboard_sprints_migrate", 30, "sprints migrate lock busy"},
		{"InitializeHeaderMenu", MySQLRepository.InitializeHeaderMenu, "scrumboard_workspace_header_menu_migrate", 30, "workspace_header_menu migrate lock busy"},
		{"InitializeRelatedItems", MySQLRepository.InitializeRelatedItems, "scrumboard_item_related_items_migrate", 30, "item_related_items migrate lock busy"},
		{"RenameCardTablesToItems", MySQLRepository.RenameCardTablesToItems, "scrumboard_rename_card_tables_to_items", 30, "rename card tables lock busy"},
		{"InitializeListFilter", MySQLRepository.InitializeListFilter, "scrumboard_workspace_list_filter_migrate", 30, "workspace_list_filter migrate lock busy"},
		{"InitializePRLinks", MySQLRepository.InitializePRLinks, "scrumboard_item_pr_links_migrate", 30, "item_pr_links migrate lock busy"},
		{"RenameCardColumnsToItems", MySQLRepository.RenameCardColumnsToItems, "scrumboard_rename_card_columns_to_items", 120, "rename card columns lock busy"},
	}
	for _, m := range migrations {
		getLock := fmt.Sprintf("SELECT GET_LOCK('%s', %d)", m.lock, m.wait)
		releaseLock := fmt.Sprintf("SELECT RELEASE_LOCK('%s')", m.lock)
		// run calls the migration against fake; cancelOnWork cancels its context when the work fails.
		run := func(t *testing.T, fake *migrateLockFake, cancelOnWork bool) error {
			t.Helper()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if cancelOnWork {
				fake.onWork = cancel
			}
			db := sql.OpenDB(fake)
			defer db.Close()
			err := m.run(MySQLRepository{DB: db}, ctx)
			// One connection: nothing keeps a connection to itself while the work runs.
			if fake.opened != 1 {
				t.Fatalf("opened %d connections, want 1", fake.opened)
			}
			return err
		}
		t.Run(m.name+"/busy", func(t *testing.T) {
			fake := &migrateLockFake{lockValue: int64(0)}
			err := run(t, fake, false)
			if err == nil || err.Error() != m.busy {
				t.Fatalf("err = %v, want %q", err, m.busy)
			}
			if want := []string{getLock}; !slices.Equal(fake.sqls, want) {
				t.Fatalf("statements = %q, want %q", fake.sqls, want)
			}
		})
		t.Run(m.name+"/get lock error", func(t *testing.T) {
			fake := &migrateLockFake{lockErr: errors.New("connection lost")}
			err := run(t, fake, false)
			if err == nil || err.Error() != "connection lost" {
				t.Fatalf("err = %v, want the driver's error unwrapped", err)
			}
			if want := []string{getLock}; !slices.Equal(fake.sqls, want) {
				t.Fatalf("statements = %q, want %q", fake.sqls, want)
			}
		})
		t.Run(m.name+"/get lock null", func(t *testing.T) {
			fake := &migrateLockFake{lockValue: nil}
			err := run(t, fake, false)
			if err == nil || !strings.Contains(err.Error(), "converting NULL to int") {
				t.Fatalf("err = %v, want a scan error", err)
			}
			if want := []string{getLock}; !slices.Equal(fake.sqls, want) {
				t.Fatalf("statements = %q, want %q", fake.sqls, want)
			}
		})
		t.Run(m.name+"/released after the work", func(t *testing.T) {
			fake := &migrateLockFake{lockValue: int64(1)}
			if err := run(t, fake, false); !errors.Is(err, errMigrateLockWork) {
				t.Fatalf("err = %v, want %v", err, errMigrateLockWork)
			}
			if len(fake.sqls) != 3 || fake.sqls[0] != getLock || fake.sqls[2] != releaseLock {
				t.Fatalf("statements = %q, want %q, the work, %q", fake.sqls, getLock, releaseLock)
			}
		})
		t.Run(m.name+"/release uses the caller's context", func(t *testing.T) {
			fake := &migrateLockFake{lockValue: int64(1)}
			if err := run(t, fake, true); !errors.Is(err, errMigrateLockWork) {
				t.Fatalf("err = %v, want %v", err, errMigrateLockWork)
			}
			// database/sql does not hand a statement with a done context to the driver.
			if len(fake.sqls) != 2 || fake.sqls[0] != getLock {
				t.Fatalf("statements = %q, want %q and the work only", fake.sqls, getLock)
			}
		})
	}
}
```

- [ ] **Step 2: 置き換える前のコードで通ることを確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend && go test -count=1 -run 'TestMigrateLock$' -v ./internal/kanban/ | grep -c -- '    --- PASS'
```

期待: `50`（10 か所 × 5 ケース）。`-v` の出力に `FAIL` が無い。通らない場合は、テストが今の振る舞いと食い違っているので、実装ではなくテストを直す。

### Task 2: ヘルパーを足して 10 か所を置き換える

**Files:**
- Create: `backend/internal/kanban/migrate_lock.go`
- Modify: `backend/internal/kanban/` の `coverage_migrate.go` `perf_migrate.go` `recurring_migrate.go` `sprint_migrate.go` `header_menu_migrate.go` `related_item_migrate.go` `table_rename_migrate.go` `list_filter_migrate.go` `pr_link_migrate.go` `column_rename_migrate.go`

**Interfaces:**
- Produces: `const migrateLockWaitSeconds = 30`、`func (r MySQLRepository) acquireMigrateLock(ctx context.Context, name string, waitSeconds int, busyMessage string) (release func(), err error)`

- [ ] **Step 1: ヘルパーを作る。**

```go
package kanban

import (
	"context"
	"errors"
)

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

- [ ] **Step 2: 10 か所を置き換える。** 各関数で、`var locked int` から `defer r.DB.ExecContext(... RELEASE_LOCK ...)` の行までを、下のコードに置き換える。前後の行（空行、後続の処理）は変えない。

`coverage_migrate.go`（`InitializeCoverageRecords`）:

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_coverage_records_migrate", migrateLockWaitSeconds, "coverage_records migrate lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`perf_migrate.go`（`InitializePerfRecords`）:

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_perf_records_migrate", migrateLockWaitSeconds, "perf_records migrate lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`recurring_migrate.go`（`InitializeRecurringRules`）:

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_recurring_rules_migrate", migrateLockWaitSeconds, "recurring_rules migrate lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`sprint_migrate.go`（`InitializeSprints`）:

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_sprints_migrate", migrateLockWaitSeconds, "sprints migrate lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`header_menu_migrate.go`（`InitializeHeaderMenu`）:

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_workspace_header_menu_migrate", migrateLockWaitSeconds, "workspace_header_menu migrate lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`related_item_migrate.go`（`InitializeRelatedItems`）。直後の `_, err := r.DB.ExecContext(ctx, cardRelatedItemsDDL)` は `:=` を `=` にし、import を `"context"` だけにする。

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_item_related_items_migrate", migrateLockWaitSeconds, "item_related_items migrate lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`table_rename_migrate.go`（`RenameCardTablesToItems`）。末尾の行は `_, err = r.DB.ExecContext(ctx, "RENAME TABLE "+strings.Join(clauses, ", "))` にする（ループの中の `:=` は変えない）。

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_rename_card_tables_to_items", migrateLockWaitSeconds, "rename card tables lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`list_filter_migrate.go`（`InitializeListFilter`）:

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_workspace_list_filter_migrate", migrateLockWaitSeconds, "workspace_list_filter migrate lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`pr_link_migrate.go`（`InitializePRLinks`）:

```go
	release, err := r.acquireMigrateLock(ctx, "scrumboard_item_pr_links_migrate", migrateLockWaitSeconds, "item_pr_links migrate lock busy")
	if err != nil {
		return err
	}
	defer release()
```

`column_rename_migrate.go`（`RenameCardColumnsToItems`）。待ち秒数のコメントは残す。定数 `renameCardColumnsLock` はそのまま使う。

```go
	// Longer than other migrates (30s): this path may ALTER many tables under one lock.
	release, err := r.acquireMigrateLock(ctx, renameCardColumnsLock, 120, "rename card columns lock busy")
	if err != nil {
		return err
	}
	defer release()
```

- [ ] **Step 3: 整形・ビルド・テストを確かめる。** テストファイルは Task 1 から変えない。

```sh
cd /Users/mash/Desktop/scrum-board/backend && gofmt -l internal/kanban/migrate_lock.go internal/kanban/migrate_lock_test.go && go build ./... && go vet ./... && go test -count=1 -run 'TestMigrateLock$' ./internal/kanban/
```

期待: `gofmt -l` は何も出さず、最後が `ok`。`gofmt` の対象は新しい 2 ファイルに絞る。`internal/kanban` には置き換える前から整形の差があるファイルが多く（置き換える対象の一部も含む）、それらは整形しない。

- [ ] **Step 4: 手書きが残っていないことを確かめる。**

```sh
cd /Users/mash/Desktop/scrum-board/backend/internal/kanban && grep -n "GET_LOCK(" $(ls *.go | grep -v _test)
```

期待: `GET_LOCK` を実行する行は `migrate_lock.go`、`board_revision_migrate.go`、`ai_project_chat_migrate.go`、`ai_project_chat_image_repo.go` だけ（ほかはコメント）。

### Task 3: テストが実装の破損で落ちることを確かめる

**Files:** 一時的に `migrate_lock.go` と `perf_migrate.go` を変え、1 つ確かめるごとに控えから戻す（`git checkout` は使わない。未コミットの変更が消える）。`migrate_lock.go` は未追跡で `git diff` に出ないので、戻ったことは `cmp` で確かめる。

変異の前に控えを取る（`$SCRATCH` はセッションのスクラッチパッド）。

```sh
cd /Users/mash/Desktop/scrum-board/backend/internal/kanban
LOCK_BAK=$(mktemp "$SCRATCH/migrate_lock.XXXXXX") && cp migrate_lock.go "$LOCK_BAK"
PERF_BAK=$(mktemp "$SCRATCH/perf_migrate.XXXXXX") && cp perf_migrate.go "$PERF_BAK"
```

各 Step の「戻す」は、次の 2 行で行う（`cmp` が何も出さずに成功すれば戻っている）。

```sh
cp "$LOCK_BAK" migrate_lock.go && cp "$PERF_BAK" perf_migrate.go
cmp "$LOCK_BAK" migrate_lock.go && cmp "$PERF_BAK" perf_migrate.go
```

毎回のコマンド:

```sh
cd /Users/mash/Desktop/scrum-board/backend && go test -count=1 -run 'TestMigrateLock$' ./internal/kanban/
```

- [ ] **Step 1: ロック名。** `perf_migrate.go` のロック名を `scrumboard_perf_record_migrate` にする。期待: `InitializePerfRecords` の 5 ケースが FAIL。戻す。
- [ ] **Step 2: 解放の時期。** `perf_migrate.go` の `defer release()` を `release()` にする。期待: `InitializePerfRecords` の `released_after_the_work` と `release_uses_the_caller's_context` が FAIL。戻す。
- [ ] **Step 3: 解放の ctx。** `migrate_lock.go` の解放の行を `_, _ = r.DB.ExecContext(context.WithoutCancel(ctx), "SELECT RELEASE_LOCK(?)", name)` にする。期待: 各関数の `release_uses_the_caller's_context` が FAIL。戻す。
- [ ] **Step 4: 接続の固定。** `acquireMigrateLock` の本体を次にする。期待: 各関数の `released_after_the_work` と `release_uses_the_caller's_context` が `opened 2 connections, want 1` で FAIL。戻す。

```go
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	var locked int
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", name, waitSeconds).Scan(&locked); err != nil {
		conn.Close()
		return nil, err
	}
	if locked != 1 {
		conn.Close()
		return nil, errors.New(busyMessage)
	}
	return func() {
		_, _ = conn.ExecContext(ctx, "SELECT RELEASE_LOCK(?)", name)
		conn.Close()
	}, nil
```

- [ ] **Step 5: 戻っていることを確かめる。** 2 ファイルの `cmp` が成功し、上のコマンドが `ok`。

### Task 4: 全体の検証

**Files:** なし（確認だけ）

- [ ] **Step 1: DB なしの全件。**

```sh
cd /Users/mash/Desktop/scrum-board/backend && go build ./... && go vet ./... && go test -count=1 ./...
```

期待: すべて `ok`。

- [ ] **Step 2: 実 MySQL の全件（1 回だけ。約 6 分）。** 起動済みのコンテナ `scrumboard-test-mysql`（127.0.0.1:3308）を使う。コンテナは消さない・止めない。バックグラウンドで実行する。

```sh
cd /Users/mash/Desktop/scrum-board/backend && KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3308)/scrumboard_numbering_test?parseTime=true' go test -count=1 ./...
```

期待: 失敗は `TestReplaceAndAppendProjectAITurnRollsBackOnInsertFailureMySQL`（トリガーを作る権限が無い。Error 1419）だけ。10 か所のマイグレーションはこの中で実行される。
