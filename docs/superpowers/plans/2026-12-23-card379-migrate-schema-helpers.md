# マイグレーションの存在確認ヘルパーの共通化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** マイグレーションの「列・索引・テーブルがあるか確かめ、無ければ足す」手書きを、共通ヘルパーの呼び出しに置き換える（振る舞いは変えない）。

**Architecture:** `backend/internal/kanban/migrate_schema.go` に既存の存在確認 4 つを集め、`addColumnIfMissing` / `addIndexIfMissing` を足す。置き換える前に「列・索引を落として `Initialize*` を 2 回実行する」実 MySQL テストを書き、置き換えの前後で同じテストを通す。

**Tech Stack:** Go、MySQL 8.4（実 MySQL テストは `KANBAN_TEST_DSN`）。

設計書: `docs/superpowers/specs/2026-12-23-card379-migrate-schema-helpers-design.md`（置き換える場所・触らない場所の一覧はこちらが正）。

## 実装で変えた点（コード例との違い）

プランのコード例は書いた時点の案で、実装したテストファイルが正。違いは次のとおり。

- テスト補助の `schemaCount` は作らず、既存の `scalar[int]`（`ai_project_conversation_migrate_test.go`）を使う。
- `hasColumnForTest` / `hasIndexForTest` / `indexColumnsForTest` は `migrate_schema_integration_test.go` に置く。
- 「落として足し直す」テストの表は、`column [2]string` / `index [2]string` ではなく、`table` + `columns []string` + `indexes []readdIndex`（索引の列数つき）。1 行で複数の列・索引を扱う。
- `TestAddColumnAndIndexIfMissing` は `t.Run` で 3 つに分け、索引は `idx_id (id)` に張る。
- `sprints.weekly_rule_id` の列が既にあるときに FK を足さないことを固定するテスト（`TestMigrateSprintsWeeklyRuleIDSkipsForeignKeyWhenColumnExists`）を足した。

## Global Constraints

- 実行する DDL の文字列と順序、`Initialize*` の関数名、呼び出し側（`cmd/server`）は変えない。
- エラーの文言が変わってよいのは設計書の 4 つだけ（`cards.assignee` / `cards.backlog_position` / `cards.position` → `items.…`、`coverage_records packages_json column check` → `check coverage_records.packages_json`）。
- `pr_link_migrate.go` と `list_filter_migrate.go` の存在確認は、エラーを包まずに返す。
- 設計書の「触らない場所」は変更しない。
- コミットはしない（開発フローの後の手順で行う）。
- 気をつける知見: L-296、L-791、L-7600、L-309。

## 実 MySQL テストの環境

Docker が動いていること。専用のコンテナを使う（利用中の `scrumboard` の DB では実行しない）。

```sh
docker ps --format '{{.Names}}' | grep -x scrumboard-test-mysql || docker run -d --name scrumboard-test-mysql \
  -e MYSQL_ROOT_PASSWORD=root_dev -e MYSQL_USER=scrum -e MYSQL_PASSWORD=scrum_dev \
  -p 127.0.0.1:3308:3306 mysql:8.4
# 起動を待つ（mysqladmin ping が通るまで）
until docker exec scrumboard-test-mysql mysqladmin ping -uroot -proot_dev --silent; do sleep 2; done
docker exec scrumboard-test-mysql mysql -uroot -proot_dev -e "
CREATE DATABASE IF NOT EXISTS scrumboard_numbering_test;
CREATE DATABASE IF NOT EXISTS scrumboard_numbering_test_fresh;
CREATE DATABASE IF NOT EXISTS scrumboard_numbering_test_per_project_numbers;
GRANT ALL ON scrumboard_numbering_test.* TO 'scrum'@'%';
GRANT ALL ON scrumboard_numbering_test_fresh.* TO 'scrum'@'%';
GRANT ALL ON scrumboard_numbering_test_per_project_numbers.* TO 'scrum'@'%';"
```

以下 `DSN` は `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3308)/scrumboard_numbering_test?parseTime=true'`。
既に同名のコンテナがあるときは作り直さずに使う。作業が終わったら、この手順で作ったコンテナだけを `docker rm -f scrumboard-test-mysql` で消す（元からあったものは消さない）。

---

### Task 1: 置き換える前の基準を取る

**Files:** なし（確認だけ）

