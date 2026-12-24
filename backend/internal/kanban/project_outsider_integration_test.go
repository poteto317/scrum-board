package kanban

import (
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// outsiderMySQLFixture stores the records of outsiderFixture for owner in MySQL. It returns the
// number of outsiderItem.
func outsiderMySQLFixture(t *testing.T, r MySQLRepository, admin, owner User) int64 {
	t.Helper()
	ctx := withUser(t.Context(), admin)
	secret := apiKeyTestUser(t, r, outsiderSecret, RoleMember)
	mustExec(t, r.DB, `ALTER TABLE projects AUTO_INCREMENT=2`)
	for id := int64(2); id <= 4; id++ {
		p, err := r.CreateProject(withUser(t.Context(), secret), outsiderSecret)
		if err != nil || p.ID != id {
			t.Fatalf("project = %+v, %v, want id %d", p, err, id)
		}
	}
	mustExec(t, r.DB, fmt.Sprintf(`ALTER TABLE items AUTO_INCREMENT=%d`, outsiderItem))
	project, number := int64(2), int64(0)
	for id := int64(outsiderItem); id <= outsiderArchived; id++ {
		it, err := r.CreateItem(ctx, ItemInput{ColumnID: 1, ProjectID: &project, Title: outsiderSecret, Description: outsiderSecret, PRURLs: []string{outsiderPRURL}})
		if err != nil || it.ID != id {
			t.Fatalf("item = %+v, %v, want id %d", it, err, id)
		}
		if id == outsiderItem {
			number = it.Number
		}
	}
	for _, q := range []struct {
		query string
		args  []any
	}{
		{`UPDATE items SET view_access='public'`, nil},
		{`UPDATE items SET deleted_at=NOW(6) WHERE id=?`, []any{outsiderTrash}},
		{`UPDATE items SET done_at=NOW(6), archived_at=NOW(6), column_id=3 WHERE id=?`, []any{outsiderArchived}},
		{`INSERT INTO item_comments(id, item_id, body) VALUES(11, 11, ?)`, []any{outsiderSecret}},
		{`INSERT INTO item_ai_messages(id, item_id, role, body) VALUES(11, 11, 'user', ?)`, []any{outsiderSecret}},
		{`INSERT INTO item_attachments(id, item_id, field, object_key, content_type, byte_size, original_name) VALUES(11, 11, 'description', 'k', 'image/png', 1, ?)`, []any{outsiderSecret}},
		{`INSERT INTO project_ai_conversations(id, project_id, user_id, title) VALUES(11, 2, ?, ?)`, []any{owner.ID, outsiderSecret}},
		{`INSERT INTO project_ai_messages(id, project_id, user_id, conversation_id, role, body) VALUES(11, 2, ?, 11, 'assistant', ?)`, []any{owner.ID, outsiderSecret}},
		{`INSERT INTO project_ai_proposals(id, message_id, project_id, user_id, kind, title) VALUES(11, 11, 2, ?, 'item_create', ?)`, []any{owner.ID, outsiderSecret}},
		{`INSERT INTO project_ai_chat_images(id, project_id, user_id, content_type, bytes) VALUES(11, 2, ?, 'image/png', 'x')`, []any{owner.ID}},
		{`INSERT INTO roadmap_nodes(id, project_id, title, description) VALUES(11, 2, ?, '')`, []any{outsiderSecret}},
		{`INSERT INTO coverage_records(id, project_id, percent, branch, note, created_by_user_id) VALUES(11, 2, 1, 'main', ?, 1)`, []any{outsiderSecret}},
		{`INSERT INTO code_line_records(id, project_id, product_lines, test_lines, branch, note, created_by_user_id) VALUES(11, 2, 1, 1, 'main', ?, 1)`, []any{outsiderSecret}},
		{`INSERT INTO perf_records(id, project_id, label, samples_json, created_by_user_id) VALUES(11, 2, ?, '[]', 1)`, []any{outsiderSecret}},
		{`INSERT INTO recurring_rules(id, project_id, name, title, description, cron, timezone, column_id) VALUES(11, 2, ?, 't', '', '0 9 * * 1', 'UTC', 1)`, []any{outsiderSecret}},
		{`INSERT INTO sprint_weekly_rules(id, project_id, name, goal) VALUES(11, 2, ?, '')`, []any{outsiderSecret}},
		{`INSERT INTO sprints(id, project_id, name, goal, start_date, end_date, status) VALUES(11, 2, ?, '', '2027-01-04', '2027-01-10', 'planned')`, []any{outsiderSecret}},
		{`INSERT INTO sprints(id, project_id, name, goal, start_date, end_date, status) VALUES(12, 4, ?, '', '2027-01-04', '2027-01-10', 'active')`, []any{outsiderSecret}},
	} {
		if _, err := r.DB.Exec(q.query, q.args...); err != nil {
			t.Fatalf("%s: %v", q.query, err)
		}
	}
	if _, err := r.ListItemTemplatesEnsuringSeeds(ctx, 2); err != nil {
		t.Fatal(err)
	}
	return number
}

// tableChecksums has a checksum of every table except those a refused request may write to.
func tableChecksums(t *testing.T, db *sql.DB) map[string]int64 {
	t.Helper()
	rows, err := db.Query(`SELECT table_name FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name NOT IN ('sessions', 'security_audit_events')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sums := map[string]int64{}
	for _, name := range names {
		var table string
		var sum sql.NullInt64
		if err := db.QueryRow("CHECKSUM TABLE `"+name+"`").Scan(&table, &sum); err != nil {
			t.Fatal(err)
		}
		sums[name] = sum.Int64
	}
	return sums
}

// The checks that live in the SQL of the repository, which the memory repository only mirrors.
func TestOutsiderCannotUseAnyProjectRouteMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustInit(t, r)
	admin, err := r.GetUserByLoginName(t.Context(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	outsider := apiKeyTestUser(t, r, "mem", RoleMember)
	if _, err := r.AddProjectMember(t.Context(), 1, outsider.ID); err != nil {
		t.Fatal(err)
	}
	number := outsiderMySQLFixture(t, r, admin, outsider)
	session, err := r.CreateSession(t.Context(), outsider.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	adminSession, err := r.CreateSession(t.Context(), admin.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(r, outsiderOptions(NewMemoryBlobStorage())...)

	notForAdmin := []string{
		"GET /api/items/by-number/{number}/attachments/{id}/content", // no bytes are stored here
		// These belong to the outsider.
		"GET /api/projects/{id}/ai-chat-images/{iid}/content",
		"GET /api/projects/{id}/ai-conversations/{cid}",
	}
	before := tableChecksums(t, db)
	for _, pattern := range routeAccessTable[routeProject] {
		c, ok := outsiderCases[pattern]
		if !ok {
			continue
		}
		t.Run(pattern, func(t *testing.T) {
			if strings.HasPrefix(pattern, "GET ") && !slices.Contains(notForAdmin, pattern) {
				if res := c.send(t, h, pattern, adminSession.ID, outsiderTargets(number)); res.Code != 200 {
					t.Fatalf("as an admin = %d %s: the request proves nothing", res.Code, res.Body)
				}
			}
			got := c.send(t, h, pattern, session.ID, outsiderTargets(number))
			missing := c.send(t, h, pattern, session.ID, noTargets)
			if got.Code != missing.Code || got.Body.String() != missing.Body.String() {
				t.Errorf("= %d %s, want the answer for an unknown id: %d %s", got.Code, got.Body, missing.Code, missing.Body)
			}
			if after := tableChecksums(t, db); !maps.Equal(after, before) {
				t.Errorf("changed the data: %v, want %v", after, before)
				before = after
			}
		})
	}
	for _, tc := range outsiderLists() {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) { tc.check(t, h, session.ID) })
	}
}

// The layout is shared by everyone, so switching it also renumbers what the caller cannot see.
func TestPackingRenumbersEveryProjectMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	p, err := r.CreateProject(t.Context(), "other")
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for range 2 {
		it, err := r.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &p.ID, Title: "x"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, it.ID)
	}
	mustExec(t, r.DB, fmt.Sprintf(`UPDATE items SET offset_y=IF(id=%d, 300, 50) WHERE id IN (%d, %d)`, ids[0], ids[0], ids[1]))
	ctx := withProjectAccess(t.Context(), someProjects(nil))
	for _, layout := range []string{CardLayoutFree, CardLayoutPack} {
		if _, _, err := r.UpdateBoardSettings(ctx, BoardSettings{CardLayout: layout}); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []int{1, 0} {
		if it, err := r.GetItem(t.Context(), ids[i]); err != nil || it.Position != want {
			t.Errorf("item %d is at %d, %v, want %d", i+1, it.Position, err, want)
		}
	}
}
