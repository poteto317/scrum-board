# 起動時のマイグレーション一覧（カード #324）実装プラン

設計書: `docs/superpowers/specs/2026-12-12-card324-migration-list-design.md`

**目的:** `run()` の 43 回の呼び出しを、名前と順序を持つ一覧とループにする。順序は変えない。

**気をつける知見:** L-791（列の追加より先に、その列を読む初期化を走らせない → 順序を 1 つも変えない）、L-7520（ソースの行順を grep するテストにしない → 一覧の値を直接調べる）。

## タスク 1: 一覧と実行（`backend/cmd/server`）

ファイル: `migrations.go`（新規）、`migrations_test.go`（新規）、`main.go`（変更）

- [ ] `migrations_test.go` を書く。

```go
package main

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"scrumboard/internal/kanban"
)

// startupOrder is the order run() called the migrations in before they became a list.
var startupOrder = []string{
	"RenameCardTablesToItems",
	"RenameCardColumnsToItems",
	"InitializeItemPositions",
	"InitializeItemOffsetY",
	"InitializeProjects",
	"InitializeSprints",
	"InitializeRecurringRules",
	"InitializeCoverageRecords",
	"InitializePerfRecords",
	"InitializeBoardSettings",
	"InitializeBacklogPositions",
	"InitializePRLinks",
	"InitializeRelatedItems",
	"InitializeLabels",
	"InitializeNumbers",
	"InitializeAssignee",
	"InitializeCloseReason",
	"InitializeDueAt",
	"InitializeDeletedAt",
	"InitializeItemSearchIndexes",
	"InitializeSolution",
	"InitializeFavorite",
	"InitializeArchive",
	"InitializeHistory",
	"InitializeCommandTemplates",
	"InitializeItemTemplates",
	"InitializeRoadmapNodes",
	"InitializeItemCommandTemplates",
	"InitializeListFilter",
	"InitializeHeaderMenu",
	"InitializeWeeklyReports",
	"InitializeComments",
	"InitializeAIChat",
	"InitializeUsers",
	"InitializeProjectAIChat",
	"InitializeSessions",
	"InitializeUserAPIKeys",
	"InitializeSecurityAuditEvents",
	"EnsureSessionIDsHashed",
	"InitializeItemACL",
	"InitializeItemAttachments",
	"InitializeBoardRevision",
	"SeedAdminFromEnv",
}

func TestMigrationStepsKeepTheStartupOrder(t *testing.T) {
	var got []string
	for _, step := range migrationSteps(kanban.MySQLRepository{}, func(string) string { return "" }) {
		got = append(got, step.name)
	}
	if !slices.Equal(got, startupOrder) {
		t.Errorf("steps = %q\nwant %q", got, startupOrder)
	}
}

func TestEachMigrationStepCallsTheMethodItIsNamedAfter(t *testing.T) {
	// Nothing listens on port 1: a step that reaches the database fails at once.
	db, err := sql.Open("mysql", "nobody:x@tcp(127.0.0.1:1)/none")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, step := range migrationSteps(kanban.MySQLRepository{DB: db}, func(string) string { return "" }) {
		if step.name == "SeedAdminFromEnv" { // a closure, so it is checked by what it does
			if err := step.run(t.Context()); err == nil || !strings.HasPrefix(err.Error(), "count users:") {
				t.Errorf("%s: err = %v, want the user count to fail", step.name, err)
			}
			continue
		}
		method := strings.TrimSuffix(runtime.FuncForPC(reflect.ValueOf(step.run).Pointer()).Name(), "-fm")
		if !strings.HasSuffix(method, ".MySQLRepository."+step.name) {
			t.Errorf("step %s runs %s", step.name, method)
		}
	}
}

func TestRunMigrationsStopsAtTheFirstFailureAndNamesIt(t *testing.T) {
	boom := errors.New("boom")
	var ran []string
	step := func(name string, err error) migrationStep {
		return migrationStep{name, func(context.Context) error { ran = append(ran, name); return err }}
	}
	err := runMigrations(t.Context(), []migrationStep{step("first", nil), step("second", boom), step("third", nil)})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "second") {
		t.Errorf("err = %v, want boom named after the second step", err)
	}
	if want := []string{"first", "second"}; !slices.Equal(ran, want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
}

func TestRunMigrationsRunsEveryStepInOrder(t *testing.T) {
	var ran []string
	step := func(name string) migrationStep {
		return migrationStep{name, func(context.Context) error { ran = append(ran, name); return nil }}
	}
	if err := runMigrations(t.Context(), []migrationStep{step("first"), step("second")}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"first", "second"}; !slices.Equal(ran, want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
}
```