- [ ] **Step 1:** `cd backend && go build ./... && go vet ./internal/kanban/` が通ることを確かめる。
- [ ] **Step 2:** `cd backend && DSN go test -count=1 ./internal/kanban/ 2>&1 | tail -20` を実行し、結果（ok / 失敗するテストの名前）を控える。置き換える前から失敗しているテストがあれば名前を記録し、以降は「増えていないこと」で判断する。

### Task 2: 「落として足し直す」テストを、置き換える前のコードに足す

**Files:**
- Create: `backend/internal/kanban/migrate_schema_readd_integration_test.go`

**Interfaces:**
- Consumes: 既存の `mysqlTestDB(t, "")`（`mysql_test.go`。`KANBAN_TEST_DSN` が無ければ skip）。呼ぶたびにテーブルを DROP し、`001_schema.sql` を流して `Initialize*` まで実行するので、戻り値の DB がそのまま最新のスキーマ。追加の準備は要らない。次のテストが作り直すので、落とした索引・制約を戻す後片付けも、入れた行の削除も要らない（`mysqlTestDB` の DROP の一覧に無い専用テーブルだけは自分で消す）。
- Produces: テストだけ。

- [ ] **Step 1: 既存のテストを調べる。** `grep -rn "DROP COLUMN\|DROP INDEX\|DROP KEY" backend/internal/kanban/*_test.go` で候補を出し、「落としたあと、戻ったことを assert している」ものだけを「既にある」と数える（落とすだけで戻りを確かめていないテストは数えない。例: `project_integration_test.go` は `items_project_position` を落とすが、戻ったことを確かめていない）。設計書の「対象」から、既にあるものを外す。
  対象に必ず含めるもの（設計書の一覧に加える）: 索引 `items_backlog_position`、索引 `items_project_position`、列 `users.firebase_uid`（`uq_users_firebase_uid` を先に落としてから列を落とす）。

- [ ] **Step 2: 表形式のテストを書く。** 形は次のとおり（`information_schema` はテストの中で直接引く。テスト対象の `columnExists` などを使わない）。

```go
package kanban

import (
	"context"
	"database/sql"
	"testing"
)

func schemaCount(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func hasColumnForTest(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	return schemaCount(t, db, `SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, table, column) > 0
}

func hasIndexForTest(t *testing.T, db *sql.DB, table, index string) bool {
	t.Helper()
	return schemaCount(t, db, `SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND INDEX_NAME = ?`, table, index) > 0
}

