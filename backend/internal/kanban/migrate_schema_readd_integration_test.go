package kanban

import (
	"context"
	"testing"
)

type readdIndex struct {
	table, name string
	columnCount int
}

// 列・索引を落としてから Initialize* を 2 回実行し、戻ることを確かめる。
// 置き換え（共通ヘルパー化）で、渡すテーブル名・列名・索引名と DDL の対応を取り違えていないことの確認。
func TestMigrationsReAddDroppedColumnsAndIndexes(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	// mysqlTestDB の戻りは最新のスキーマ（001_schema.sql + Initialize*）。

	cases := []struct {
		name    string
		drop    []string // 先に実行する DDL（列を使う索引・制約 → 列 の順）
		init    func(context.Context) error
		table   string
		columns []string // table に戻るべき列
		indexes []readdIndex
	}{
		{
			name:  "items.assignee",
			drop:  []string{"ALTER TABLE items DROP COLUMN assignee"},
			init:  r.InitializeAssignee,
			table: "items", columns: []string{"assignee"},
		},
		{
			name: "items.backlog_position",
			drop: []string{
				"ALTER TABLE items DROP INDEX items_backlog_position",
				"ALTER TABLE items DROP COLUMN backlog_position",
			},
			init:  r.InitializeBacklogPositions,
			table: "items", columns: []string{"backlog_position"},
			indexes: []readdIndex{{"items", "items_backlog_position", 2}},
		},
		{
			name:    "items_backlog_position index only",
			drop:    []string{"ALTER TABLE items DROP INDEX items_backlog_position"},
			init:    r.InitializeBacklogPositions,
			indexes: []readdIndex{{"items", "items_backlog_position", 2}},
		},
		{
			name:    "items_project_position index",
			drop:    []string{"ALTER TABLE items DROP INDEX items_project_position"},
			init:    r.InitializeProjects,
			indexes: []readdIndex{{"items", "items_project_position", 4}},
		},
		{
			name: "item ACL columns",
			drop: []string{
				"ALTER TABLE items DROP FOREIGN KEY fk_items_created_by",
				"ALTER TABLE items DROP COLUMN view_access",
				"ALTER TABLE items DROP COLUMN edit_access",
				"ALTER TABLE items DROP COLUMN created_by_user_id",
			},
			init:  r.InitializeItemACL,
			table: "items", columns: []string{"view_access", "edit_access", "created_by_user_id"},
		},
		{
			name: "projects columns",
			drop: []string{
				"ALTER TABLE projects DROP COLUMN roadmap_view",
				"ALTER TABLE projects DROP COLUMN roadmap_edit",
				"ALTER TABLE projects DROP COLUMN draw_my_map_embed_url",
				"ALTER TABLE projects DROP COLUMN repository_url",
				"ALTER TABLE projects DROP COLUMN platforms",
			},
			init:  r.InitializeProjects,
			table: "projects", columns: []string{"roadmap_view", "roadmap_edit", "draw_my_map_embed_url", "repository_url", "platforms"},
		},
		{
			name: "roadmap_nodes columns",
			drop: []string{
				"ALTER TABLE roadmap_nodes DROP COLUMN canvas_x",
				"ALTER TABLE roadmap_nodes DROP COLUMN canvas_y",
				"ALTER TABLE roadmap_nodes DROP COLUMN parent_id",
			},
			init:  r.InitializeRoadmapNodes,
			table: "roadmap_nodes", columns: []string{"canvas_x", "canvas_y", "parent_id"},
		},
		{
			name: "items archive columns and indexes",
			drop: []string{
				"ALTER TABLE items DROP INDEX idx_items_project_archived",
				"ALTER TABLE items DROP INDEX idx_items_done_archived_deleted",
				"ALTER TABLE items DROP COLUMN done_at",
				"ALTER TABLE items DROP COLUMN archived_at",
			},
			init:  r.InitializeArchive,
			table: "items", columns: []string{"done_at", "archived_at"},
			indexes: []readdIndex{
				{"items", "idx_items_project_archived", 3},
				{"items", "idx_items_done_archived_deleted", 3},
			},
		},
		{
			name:  "ai_usage.limit_tokens",
			drop:  []string{"ALTER TABLE ai_usage DROP COLUMN limit_tokens"},
			init:  r.InitializeAIChat,
			table: "ai_usage", columns: []string{"limit_tokens"},
		},
		{
			name:  "item_comments.created_by_user_id",
			drop:  []string{"ALTER TABLE item_comments DROP COLUMN created_by_user_id"},
			init:  r.InitializeComments,
			table: "item_comments", columns: []string{"created_by_user_id"},
		},
		{
			name:  "coverage_records.packages_json",
			drop:  []string{"ALTER TABLE coverage_records DROP COLUMN packages_json"},
			init:  r.InitializeCoverageRecords,
			table: "coverage_records", columns: []string{"packages_json"},
		},
		{
			name:    "idx_item_history_evidence_url",
			drop:    []string{"ALTER TABLE item_history DROP INDEX idx_item_history_evidence_url"},
			init:    r.prepareHistory,
			indexes: []readdIndex{{"item_history", "idx_item_history_evidence_url", 1}},
		},
		{
			name:    "idx_item_pr_links_pr_url",
			drop:    []string{"ALTER TABLE item_pr_links DROP INDEX idx_item_pr_links_pr_url"},
			init:    r.InitializePRLinks,
			indexes: []readdIndex{{"item_pr_links", "idx_item_pr_links_pr_url", 1}},
		},
		{
			name: "users.firebase_uid",
			drop: []string{
				"ALTER TABLE users DROP INDEX uq_users_firebase_uid",
				"ALTER TABLE users DROP COLUMN firebase_uid",
			},
			init:  r.InitializeUsers,
			table: "users", columns: []string{"firebase_uid"},
			indexes: []readdIndex{{"users", "uq_users_firebase_uid", 1}},
		},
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
			for _, column := range tc.columns {
				if !hasColumnForTest(t, db, tc.table, column) {
					t.Errorf("%s.%s was not re-added", tc.table, column)
				}
			}
			for _, index := range tc.indexes {
				if got := indexColumnsForTest(t, db, index.table, index.name); got != index.columnCount {
					t.Errorf("index %s on %s has %d columns, want %d", index.name, index.table, got, index.columnCount)
				}
			}
		})
	}
}