- [ ] `go test ./cmd/server -run Migration` が、`migrationSteps` 未定義で失敗することを確かめる。
- [ ] `migrations.go` を書く。

```go
package main

import (
	"context"
	"fmt"

	"scrumboard/internal/kanban"
)

// migrationStep is one startup migration. name is the method it calls, so a log line leads to the code.
type migrationStep struct {
	name string
	run  func(context.Context) error
}

// migrationSteps lists the startup migrations in the order they must run. Add a new one after
// everything it depends on.
func migrationSteps(repo kanban.MySQLRepository, getenv func(string) string) []migrationStep {
	return []migrationStep{
		{"RenameCardTablesToItems", repo.RenameCardTablesToItems},
		// L-791: rename columns before Initialize* so CREATE IF NOT EXISTS / app SQL see item_* names.
		{"RenameCardColumnsToItems", repo.RenameCardColumnsToItems},
		{"InitializeItemPositions", repo.InitializeItemPositions},
		{"InitializeItemOffsetY", repo.InitializeItemOffsetY},
		// Projects exist before active_project_id is seeded inside board settings.
		{"InitializeProjects", repo.InitializeProjects},
		{"InitializeSprints", repo.InitializeSprints},
		{"InitializeRecurringRules", repo.InitializeRecurringRules},
		{"InitializeCoverageRecords", repo.InitializeCoverageRecords},
		{"InitializePerfRecords", repo.InitializePerfRecords},
		{"InitializeBoardSettings", repo.InitializeBoardSettings},
		{"InitializeBacklogPositions", repo.InitializeBacklogPositions},
		{"InitializePRLinks", repo.InitializePRLinks},
		{"InitializeRelatedItems", repo.InitializeRelatedItems},
		{"InitializeLabels", repo.InitializeLabels},
		{"InitializeNumbers", repo.InitializeNumbers},
		// Assignee column must exist before history baseline scans cardFields.
		{"InitializeAssignee", repo.InitializeAssignee},
		{"InitializeCloseReason", repo.InitializeCloseReason},
		{"InitializeDueAt", repo.InitializeDueAt},
		{"InitializeDeletedAt", repo.InitializeDeletedAt},
		// After InitializeDeletedAt: the indexes include items.deleted_at.
		{"InitializeItemSearchIndexes", repo.InitializeItemSearchIndexes},
		{"InitializeSolution", repo.InitializeSolution},
		{"InitializeFavorite", repo.InitializeFavorite},
		{"InitializeArchive", repo.InitializeArchive},
		{"InitializeHistory", repo.InitializeHistory},
		{"InitializeCommandTemplates", repo.InitializeCommandTemplates},
		{"InitializeItemTemplates", repo.InitializeItemTemplates},
		{"InitializeRoadmapNodes", repo.InitializeRoadmapNodes},
		{"InitializeItemCommandTemplates", repo.InitializeItemCommandTemplates},
		{"InitializeListFilter", repo.InitializeListFilter},
		{"InitializeHeaderMenu", repo.InitializeHeaderMenu},
		{"InitializeWeeklyReports", repo.InitializeWeeklyReports},
		{"InitializeComments", repo.InitializeComments},
		{"InitializeAIChat", repo.InitializeAIChat},
		{"InitializeUsers", repo.InitializeUsers},
		// project_ai_messages references users: it cannot be part of InitializeAIChat, which runs before InitializeUsers.
		{"InitializeProjectAIChat", repo.InitializeProjectAIChat},
		{"InitializeSessions", repo.InitializeSessions},
		{"InitializeUserAPIKeys", repo.InitializeUserAPIKeys},
		{"InitializeSecurityAuditEvents", repo.InitializeSecurityAuditEvents},
		{"EnsureSessionIDsHashed", repo.EnsureSessionIDsHashed},
		{"InitializeItemACL", repo.InitializeItemACL},
		{"InitializeItemAttachments", repo.InitializeItemAttachments},
		{"InitializeBoardRevision", repo.InitializeBoardRevision},
		{"SeedAdminFromEnv", func(ctx context.Context) error { return repo.SeedAdminFromEnv(ctx, getenv) }},
	}
}

// runMigrations runs steps in order and stops at the first failure, naming the step in the error.
func runMigrations(ctx context.Context, steps []migrationStep) error {
	for _, step := range steps {
		if err := step.run(ctx); err != nil {
			return fmt.Errorf("migration %s: %w", step.name, err)
		}
	}
	return nil
}
```