// 列・索引を落としてから Initialize* を 2 回実行し、戻ることを確かめる。
// 置き換え（共通ヘルパー化）で、渡すテーブル名・列名・索引名と DDL の対応を取り違えていないことの確認。
func TestMigrationsReAddDroppedColumnsAndIndexes(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	// mysqlTestDB の戻りは最新のスキーマ（001_schema.sql + Initialize*）。

	cases := []struct {
		name   string
		drop   []string                        // 先に実行する DDL（列を使う索引・制約 → 列 の順）
		init   func(context.Context) error     // 対象の Initialize*
		column [2]string                       // {table, column}。索引だけの行は空
		index  [2]string                       // {table, index}。列だけの行は空
	}{
		{name: "items.assignee", drop: []string{"ALTER TABLE items DROP COLUMN assignee"}, init: r.InitializeAssignee, column: [2]string{"items", "assignee"}},
		// 以下、設計書の「対象」を 1 行ずつ（Step 1 で既にあると分かったものは除く）
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, stmt := range tc.drop {
				if _, err := db.ExecContext(ctx, stmt); err != nil {
					t.Fatalf("%s: %v", stmt, err)
				}
			}
			for i := 0; i < 2; i++ {
				if err := tc.init(ctx); err != nil {
					t.Fatalf("init #%d: %v", i+1, err)
				}
			}
			if tc.column[0] != "" && !hasColumnForTest(t, db, tc.column[0], tc.column[1]) {
				t.Fatalf("%s.%s was not re-added", tc.column[0], tc.column[1])
			}
			if tc.index[0] != "" && !hasIndexForTest(t, db, tc.index[0], tc.index[1]) {
				t.Fatalf("index %s on %s was not re-added", tc.index[1], tc.index[0])
			}
		})
	}
}
```

  - 各行の `init` は、その列・索引を足している公開の `Initialize*`（設計書の表のファイルにある関数）。非公開の関数（`migrateProjectColumns` など）を直接呼んでもよい（同じパッケージのテスト）。
  - 列を落とす前に落とす必要がある外部キー（例: `created_by_user_id` の `fk_items_created_by`）は `drop` に先に書く。
  - **列を使う複合索引は、必ず列より先に落とす。** MySQL は列を落とすと、その列を複合索引から外して索引自体は残す。先に落とさないと、名前は同じで中身が欠けた索引が残り、`addIndexIfMissing` が何もしないのにテストが通ってしまう。対象: `items_backlog_position (backlog_position, id)`、`idx_items_project_archived (project_id, archived_at, id)`、`idx_items_done_archived_deleted (done_at, archived_at, deleted_at)`、`items_project_deleted_at`、`items_column_position`、`items_project_position`。落とす列を含む索引は `SHOW INDEX FROM <table>` で確かめる。
  - 索引の行は、名前があることに加えて、索引の列数（`information_schema.STATISTICS` の行数）が DDL の列数と同じことも確かめる（表に `indexColumns int` を足す。既存の `card_position_migration_integration_test.go` が行数を確かめているのと同じ形）。
  - 1 つのサブテストが落とした列・索引は、そのサブテストの `init` で戻す（次のサブテストへ壊れた形を持ち越さない）。`init` が戻さないもの（今のコードが戻さない外部キーなど）は、後のサブテストに影響しないなら戻さなくてよい。

- [ ] **Step 3: `users.password_changed_at` の専用テストを書く。** 同じファイルに `TestEnsureUsersPasswordChangedAtBackfillsOnlyWhenAdded`:
  1. `users` に 1 行入れ、`created_at` を過去の日時（例 `2020-01-02 03:04:05`）にする。
  2. `ALTER TABLE users DROP COLUMN password_changed_at`。
  3. `r.ensureUsersPasswordChangedAt(ctx)` → `password_changed_at` が `created_at` と同じ。
  4. `UPDATE users SET password_changed_at='2021-06-07 08:09:10'` → もう一度 `r.ensureUsersPasswordChangedAt(ctx)` → 値が `2021-06-07 08:09:10` のまま（上書きしない）。
  5. 入れた行の削除は要らない（次の `mysqlTestDB` が作り直す）。

- [ ] **Step 4: `sprints.weekly_rule_id` の専用テストを書く。** `TestMigrateSprintsWeeklyRuleIDAddsForeignKeyAndUnique`: FK `fk_sprints_weekly_rule` → UNIQUE の索引 `sprints_weekly_rule_start` → 列 `weekly_rule_id` の順に落とし、`r.migrateSprintsWeeklyRuleID(ctx)` を実行して、列・FK（`information_schema.TABLE_CONSTRAINTS` に `CONSTRAINT_TYPE='FOREIGN KEY'` の `fk_sprints_weekly_rule`）・UNIQUE（`information_schema.STATISTICS` の `sprints_weekly_rule_start` が `NON_UNIQUE = 0`）が戻ることを確かめる。索引名は実装時に `sprint_migrate.go` と照らす。

- [ ] **Step 5: 置き換える前のコードで通す。**
  Run: `cd backend && DSN go test -count=1 -run 'TestMigrationsReAdd|TestEnsureUsersPasswordChangedAt|TestMigrateSprintsWeeklyRuleID' ./internal/kanban/ -v 2>&1 | tail -40`
  Expected: 全部 PASS（置き換える前の実装が正しく足し直すこと）。落ちる行は、テストの書き方（落とす順序など）を直す。実装は直さない。

- [ ] **Step 6: テストが効くことを 1 つ確かめる。** `assignee_migrate.go` の列名 `'assignee'` を一時的に `'title'` に変えて `items.assignee` の行が FAIL することを見てから、元に戻す。

### Task 3: `migrate_schema.go` を作る

**Files:**
- Create: `backend/internal/kanban/migrate_schema.go`
- Create: `backend/internal/kanban/migrate_schema_integration_test.go`
- Modify: `backend/internal/kanban/column_rename_migrate.go`（`columnExists` `indexExists` `foreignKeyExists` を削除。`columnCharsetIsASCII` は残す）
- Modify: `backend/internal/kanban/table_rename_migrate.go`（`tableExists` を削除）

**Interfaces:**
- Produces:
  - `func (r MySQLRepository) tableExists(ctx context.Context, name string) (bool, error)`
  - `func (r MySQLRepository) columnExists(ctx context.Context, table, column string) (bool, error)`
  - `func (r MySQLRepository) indexExists(ctx context.Context, table, index string) (bool, error)`
  - `func (r MySQLRepository) foreignKeyExists(ctx context.Context, table, name string) (bool, error)`
  - `func (r MySQLRepository) addColumnIfMissing(ctx context.Context, table, column, ddl string) (added bool, err error)`
  - `func (r MySQLRepository) addIndexIfMissing(ctx context.Context, table, index, ddl string) error`

- [ ] **Step 1: 失敗するテストを書く**（`migrate_schema_integration_test.go`）。

```go
package kanban

