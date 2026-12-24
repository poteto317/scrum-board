package kanban

import (
	"database/sql"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestColumnHomes(t *testing.T) {
	projects := []int64{3, 1, 2} // display order
	for _, tc := range []struct {
		name          string
		scope, usedBy []int64
		projects      []int64
		want          []int64
	}{
		{"shown everywhere", nil, nil, projects, []int64{1, 2, 3}},
		{"shown in one", []int64{2}, nil, projects, []int64{2}},
		{"used outside the scope", []int64{2}, []int64{3}, projects, []int64{2, 3}},
		{"scope of deleted projects only", []int64{8}, nil, projects, []int64{3}},
		{"used by a deleted project", []int64{2}, []int64{8}, projects, []int64{2}},
		{"no projects", nil, nil, nil, []int64{}},
	} {
		if got := columnHomes(tc.scope, tc.usedBy, tc.projects); !slices.Equal(got, tc.want) {
			t.Errorf("%s = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// queryLines reads a query of one text column. The tests of the migration look at the tables
// directly: the reading functions would hide a row that is wrong.
func queryLines(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.Query(query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func wantLines(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// sharedColumnsDB is a database as the version before left it: projects 1, 2 and 3 (shown in the order
// 3, 1, 2) share the columns Todo, Doing and Done (ids 1 to 3).
func sharedColumnsDB(t *testing.T) (*sql.DB, MySQLRepository) {
	t.Helper()
	db := mysqlTestDB(t, "")
	mustExec(t, db, `ALTER TABLE board_columns DROP FOREIGN KEY fk_board_columns_project, DROP INDEX uq_board_columns_project_name, DROP COLUMN project_id,
 ADD UNIQUE KEY unique_column_name (name)`)
	mustExec(t, db, `DROP TABLE project_board_settings`)
	mustExec(t, db, `DELETE FROM items`)
	mustExec(t, db, `DELETE FROM board_columns WHERE id>3`)
	mustExec(t, db, `UPDATE board_columns SET project_ids=NULL, position=id-1`)
	mustExec(t, db, `INSERT INTO projects(id, name, position) VALUES(2, 'two', 2), (3, 'three', 0)`)
	mustExec(t, db, `UPDATE projects SET position=1 WHERE id=1`)
	return db, MySQLRepository{DB: db}
}

func startColumns(t *testing.T, r MySQLRepository) {
	t.Helper()
	if err := r.InitializeColumnScopes(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeColumnProjects(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func columnLines(t *testing.T, db *sql.DB) []string {
	t.Helper()
	return queryLines(t, db, `SELECT CONCAT(project_id, ' ', name, ' ', position) FROM board_columns ORDER BY project_id, position, id`)
}

// pointerLines lists the rows of table as "<key>: <their project>/<project of the column> <name>".
func pointerLines(t *testing.T, db *sql.DB, table, key string) []string {
	t.Helper()
	return queryLines(t, db, `SELECT CONCAT(t.`+key+`, ': ', t.project_id, '/', COALESCE(CONCAT(c.project_id, ' ', c.name), 'none'))
 FROM `+table+` t LEFT JOIN board_columns c ON c.id=t.column_id ORDER BY t.id`)
}

func addProposal(t *testing.T, db *sql.DB, projectID, columnID int64, title string) {
	t.Helper()
	mustExec(t, db, `SET FOREIGN_KEY_CHECKS=0;
INSERT INTO project_ai_proposals(message_id, project_id, user_id, kind, column_id, title) VALUES(1, ?, 1, 'item_create', ?, ?);
SET FOREIGN_KEY_CHECKS=1`, projectID, columnID, title)
}

func addRule(t *testing.T, db *sql.DB, projectID, columnID int64, name string) {
	t.Helper()
	mustExec(t, db, `INSERT INTO recurring_rules(project_id, name, title, description, cron, timezone, column_id) VALUES(?, ?, 't', '', '0 9 * * *', 'Asia/Tokyo', ?)`,
		projectID, name, columnID)
}

func TestInitializeColumnProjectsSplitsSharedColumnsMySQL(t *testing.T) {
	db, r := sharedColumnsDB(t)
	mustExec(t, db, `INSERT INTO board_columns(id, name, position, project_ids) VALUES
 (12, '運用受付', 3, '[2]'), (13, '範囲外でも使用', 4, '[2]'), (14, '消えた先', 5, '[99]')`)
	mustExec(t, db, `INSERT INTO items(id, project_id, column_id, title, description, position, updated_at, done_at, deleted_at, archived_at) VALUES
 (1, 1, 2, 'one', '', 0, '2026-01-01', NULL, NULL, NULL),
 (2, 2, 2, 'two', '', 0, '2026-01-02', NULL, NULL, NULL),
 (3, 3, 3, 'done', '', 0, '2026-01-03', '2026-01-03', NULL, NULL),
 (4, 2, 1, 'trash', '', 0, '2026-01-04', NULL, '2026-01-04', NULL),
 (5, 3, 3, 'archive', '', 0, '2026-01-05', '2026-01-05', NULL, '2026-01-05'),
 (6, 3, 13, 'outside', '', 0, '2026-01-06', NULL, NULL, NULL)`)
	addRule(t, db, 2, 2, "rule")
	addProposal(t, db, 3, 2, "known")
	addProposal(t, db, 3, 12, "hidden")
	times := func() []string {
		return queryLines(t, db, `SELECT CONCAT_WS(' ', id, updated_at, done_at) FROM items ORDER BY id`)
	}
	before := times()

	startColumns(t, r)

	want := []string{
		"1 Todo 0", "1 Doing 1", "1 Done 2",
		"2 Todo 0", "2 Doing 1", "2 Done 2", "2 運用受付 3", "2 範囲外でも使用 4",
		"3 Todo 0", "3 Doing 1", "3 Done 2", "3 範囲外でも使用 4", "3 消えた先 5",
	}
	wantLines(t, "columns", columnLines(t, db), want...)
	wantLines(t, "items", pointerLines(t, db, "items", "title"),
		"one: 1/1 Doing", "two: 2/2 Doing", "done: 3/3 Done", "trash: 2/2 Todo", "archive: 3/3 Done", "outside: 3/3 範囲外でも使用")
	wantLines(t, "rules", pointerLines(t, db, "recurring_rules", "name"), "rule: 2/2 Doing")
	wantLines(t, "proposals", pointerLines(t, db, "project_ai_proposals", "title"), "known: 3/3 Doing", "hidden: 3/none")
	wantLines(t, "times", times(), before...)
	wantLines(t, "project_ids of an older version", queryLines(t, db, `SELECT name FROM board_columns WHERE project_ids<>JSON_ARRAY(project_id) OR project_ids IS NULL`))

	everything := func() []string {
		return slices.Concat(filterRows(t, db), queryLines(t, db, `SELECT CONCAT_WS(' ', id, project_id, name, position, project_ids) FROM board_columns ORDER BY id`),
			queryLines(t, db, `SELECT CONCAT_WS(' ', id, column_id, updated_at) FROM items ORDER BY id`),
			queryLines(t, db, `SELECT CONCAT_WS(' ', project_id, card_layout, mobile_board_column_id) FROM project_board_settings ORDER BY project_id`))
	}
	first := everything()
	startColumns(t, r)
	wantLines(t, "second start", everything(), first...)
}

func TestInitializeColumnProjectsFollowsListFiltersMySQL(t *testing.T) {
	db, r := sharedColumnsDB(t)
	mustExec(t, db, `INSERT INTO board_columns(id, name, position, project_ids) VALUES(12, 'OnlyOne', 3, '[1]')`)
	mustExec(t, db, `DELETE FROM user_list_filters`)
	admin, _ := adminContext(t, r)
	for project, board := range map[int64]string{1: `[1, 12]`, 2: `[2, 12, 3]`, 3: `null`} {
		mustExec(t, db, `INSERT INTO user_list_filters(user_id, project_id, board_status_ids, board_label_ids, backlog_status_ids, backlog_label_ids)
 VALUES(?, ?, ?, '[]', '["x"]', '[]')`, admin.ID, project, board)
	}
	startColumns(t, r)
	wantLines(t, "filters", queryLines(t, db, `SELECT CONCAT(f.project_id, ' ', c.project_id, ' ', c.name)
 FROM user_list_filters f JOIN JSON_TABLE(f.board_status_ids, '$[*]' COLUMNS(id BIGINT PATH '$')) j JOIN board_columns c ON c.id=j.id
 ORDER BY f.project_id, c.position`), "1 1 Todo", "1 1 OnlyOne", "2 2 Doing", "2 2 Done")
	wantLines(t, "what cannot be read stays", queryLines(t, db, `SELECT CONCAT_WS(' ', project_id, IF(project_id=3, board_status_ids, JSON_LENGTH(board_status_ids)), backlog_status_ids)
 FROM user_list_filters ORDER BY project_id`), `1 2 ["x"]`, `2 2 ["x"]`, `3 null ["x"]`)
}

func TestInitializeColumnProjectsCopiesSettingsOnceMySQL(t *testing.T) {
	db, r := sharedColumnsDB(t)
	mustExec(t, db, `UPDATE board_columns SET project_ids='[1, 2]' WHERE id=2`)
	mustExec(t, db, `REPLACE INTO board_settings(setting_key, setting_value) VALUES('card_layout', 'free'), ('mobile_board_column_id', '2')`)
	settings := func() []string {
		return queryLines(t, db, `SELECT CONCAT_WS(' ', s.project_id, s.card_layout, c.project_id, c.name)
 FROM project_board_settings s LEFT JOIN board_columns c ON c.id=s.mobile_board_column_id ORDER BY s.project_id`)
	}
	startColumns(t, r)
	wantLines(t, "copied", settings(), "1 free 1 Doing", "2 free 2 Doing", "3 free")
	mustExec(t, db, `UPDATE project_board_settings SET card_layout='pack', mobile_board_column_id=NULL WHERE project_id=2`)
	startColumns(t, r)
	wantLines(t, "after a change and another start", settings(), "1 free 1 Doing", "2 pack", "3 free")
}

// Each state is what a start leaves when it stops there.
func TestInitializeColumnProjectsResumesMySQL(t *testing.T) {
	want := []string{"1 Todo 0", "1 Doing 1", "1 Done 2", "2 Todo 0", "2 Doing 1", "2 Done 2", "3 Todo 0", "3 Doing 1", "3 Done 2"}
	for name, stop := range map[string]func(*testing.T, *sql.DB, MySQLRepository){
		"column added": func(t *testing.T, _ *sql.DB, r MySQLRepository) {
			if err := r.InitializeColumnScopes(t.Context()); err != nil {
				t.Fatal(err)
			}
		},
		"unique key swapped": func(t *testing.T, db *sql.DB, r MySQLRepository) {
			if err := r.InitializeColumnScopes(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := r.swapColumnNameKey(t.Context()); err != nil {
				t.Fatal(err)
			}
		},
		"split without NOT NULL": func(t *testing.T, db *sql.DB, r MySQLRepository) {
			startColumns(t, r)
			mustExec(t, db, `ALTER TABLE board_columns DROP FOREIGN KEY fk_board_columns_project, MODIFY COLUMN project_id BIGINT NULL`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			db, r := sharedColumnsDB(t)
			mustExec(t, db, `INSERT INTO items(project_id, column_id, title, description) VALUES(2, 2, 'two', '')`)
			stop(t, db, r)
			startColumns(t, r)
			wantLines(t, "columns", columnLines(t, db), want...)
			wantLines(t, "items", pointerLines(t, db, "items", "title"), "two: 2/2 Doing")
			if ok, err := r.foreignKeyExists(t.Context(), "board_columns", "fk_board_columns_project"); err != nil || !ok {
				t.Errorf("foreign key = %v, %v", ok, err)
			}
		})
	}
}

// What an older version, which still serves while the new one starts, may write.
func TestInitializeColumnProjectsRepairsRowsOfAnOlderVersionMySQL(t *testing.T) {
	db, r := sharedColumnsDB(t)
	startColumns(t, r)
	mustExec(t, db, `ALTER TABLE board_columns DROP FOREIGN KEY fk_board_columns_project, MODIFY COLUMN project_id BIGINT NULL`)
	mustExec(t, db, `INSERT INTO board_columns(id, project_id, project_ids, name, position) VALUES
 (50, NULL, '[1, 2, 3]', 'Todo', 0), (51, 3, '[3]', 'OnlyThree', 9)`)
	mustExec(t, db, `INSERT INTO projects(id, name, position) VALUES(4, 'new', 3)`)
	mustExec(t, db, `INSERT INTO items(project_id, column_id, title, description) VALUES
 (2, 50, 'null column', ''), (2, 3, 'column of project 1', ''), (1, 51, 'unknown name', ''), (4, 2, 'new project', '')`)
	addRule(t, db, 1, 50, "rule")
	addProposal(t, db, 3, 50, "proposal")

	startColumns(t, r)

	wantLines(t, "items", pointerLines(t, db, "items", "title"),
		"null column: 2/2 Todo", "column of project 1: 2/2 Done", "unknown name: 1/1 OnlyThree", "new project: 4/4 Doing")
	wantLines(t, "rules", pointerLines(t, db, "recurring_rules", "name"), "rule: 1/1 Todo")
	wantLines(t, "proposals", pointerLines(t, db, "project_ai_proposals", "title"), "proposal: 3/3 Todo")
	wantLines(t, "columns of the new project", queryLines(t, db, `SELECT name FROM board_columns WHERE project_id=4 ORDER BY position`), defaultColumnNames...)
	wantLines(t, "settings of the new project", queryLines(t, db, `SELECT card_layout FROM project_board_settings WHERE project_id=4`))
	wantLines(t, "column 50", queryLines(t, db, `SELECT name FROM board_columns WHERE id=50`))
}

func TestInitializeColumnProjectsMatchesSchemaMySQL(t *testing.T) {
	shape := func(db *sql.DB) []string {
		var name, ddl string
		if err := db.QueryRow(`SHOW CREATE TABLE board_columns`).Scan(&name, &ddl); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(regexp.MustCompile(` AUTO_INCREMENT=\d+`).ReplaceAllString(ddl, ""), "\n")
		for i, l := range lines {
			lines[i] = strings.TrimSuffix(l, ",")
		}
		slices.Sort(lines)
		return lines
	}
	fresh := shape(mysqlTestDB(t, ""))
	db, r := sharedColumnsDB(t)
	startColumns(t, r)
	wantLines(t, "board_columns", shape(db), fresh...)
}
