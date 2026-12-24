package kanban

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// sharedLabelTables puts labels back to what it was before labels belonged to projects.
var sharedLabelTables = []string{
	`ALTER TABLE labels DROP FOREIGN KEY fk_labels_project`,
	`ALTER TABLE labels ADD UNIQUE KEY uq_labels_name_key (name_key)`,
	`ALTER TABLE labels DROP INDEX uq_labels_project_name_key`,
	`ALTER TABLE labels DROP COLUMN project_id`,
}

// unboundLabelTables is a migration that stopped before its last step.
var unboundLabelTables = []string{
	`ALTER TABLE labels DROP FOREIGN KEY fk_labels_project`,
	`ALTER TABLE labels MODIFY project_id BIGINT NULL`,
}

func execAll(t *testing.T, db *sql.DB, queries []string) {
	t.Helper()
	for _, q := range queries {
		mustExec(t, db, q)
	}
}

func queryStrings(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.Query(query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// The tables are read directly: attachLabels hides the rows these tests look for.
const (
	labelsOfItems      = `SELECT CONCAT_WS('/', il.item_id, l.name, l.color) s FROM item_labels il JOIN labels l ON l.id=il.label_id ORDER BY s`
	labelsOfProjects   = `SELECT CONCAT_WS('/', project_id, name, color) s FROM labels ORDER BY s`
	labelRows          = `SELECT CONCAT_WS('/', id, project_id, name, name_key, color, created_at, updated_at) FROM labels ORDER BY id`
	itemLabelRows      = `SELECT CONCAT_WS('/', item_id, label_id) FROM item_labels ORDER BY item_id, label_id`
	foreignLabelsCount = `SELECT COUNT(*) FROM item_labels il JOIN items c ON c.id=il.item_id JOIN labels l ON l.id=il.label_id WHERE NOT (l.project_id <=> c.project_id)`
)

type labelMigration struct {
	db    *sql.DB
	r     MySQLRepository
	p2    int64
	items map[string]int64
}

// newLabelMigration has the projects 1 and p2, p2 first in the order, with items in both.
func newLabelMigration(t *testing.T) labelMigration {
	t.Helper()
	db := mysqlTestDB(t, "")
	m := labelMigration{db: db, r: MySQLRepository{DB: db}, items: map[string]int64{}}
	m.p2 = must(m.r.CreateProject(t.Context(), "second"))(t).ID
	mustExec(t, db, `UPDATE projects SET position=IF(id=?,0,5)`, m.p2)
	for _, item := range []struct {
		name    string
		project int64
	}{{"one", 1}, {"uno", 1}, {"trashed-1", 1}, {"archived-1", 1}, {"two", m.p2}, {"trashed-2", m.p2}, {"archived-2", m.p2}} {
		m.items[item.name] = must(m.r.CreateItem(t.Context(), ItemInput{ColumnID: columnIn(t, m.r, item.project, "Todo"), ProjectID: &item.project, Title: item.name}))(t).ID
	}
	mustExec(t, db, `UPDATE items SET deleted_at=UTC_TIMESTAMP(6) WHERE title LIKE 'trashed-%'`)
	mustExec(t, db, `UPDATE items SET archived_at=UTC_TIMESTAMP(6) WHERE title LIKE 'archived-%'`)
	return m
}

func (m labelMigration) sharedLabel(t *testing.T, id int64, name, color string, items ...string) {
	t.Helper()
	mustExec(t, m.db, `INSERT INTO labels(id,name,name_key,color) VALUES(?,?,?,?)`, id, name, LabelNameKey(name), color)
	m.attach(t, id, items...)
}

func (m labelMigration) label(t *testing.T, id int64, project any, name, color string, items ...string) {
	t.Helper()
	mustExec(t, m.db, `INSERT INTO labels(id,project_id,name,name_key,color) VALUES(?,?,?,?,?)`, id, project, name, LabelNameKey(name), color)
	m.attach(t, id, items...)
}

func (m labelMigration) attach(t *testing.T, id int64, items ...string) {
	t.Helper()
	for _, item := range items {
		mustExec(t, m.db, `INSERT INTO item_labels(item_id,label_id) VALUES(?,?)`, m.items[item], id)
	}
}

func (m labelMigration) run(t *testing.T) {
	t.Helper()
	if err := m.r.InitializeLabelProjects(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, m.db, foreignLabelsCount); n != 0 {
		t.Errorf("%d items carry a label of another project", n)
	}
}

func (m labelMigration) wantLabels(t *testing.T, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := queryStrings(t, m.db, labelsOfProjects); !slices.Equal(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}
}

// Every state a start can find ends in the tables of 001_schema.sql.
func TestInitializeLabelProjectsTablesMySQL(t *testing.T) {
	m := newLabelMigration(t)
	want := tableShape(t, m.db, "labels")
	for _, tc := range []struct {
		name string
		undo []string
	}{
		{"already migrated", nil},
		{"before the migration", sharedLabelTables},
		{"stopped after the column", []string{
			`ALTER TABLE labels DROP FOREIGN KEY fk_labels_project`,
			`ALTER TABLE labels MODIFY project_id BIGINT NULL`,
			`ALTER TABLE labels ADD UNIQUE KEY uq_labels_name_key (name_key)`,
			`ALTER TABLE labels DROP INDEX uq_labels_project_name_key`,
		}},
		{"stopped between the indexes", []string{
			`ALTER TABLE labels DROP FOREIGN KEY fk_labels_project`,
			`ALTER TABLE labels MODIFY project_id BIGINT NULL`,
			`ALTER TABLE labels ADD UNIQUE KEY uq_labels_name_key (name_key)`,
		}},
		{"stopped before the foreign key", unboundLabelTables},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execAll(t, m.db, tc.undo)
			m.run(t)
			if got := tableShape(t, m.db, "labels"); got != want {
				t.Errorf("labels =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestInitializeLabelProjectsKeepsTheLabelsOfItemsMySQL(t *testing.T) {
	m := newLabelMigration(t)
	execAll(t, m.db, sharedLabelTables)
	m.sharedLabel(t, 101, "only-1", "#000001", "one", "uno")
	m.sharedLabel(t, 102, "both", "#000002", "two", "one")
	m.sharedLabel(t, 103, "unused", "#000003")
	// Project 1 is not the first one, where an unused label would go.
	m.sharedLabel(t, 104, "trash", "#000004", "trashed-1")
	m.sharedLabel(t, 105, "archive", "#000005", "archived-1")
	m.sharedLabel(t, 106, "trash-copy", "#000006", "one", "trashed-2")
	m.sharedLabel(t, 107, "archive-copy", "#000007", "one", "archived-2")
	// A database from before #400: the column is added later in the same start.
	mustExec(t, m.db, `ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`)
	mustExec(t, m.db, `ALTER TABLE projects DROP COLUMN created_by_user_id`)
	before := queryStrings(t, m.db, labelsOfItems)

	m.run(t)
	if after := queryStrings(t, m.db, labelsOfItems); len(before) != 10 || !slices.Equal(after, before) {
		t.Errorf("labels of the items = %q, want %q", after, before)
	}
	p2 := fmt.Sprint(m.p2)
	m.wantLabels(t, "1/only-1/#000001", "1/both/#000002", p2+"/both/#000002", p2+"/unused/#000003", "1/trash/#000004", "1/archive/#000005",
		"1/trash-copy/#000006", p2+"/trash-copy/#000006", "1/archive-copy/#000007", p2+"/archive-copy/#000007")
	if got := scalar[int64](t, m.db, `SELECT project_id FROM labels WHERE id=102`); got != 1 {
		t.Errorf("the id went to project %d, want the smallest that uses it", got)
	}

	labels, items := queryStrings(t, m.db, labelRows), queryStrings(t, m.db, itemLabelRows)
	m.run(t)
	if again := queryStrings(t, m.db, labelRows); !slices.Equal(again, labels) {
		t.Errorf("the second start changed the labels: %q, want %q", again, labels)
	}
	if again := queryStrings(t, m.db, itemLabelRows); !slices.Equal(again, items) {
		t.Errorf("the second start changed the labels of the items: %q, want %q", again, items)
	}
}

// What an older server leaves behind while it runs next to the new version.
func TestInitializeLabelProjectsRepairsMySQL(t *testing.T) {
	t.Run("labels of other projects", func(t *testing.T) {
		m := newLabelMigration(t)
		m.label(t, 101, 1, "Moved", "#000001", "two")
		m.label(t, 102, 1, "Both", "#000002", "two")
		m.label(t, 103, m.p2, "both", "#000003", "two")
		for i := range MaxProjectLabels {
			m.label(t, int64(1000+i), m.p2, fmt.Sprintf("full-%d", i), "#64748b")
		}
		m.run(t)
		two := fmt.Sprint(m.items["two"])
		if got, want := queryStrings(t, m.db, labelsOfItems), []string{two + "/both/#000003", two + "/Moved/#000001"}; !slices.Equal(got, want) {
			t.Errorf("labels of the items = %q, want %q", got, want)
		}
		if n := scalar[int](t, m.db, `SELECT COUNT(*) FROM labels WHERE project_id=1`); n != 2 {
			t.Errorf("project 1 has %d labels, want its 2", n)
		}
	})
	t.Run("labels without a project", func(t *testing.T) {
		m := newLabelMigration(t)
		execAll(t, m.db, unboundLabelTables)
		m.label(t, 101, nil, "Twice", "#000001", "one")
		m.label(t, 102, nil, "twice", "#000002", "uno")
		m.label(t, 103, 1, "Known", "#000003")
		m.label(t, 104, nil, "known", "#000004", "one")
		m.run(t)
		m.wantLabels(t, "1/Twice/#000001", "1/Known/#000003")
		one, uno := fmt.Sprint(m.items["one"]), fmt.Sprint(m.items["uno"])
		want := []string{one + "/Known/#000003", one + "/Twice/#000001", uno + "/Twice/#000001"}
		slices.Sort(want)
		if got := queryStrings(t, m.db, labelsOfItems); !slices.Equal(got, want) {
			t.Errorf("labels of the items = %q, want %q", got, want)
		}
	})
	t.Run("labels of a deleted project", func(t *testing.T) {
		m := newLabelMigration(t)
		execAll(t, m.db, unboundLabelTables)
		m.label(t, 101, 9999, "orphan", "#000001")
		m.run(t)
		m.wantLabels(t, fmt.Sprintf("%d/orphan/#000001", m.p2))
	})
}

func TestInitializeLabelProjectsConcurrentStartsMySQL(t *testing.T) {
	m := newLabelMigration(t)
	execAll(t, m.db, sharedLabelTables)
	m.sharedLabel(t, 101, "both", "#000001", "one", "two")
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = m.r.InitializeLabelProjects(t.Context()) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("start %d: %v", i, err)
		}
	}
	m.wantLabels(t, "1/both/#000001", fmt.Sprintf("%d/both/#000001", m.p2))
}

func TestInitializeLabelProjectsWaitsMySQL(t *testing.T) {
	m := newLabelMigration(t)
	stopped := func(t *testing.T) error {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 700*time.Millisecond)
		defer cancel()
		return m.r.InitializeLabelProjects(ctx)
	}
	t.Run("for another start", func(t *testing.T) {
		execAll(t, m.db, sharedLabelTables)
		holder := must(m.db.Conn(t.Context()))(t)
		defer holder.Close()
		var locked int
		if err := holder.QueryRowContext(t.Context(), `SELECT GET_LOCK(?, 0)`, labelProjectsMigrateLock).Scan(&locked); err != nil || locked != 1 {
			t.Fatalf("holding the lock: %d %v", locked, err)
		}
		if err := stopped(t); err == nil {
			t.Error("ran while another start held the lock")
		}
		if must(m.r.columnExists(t.Context(), "labels", "project_id"))(t) {
			t.Error("changed the table outside the lock")
		}
		if _, err := holder.ExecContext(t.Context(), `DO RELEASE_LOCK(?)`, labelProjectsMigrateLock); err != nil {
			t.Fatal(err)
		}
		m.run(t)
	})
	t.Run("for writers of items", func(t *testing.T) {
		tx := must(m.db.BeginTx(t.Context(), nil))(t)
		defer tx.Rollback()
		must(lockColumnRows(t.Context(), tx))(t)
		if err := stopped(t); err == nil || !strings.Contains(err.Error(), "split labels") {
			t.Errorf("= %v, want it to wait for the lock of the columns", err)
		}
	})
}