import (
	"context"
	"strings"
	"testing"
)

func TestAddColumnAndIndexIfMissing(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	const table = "migrate_schema_helper_test"
	if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS "+table); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "CREATE TABLE "+table+" (id BIGINT NOT NULL PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table) })

	added, err := r.addColumnIfMissing(ctx, table, "note", "ALTER TABLE "+table+" ADD COLUMN note VARCHAR(10) NULL")
	if err != nil || !added {
		t.Fatalf("first add: added=%v err=%v", added, err)
	}
	added, err = r.addColumnIfMissing(ctx, table, "note", "ALTER TABLE "+table+" ADD COLUMN note VARCHAR(10) NULL")
	if err != nil || added {
		t.Fatalf("second add must be a no-op: added=%v err=%v", added, err)
	}
	if !hasColumnForTest(t, db, table, "note") {
		t.Fatal("note column missing")
	}

	for i := 0; i < 2; i++ {
		if err = r.addIndexIfMissing(ctx, table, "idx_note", "ALTER TABLE "+table+" ADD INDEX idx_note (note)"); err != nil {
			t.Fatalf("add index #%d: %v", i+1, err)
		}
	}
	if !hasIndexForTest(t, db, table, "idx_note") {
		t.Fatal("idx_note missing")
	}

	_, err = r.addColumnIfMissing(ctx, table, "broken", "ALTER TABLE "+table+" ADD COLUMN")
	if err == nil || !strings.HasPrefix(err.Error(), "add "+table+".broken: ") {
		t.Fatalf("broken column ddl: %v", err)
	}
	err = r.addIndexIfMissing(ctx, table, "idx_broken", "ALTER TABLE "+table+" ADD INDEX")
	if err == nil || !strings.HasPrefix(err.Error(), "add idx_broken: ") {
		t.Fatalf("broken index ddl: %v", err)
	}
}
```

- [ ] **Step 2:** `cd backend && go vet ./internal/kanban/` → `r.addColumnIfMissing undefined` で失敗することを確かめる。

- [ ] **Step 3: `migrate_schema.go` を書く。** 既存の 4 つは中身をそのまま移す。

```go
package kanban

import (
	"context"
	"fmt"
)

// マイグレーションが使う、スキーマの存在確認と「無ければ足す」の共通処理。
// r.DB（接続プール）で実行する。名前付きロックと同じ接続で確かめる必要があるマイグレーション
// （*sql.Conn を使うもの）は、これを使わない。

func (r MySQLRepository) tableExists(ctx context.Context, name string) (bool, error) { /* table_rename_migrate.go から移す */ }
func (r MySQLRepository) columnExists(ctx context.Context, table, column string) (bool, error) { /* column_rename_migrate.go から移す */ }
func (r MySQLRepository) indexExists(ctx context.Context, table, index string) (bool, error) { /* 同上 */ }
func (r MySQLRepository) foreignKeyExists(ctx context.Context, table, name string) (bool, error) { /* 同上 */ }

// addColumnIfMissing は table.column が無いときだけ ddl（完全な ALTER TABLE 文）を実行する。
// 実行したとき added は true。足したときだけ続きの処理をする呼び出し側が使う。
func (r MySQLRepository) addColumnIfMissing(ctx context.Context, table, column, ddl string) (bool, error) {
	exists, err := r.columnExists(ctx, table, column)
	if err != nil {
		return false, fmt.Errorf("check %s.%s: %w", table, column, err)
	}
	if exists {
		return false, nil
	}
	if _, err = r.DB.ExecContext(ctx, ddl); err != nil {
		return false, fmt.Errorf("add %s.%s: %w", table, column, err)
	}
	return true, nil
}