func TestEnsureUsersPasswordChangedAtBackfillsOnlyWhenAdded(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	mustExec(t, db, `INSERT INTO users (login_name, display_name, password_hash, role, created_at)
VALUES ('u', 'u', 'x', 'admin', '2020-01-02 03:04:05')`)
	mustExec(t, db, `ALTER TABLE users DROP COLUMN password_changed_at`)

	passwordChangedAt := func() string {
		t.Helper()
		var v string
		if err := db.QueryRow(`SELECT CAST(password_changed_at AS CHAR) FROM users WHERE login_name = 'u'`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	if err := r.ensureUsersPasswordChangedAt(ctx); err != nil {
		t.Fatal(err)
	}
	if got, want := passwordChangedAt(), "2020-01-02 03:04:05.000000"; got != want {
		t.Fatalf("backfill: password_changed_at = %s, want created_at %s", got, want)
	}

	mustExec(t, db, `UPDATE users SET password_changed_at = '2021-06-07 08:09:10' WHERE login_name = 'u'`)
	if err := r.ensureUsersPasswordChangedAt(ctx); err != nil {
		t.Fatal(err)
	}
	if got, want := passwordChangedAt(), "2021-06-07 08:09:10.000000"; got != want {
		t.Fatalf("second run overwrote password_changed_at: %s, want %s", got, want)
	}
}

func TestMigrateSprintsWeeklyRuleIDAddsForeignKeyAndUnique(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	mustExec(t, db, `ALTER TABLE sprints DROP FOREIGN KEY fk_sprints_weekly_rule`)
	mustExec(t, db, `ALTER TABLE sprints DROP INDEX sprints_weekly_rule_start`)
	mustExec(t, db, `ALTER TABLE sprints DROP COLUMN weekly_rule_id`)

	for i := 0; i < 2; i++ {
		if err := r.migrateSprintsWeeklyRuleID(ctx); err != nil {
			t.Fatalf("migrate #%d: %v", i+1, err)
		}
	}

	if !hasColumnForTest(t, db, "sprints", "weekly_rule_id") {
		t.Fatal("sprints.weekly_rule_id was not re-added")
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM information_schema.TABLE_CONSTRAINTS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sprints' AND CONSTRAINT_NAME = 'fk_sprints_weekly_rule'
   AND CONSTRAINT_TYPE = 'FOREIGN KEY'`); n != 1 {
		t.Fatalf("fk_sprints_weekly_rule count = %d, want 1", n)
	}
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sprints' AND INDEX_NAME = 'sprints_weekly_rule_start'
   AND NON_UNIQUE = 0`); n != 2 {
		t.Fatalf("unique sprints_weekly_rule_start columns = %d, want 2", n)
	}
}

// 列が既にあるときは、FK と UNIQUE の処理を行わずに終わる。今の振る舞いを固定するためのテスト
// （列だけがあって FK が無い DB を補うようにするなら、別の変更として行う。L-1326 / L-1513）。
func TestMigrateSprintsWeeklyRuleIDSkipsForeignKeyWhenColumnExists(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustExec(t, db, `ALTER TABLE sprints DROP FOREIGN KEY fk_sprints_weekly_rule`)

	if err := r.migrateSprintsWeeklyRuleID(context.Background()); err != nil {
		t.Fatal(err)
	}

	if n := scalar[int](t, db, `SELECT COUNT(*) FROM information_schema.TABLE_CONSTRAINTS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sprints' AND CONSTRAINT_NAME = 'fk_sprints_weekly_rule'
   AND CONSTRAINT_TYPE = 'FOREIGN KEY'`); n != 0 {
		t.Fatalf("fk_sprints_weekly_rule count = %d, want 0 (the column exists, so nothing more is done)", n)
	}
}