- [ ] `main.go` の `run()` で、`err = repo.RenameCardTablesToItems(migrationCtx)` から `kanban.BumpBoardRevisionBestEffort` の `if` の終わりまでを、次に置き換える。`BumpBoardRevisionBestEffort` のコメントは今の 3 行を残す。

```go
	err = runMigrations(migrationCtx, migrationSteps(repo, os.Getenv))
	if err == nil {
		// Writes made while an older revision of the service (no counter) was still serving, or by
		// hand, are invisible to the revision. Moving it once at startup, after the last startup write (the admin seed), drops every memo entry
		// that could predate them.
		kanban.BumpBoardRevisionBestEffort(migrationCtx, repo)
	}
```

- [ ] `gofmt -l cmd/server`、`go vet ./...`、`go test ./cmd/server` が通ることを確かめる。
- [ ] 変異で赤を確かめる: 一覧の 2 行を入れ替える／名前はそのままで `run` を別のメソッドにする／`runMigrations` が失敗後も続ける。
- [ ] コミット: `refactor(server): 起動時のマイグレーションを名前と順序を持つ一覧にする`

## タスク 2: 参照先の更新

- [ ] `README.md` の構成一覧に `cmd/server/migrations.go  起動時マイグレーションの一覧と実行` を足す。
- [ ] `backend/internal/kanban/card_position_pr_links_migration_integration_test.go` の 10 行目と 40 行目の `cmd/server/main.go` を `cmd/server/migrations.go` にする。
- [ ] コミット: `docs: 起動時マイグレーションの置き場所の参照を直す`

## タスク 3: 実 MySQL で起動を確かめる

接続先は、この作業で作った使い捨てコンテナ `scrum-queue-mysql`（`127.0.0.1:3399`、root のパスワードは `rootpw`、利用者 `scrum` / `scrum_dev`）。普段使いの DB（3307）には接続しない。

- [ ] 変更後と変更前の 2 つの DB を作り、それぞれに基礎テーブルを適用する（`<db>` は `boot324_new` と `boot324_old`）。

```sh
docker exec -i scrum-queue-mysql mysql -uroot -prootpw -e "DROP DATABASE IF EXISTS <db>; CREATE DATABASE <db>; GRANT ALL ON <db>.* TO 'scrum'@'%'"
docker exec -i scrum-queue-mysql mysql -uroot -prootpw <db> < database/init/001_schema.sql
```

- [ ] 変更後のサーバーをビルドし、次の環境変数で起動する。`API listening` が出ることを確かめ、起動した自分のプロセスを止める。同じ DB でもう一度起動し、同じ結果になることを確かめる。

```sh
DB_ADDRESS=127.0.0.1:3399 DB_USER=scrum DB_PASSWORD=scrum_dev DB_NAME=boot324_new LISTEN_ADDRESS=127.0.0.1:18324 AUTH_USER=admin ADMIN_INITIAL_PASSWORD=<テスト用の値> <ビルドしたサーバー>
```

- [ ] 変更前のサーバーは `git worktree add <scratch>/base324 origin/main` からビルドし、`DB_NAME=boot324_old` で同じように起動する。worktree は、全テストの比較が終わるまで残す。
- [ ] 2 つの DB のテーブル定義（`SHOW CREATE TABLE`、`AUTO_INCREMENT=` は除く）が一致することを確かめる。
- [ ] 実 MySQL を向けて全テストを実行する。先に `<scratch>/base324/backend` で同じコマンドを実行して変更前の失敗の名前を保存し（2 つの実行は同じ DB を使うので順番に走らせる）、変更後の失敗の名前がその中にあるものだけであることを確かめてから、worktree を消す。

```sh
cd backend && KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true' go test ./... -count=1 -p 1 -timeout 40m
```