// addIndexIfMissing は table に index が無いときだけ ddl（完全な ALTER TABLE 文）を実行する。
func (r MySQLRepository) addIndexIfMissing(ctx context.Context, table, index, ddl string) error {
	exists, err := r.indexExists(ctx, table, index)
	if err != nil {
		return fmt.Errorf("check %s: %w", index, err)
	}
	if exists {
		return nil
	}
	if _, err = r.DB.ExecContext(ctx, ddl); err != nil {
		return fmt.Errorf("add %s: %w", index, err)
	}
	return nil
}
```

  （`/* … */` の 4 つは、移す元の関数本体をそのまま貼る。プランの中で省いているだけで、実装では完全な本体にする。）
  移したあと、`column_rename_migrate.go` と `table_rename_migrate.go` で不要になった import があれば消す。

- [ ] **Step 4:** `cd backend && go build ./... && DSN go test -count=1 -run 'TestAddColumnAndIndexIfMissing' ./internal/kanban/ -v` → PASS。

### Task 4: 手書きを置き換える

**Files（Modify）:** 設計書の「置き換える場所」の表の全ファイル。
`assignee_migrate.go` `due_at_migrate.go` `close_reason_migrate.go` `offset_y_migrate.go` `solution_migrate.go` `favorite_migrate.go` `ai_chat_migrate.go` `comment_migrate.go` `coverage_migrate.go` `deleted_at_migrate.go` `backlog_migration.go` `card_position.go` `users_migrate.go` `roadmap_migrate.go` `item_acl_migrate.go` `project_migrate.go` `recurring_migrate.go` `archive_migrate.go` `history_migration.go` `pr_link_migrate.go` `sprint_migrate.go` `list_filter_migrate.go`

**Interfaces:**
- Consumes: Task 3 の 6 つの関数（シグネチャは Task 3 のとおり）。

置き換えの形（DDL の文字列は、元のコードのものを 1 文字も変えずに渡す。元が複数行の文字列なら改行もそのまま）:

- [ ] **Step 1: 列 1 つだけの関数**（`assignee` `due_at` `close_reason` `offset_y` `solution` `favorite` と、`ensureAIUsageLimitTokensColumn` `migrateCommentCreatedByUserID` `migrateCoveragePackagesJSON`）。例:

```go
// InitializeAssignee adds items.assignee when missing. Existing rows keep the default empty string.
func (r MySQLRepository) InitializeAssignee(ctx context.Context) error {
	_, err := r.addColumnIfMissing(ctx, "items", "assignee", "ALTER TABLE items ADD COLUMN assignee VARCHAR(60) NOT NULL DEFAULT ''")
	return err
}
```

  使わなくなった `fmt` の import を消す。

- [ ] **Step 2: 列 → 索引**（`deleted_at_migrate.go`）と、**列 → 埋め直し → 索引**（`backlog_migration.go` `card_position.go`）。例:

```go
func (r MySQLRepository) InitializeBacklogPositions(ctx context.Context) error {
	if _, err := r.addColumnIfMissing(ctx, "items", "backlog_position", "ALTER TABLE items ADD COLUMN backlog_position INT NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := backfillIdenticalBacklogPositions(ctx, r.DB); err != nil {
		return err
	}
	return r.addIndexIfMissing(ctx, "items", "items_backlog_position", "ALTER TABLE items ADD INDEX items_backlog_position (backlog_position, id)")
}
```

- [ ] **Step 3: `users_migrate.go`。**

```go
func (r MySQLRepository) ensureUsersPasswordChangedAt(ctx context.Context) error {
	added, err := r.addColumnIfMissing(ctx, "users", "password_changed_at", `
ALTER TABLE users ADD COLUMN password_changed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)`)
	if err != nil || !added {
		return err
	}
	if _, err = r.DB.ExecContext(ctx, `UPDATE users SET password_changed_at = created_at`); err != nil {
		return fmt.Errorf("backfill users.password_changed_at: %w", err)
	}
	return nil
}

func (r MySQLRepository) ensureUsersFirebaseUID(ctx context.Context) error {
	if _, err := r.addColumnIfMissing(ctx, "users", "firebase_uid", `
ALTER TABLE users ADD COLUMN firebase_uid VARCHAR(128) NULL`); err != nil {
		return err
	}
	return r.ensureUsersFirebaseUIDUnique(ctx)
}

func (r MySQLRepository) ensureUsersFirebaseUIDUnique(ctx context.Context) error {
	return r.addIndexIfMissing(ctx, "users", "uq_users_firebase_uid", `
ALTER TABLE users ADD UNIQUE KEY uq_users_firebase_uid (firebase_uid)`)
}
```

  `InitializeUserAPIKeys`（ALTER 失敗後に確かめ直す）は変えない。コメント（`ensureUsersFirebaseUIDUnique` の説明）は残す。

- [ ] **Step 4: 列のループ**（`roadmap_migrate.go` `item_acl_migrate.go` `migrateProjectColumns` `recurring_migrate.go` `archive_migrate.go`）。ループの中身を次の形にする。

```go
		if _, err := r.addColumnIfMissing(ctx, "roadmap_nodes", c.name, c.ddl); err != nil {
			return err
		}
