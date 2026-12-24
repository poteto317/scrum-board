package kanban

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)

// explainRow is one row of EXPLAIN, every column read as text ("" for NULL).
type explainRow map[string]string

func explainSearch(t *testing.T, db *sql.DB, query string, args []any) []explainRow {
	t.Helper()
	rows, err := db.Query("EXPLAIN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []explainRow
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err = rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		row := explainRow{}
		for i, name := range columns {
			row[name] = values[i].String
		}
		out = append(out, row)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// searchIndexFixture is the data the plan test measures: a small target project, a large other one, and a viewer.
type searchIndexFixture struct {
	projects [2]int64
	viewerID int64
}

// newSearchIndexFixture creates two projects and a member, and fills them with searchable items.
// The first project is a small share of all items. With an even split MySQL sees the project index and the global
// one as nearly equal and may pick either from one run to the next; both avoid the sort, but this test wants the
// project index to be the clear choice.
func newSearchIndexFixture(t *testing.T, r MySQLRepository) searchIndexFixture {
	t.Helper()
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	var f searchIndexFixture
	for i := range f.projects {
		p, err := r.CreateProject(ctx, fmt.Sprintf("search-index-%d-%d", stamp, i))
		if err != nil {
			t.Fatal(err)
		}
		f.projects[i] = p.ID
	}
	viewer, err := r.CreateUser(ctx, UserCreateInput{LoginName: fmt.Sprintf("search-index-%d", stamp), Password: "pw-for-test-1", DisplayName: "viewer", Role: RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	f.viewerID = viewer.ID
	insertSearchItems(t, r, f.projects[0], f.viewerID, 3000)
	insertSearchItems(t, r, f.projects[1], f.viewerID, 15000)
	seedItemNumbers(t, r, f.projects)
	seedViewAllowlist(t, r, f.projects, f.viewerID)
	// A larger sample makes the persistent statistics (and so the plan) steadier from one run to the next.
	mustExec(t, r.DB, "ALTER TABLE items STATS_SAMPLE_PAGES=200")
	mustExec(t, r.DB, "ANALYZE TABLE items, item_numbers, item_acl_entries")
	return f
}

// insertSearchItems adds count items to the project in batches: a mix of open and restricted ones (the viewer
// created some of the restricted), with updated_at spread over time.
func insertSearchItems(t *testing.T, r MySQLRepository, projectID, viewerID int64, count int) {
	t.Helper()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for start := 0; start < count; start += 500 {
		var placeholders []string
		var args []any
		for i := start; i < min(start+500, count); i++ {
			access := "open"
			var createdBy any
			if i%20 == 0 {
				access = "restricted"
				if i%40 == 0 {
					createdBy = viewerID
				}
			}
			updated := base.Add(time.Duration((i*7919)%200000) * time.Second)
			placeholders = append(placeholders, "(1,?,?,?,'',?,?,?,?,?)")
			args = append(args, projectID, fmt.Sprintf("search item %d", i), fmt.Sprintf("lorem ipsum %d", i), i, access, createdBy, updated, updated)
		}
		mustExec(t, r.DB, "INSERT INTO items (column_id, project_id, title, description, solution, position, view_access, created_by_user_id, created_at, updated_at) VALUES "+strings.Join(placeholders, ","), args...)
	}
}

// seedItemNumbers gives every item of the projects its number (the search joins item_numbers).
func seedItemNumbers(t *testing.T, r MySQLRepository, projects [2]int64) {
	t.Helper()
	mustExec(t, r.DB, `INSERT INTO item_numbers (item_id, project_id, item_number)
SELECT id, project_id, ROW_NUMBER() OVER (PARTITION BY project_id ORDER BY id) FROM items WHERE project_id IN (?,?)`, projects[0], projects[1])
}

// seedViewAllowlist lets the viewer see a third of the restricted items.
func seedViewAllowlist(t *testing.T, r MySQLRepository, projects [2]int64, viewerID int64) {
	t.Helper()
	mustExec(t, r.DB, `INSERT INTO item_acl_entries (item_id, user_id, capability)
SELECT id, ?, 'view' FROM items WHERE project_id IN (?,?) AND view_access='restricted' AND id%3=0`, viewerID, projects[0], projects[1])
}

// requirePlanReadsInOrder fails unless the plan reads the items (alias c) through wantKey without a full scan, a
// filesort or a temporary table anywhere in the plan.
func requirePlanReadsInOrder(t *testing.T, plan []explainRow, wantKey string) {
	t.Helper()
	var sawItems bool
	for _, row := range plan {
		if strings.Contains(row["Extra"], "filesort") || strings.Contains(row["Extra"], "Using temporary") {
			t.Fatalf("the plan sorts or uses a temporary table: %v", plan)
		}
		if row["table"] != "c" {
			continue
		}
		sawItems = true
		if row["type"] == "ALL" {
			t.Fatalf("items is scanned in full: %v", plan)
		}
		if row["key"] != wantKey {
			t.Fatalf("items uses key %q, want %q: %v", row["key"], wantKey, plan)
		}
	}
	if !sawItems {
		t.Fatalf("no row for the items table (alias c; was the alias renamed?) in the plan: %v", plan)
	}
}

// The search orders by updated_at; the indexes must let MySQL read in that order instead of sorting.
// The check is about the sort only: a term that matches few rows still reads many rows, because LIKE '%term%' cannot
// use an index and each row is fetched by primary key. This test does not claim otherwise.
// (projectUpdatedIndex and updatedIndex are defined in item_search_index_migrate_integration_test.go, next to the
// column lists they are checked against.)
func TestMySQLItemSearchIndexPlanReadsInUpdatedOrder(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	f := newSearchIndexFixture(t, r)
	viewers := map[string]ItemSearchViewer{"admin": {Admin: true, Projects: allProjects()}, "member": {UserID: f.viewerID, Projects: someProjects(f.projects[:])}}
	cases := []struct {
		name      string
		projectID int64
		terms     []string
		wantKey   string
	}{
		{"project with a term", f.projects[0], []string{"lorem"}, projectUpdatedIndex},
		{"project without a term", f.projects[0], nil, projectUpdatedIndex},
		{"every project with a term", 0, []string{"lorem"}, updatedIndex},
	}
	for _, tc := range cases {
		for viewerName, viewer := range viewers {
			t.Run(tc.name+"/"+viewerName, func(t *testing.T) {
				query, args := projectItemSearchSQL(tc.projectID, ItemSearch{Terms: tc.terms, Viewer: viewer})
				requirePlanReadsInOrder(t, explainSearch(t, r.DB, query, args), tc.wantKey)
			})
		}
	}
}