```

  `recurring_migrate.go` は `"ALTER TABLE recurring_rules ADD COLUMN "+c.ddl` を渡す。

- [ ] **Step 5: 索引**（`archive_migrate.go` の索引のループ、`history_migration.go` の `ensureHistoryEvidenceURLIndex`、`pr_link_migrate.go` の `ensurePRURLLookupIndex`、`project_migrate.go` の `items_project_position`）を `addIndexIfMissing` にする。`ensureHistoryEvidenceURLIndex` と `ensurePRURLLookupIndex` は別々の関数のまま、互いを呼ばない。`history_migration.go` は置き換えると `fmt` を使わなくなるので、import を消す。

- [ ] **Step 6: `project_migrate.go` の `migrateItemsProjectID`。** `items.project_id` の「`columnExists` → ALTER」だけを `addColumnIfMissing` にし、続きの処理（埋める UPDATE、NOT NULL 化、FK など）と、それぞれが「列を足したときだけ」か「毎回」かは、今のとおりにする。置き換える前に関数全体を読み、今の分岐を書き出してから置き換える。この関数は、置き換える `exists, err := r.columnExists(…)` が `err` の最初の宣言なので、`_, err := r.addColumnIfMissing(…)` を関数の直下で宣言して `if err != nil { return err }` とする（if 文の中で `:=` にすると、後ろの `err = …` がコンパイルできない）。

- [ ] **Step 7: `sprint_migrate.go` の `migrateSprintsWeeklyRuleID`。**

```go
	added, err := r.addColumnIfMissing(ctx, "sprints", "weekly_rule_id", `ALTER TABLE sprints ADD COLUMN weekly_rule_id BIGINT NULL`)
	if err != nil || !added {
		return err
	}
	// （以降の FK と UNIQUE は今のまま）
```

- [ ] **Step 8: `pr_link_migrate.go` と `list_filter_migrate.go`。** 関数 `tableExists(ctx, r, name)`・`hasPositionColumn`・`listFilterHasColumn` を削除し、呼び出しを `r.tableExists(ctx, name)`・`r.columnExists(ctx, "item_pr_links", "position")`・`r.columnExists(ctx, "workspace_list_filter", "<列名>")` にする。エラーは包まずに返す（今と同じ）。

- [ ] **Step 9: 手書きが残っていないことを確かめる。**
  Run: `cd backend/internal/kanban && grep -n "information_schema" *.go | grep -v _test`
  Expected: 残るのは `migrate_schema.go` と、設計書の「触らない場所」（`ai_project_*_migrate.go`、`item_acl_migrate.go` の FK、`project_migrate.go` / `sprint_migrate.go` の `IS_NULLABLE`、`list_filter_migrate.go` の `listFilterHasNonNullColumn`、`numbering.go`、`column_rename_migrate.go`）だけ。

- [ ] **Step 10: エラーの文言の確認。**
  Run: `cd backend && git diff -- internal/kanban | grep '^-.*fmt.Errorf("\(check\|add\) ' | sort -u`
  消えた `check …` / `add …` の文言それぞれについて、ヘルパーが作る文言（`check <table>.<column>` / `add <table>.<column>` / `check <index>` / `add <index>`）と同じになることを確かめる。違ってよいのは Global Constraints の 4 つだけ。

### Task 5: 検証

- [ ] **Step 1:** `cd backend && gofmt -l ./internal/kanban/ && go build ./... && go vet ./...` → 出力なし・成功。
- [ ] **Step 2:** `cd backend && go test -count=1 ./...` → 成功（実 MySQL のテストは skip）。
- [ ] **Step 3:** `cd backend && DSN go test -count=1 ./internal/kanban/ 2>&1 | tail -20` → Task 1 Step 2 の結果と同じ（新しく失敗するテストが無い）。Task 2・3 のテストが PASS。
- [ ] **Step 4: まっさらな DB でも起動時のマイグレーションが通ること。** `_fresh` の DB を使う既存のテストが Step 3 に含まれていることを確かめる（`grep -rn '"_fresh"' backend/internal/kanban/*_test.go`）。含まれていれば追加の作業は無い。
- [ ] **Step 5:** この手順で作ったコンテナを消す（元からあったものは消さない）。
