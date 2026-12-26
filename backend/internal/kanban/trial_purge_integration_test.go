package kanban

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"
)

// ownedRows are the ids that rows of one person refer to, by the name of the column that holds them.
type ownedRows map[string]string // column: comma-separated ids

func ownedBy(t *testing.T, r MySQLRepository, userID, projectID int64) ownedRows {
	t.Helper()
	ids := func(query string) string {
		return scalar[string](t, r.DB, `SELECT COALESCE(GROUP_CONCAT(id), '0') FROM (`+query+`) x`, projectID)
	}
	return ownedRows{
		"user_id": fmt.Sprint(userID), "created_by_user_id": fmt.Sprint(userID), "project_id": fmt.Sprint(projectID),
		"item_id": ids(`SELECT id FROM items WHERE project_id = ?`), "node_id": ids(`SELECT id FROM roadmap_nodes WHERE project_id = ?`),
	}
}

// count returns the number of rows that refer to the person, for every column in the database that can.
func (o ownedRows) count(t *testing.T, r MySQLRepository) map[string]int {
	t.Helper()
	rows, err := r.DB.Query(`SELECT c.table_name, c.column_name FROM information_schema.columns c
 JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
 WHERE c.table_schema = DATABASE() AND c.column_name IN ('user_id', 'created_by_user_id', 'project_id', 'item_id', 'node_id')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var columns [][2]string
	for rows.Next() {
		var c [2]string
		if err := rows.Scan(&c[0], &c[1]); err != nil {
			t.Fatal(err)
		}
		columns = append(columns, c)
	}
	if err := rows.Err(); err != nil || len(columns) < 40 {
		t.Fatal(len(columns), err)
	}
	counts := map[string]int{}
	for _, c := range columns {
		counts[c[0]+"."+c[1]] = scalar[int](t, r.DB, "SELECT COUNT(*) FROM `"+c[0]+"` WHERE `"+c[1]+"` IN ("+o[c[1]]+")")
	}
	return counts
}

// addEverything adds to the sample a row of every other kind, whether or not a trial could make it today.
func addEverything(t *testing.T, r MySQLRepository, userID, projectID int64) {
	t.Helper()
	db := r.DB
	item := scalar[int64](t, db, `SELECT MIN(id) FROM items WHERE project_id = ?`, projectID)
	insert := func(query string, args ...any) int64 {
		t.Helper()
		res, err := db.Exec(query, args...)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	key := fmt.Sprint("p", projectID)
	insert(`INSERT IGNORE INTO user_active_projects(user_id, project_id) VALUES(?, ?)`, userID, projectID)
	insert(`INSERT INTO user_hidden_projects(user_id, project_id) VALUES(?, ?)`, userID, projectID)
	insert(`INSERT INTO project_tech_docs(project_id, tech_stack, infrastructure, environments, notes, version) VALUES(?, 'x', '', '', '', 1)`, projectID)
	insert(`INSERT INTO user_ai_daily_usage(user_id, kind, usage_date, used) VALUES(?, 'trial', '2026-12-24', 1)`, userID)
	insert(`INSERT INTO user_signups(user_id, created_at) VALUES(?, NOW(6))`, userID)
	insert(`INSERT INTO user_list_filters(user_id, project_id, board_status_ids, board_label_ids, backlog_status_ids, backlog_label_ids) VALUES(?, ?, '[]', '[]', '[]', '[]')`, userID, projectID)
	insert(`INSERT INTO user_header_menus(user_id, project_id, payload) VALUES(?, ?, '{}')`, userID, projectID)
	insert(`INSERT INTO user_google_accounts(user_id, subject) VALUES(?, ?)`, userID, key)
	insert(`INSERT INTO user_github_accounts(user_id, github_id) VALUES(?, ?)`, userID, projectID)
	insert(`INSERT INTO user_oauth_accounts(user_id, provider, subject) VALUES(?, 'x', ?)`, userID, key)
	insert(`INSERT INTO user_api_keys(user_id, project_id, name, key_prefix, key_hash) VALUES(?, ?, 'k', 'k', ?)`, userID, projectID, key)
	insert(`INSERT INTO item_acl_entries(item_id, user_id, capability) VALUES(?, ?, 'view')`, item, userID)
	rule := insert(`INSERT INTO sprint_weekly_rules(project_id, name, goal) VALUES(?, 'r', '')`, projectID)
	insert(`INSERT INTO sprints(project_id, name, goal, start_date, status, weekly_rule_id) VALUES(?, 's', '', '2027-01-04', 'planned', ?)`, projectID, rule)
	insert(`INSERT INTO code_line_records(project_id, product_lines, test_lines, branch, created_by_user_id) VALUES(?, 1, 1, 'main', ?)`, projectID, userID)
	insert(`INSERT INTO coverage_records(project_id, percent, branch, created_by_user_id) VALUES(?, 1, 'main', ?)`, projectID, userID)
	insert(`INSERT INTO perf_records(project_id, label, samples_json, created_by_user_id) VALUES(?, 'l', '[]', ?)`, projectID, userID)
	insert(`INSERT INTO item_ai_messages(item_id, role, body) VALUES(?, 'user', 'b')`, item)
	conversation := insert(`INSERT INTO project_ai_conversations(project_id, user_id, title) VALUES(?, ?, 't')`, projectID, userID)
	message := insert(`INSERT INTO project_ai_messages(project_id, user_id, conversation_id, role, body) VALUES(?, ?, ?, 'assistant', 'b')`, projectID, userID, conversation)
	insert(`INSERT INTO project_ai_proposals(message_id, project_id, user_id, kind, title) VALUES(?, ?, ?, 'item_create', 't')`, message, projectID, userID)
	insert(`INSERT INTO project_ai_chat_images(project_id, user_id, content_type, bytes, message_id) VALUES(?, ?, 'image/png', 'x', ?)`, projectID, userID, message)
	insert(`INSERT INTO item_attachments(item_id, field, object_key, content_type, byte_size, original_name, created_by_user_id) VALUES(?, 'description', ?, 'image/png', 1, 'a.png', ?)`, item, key, userID)
	from := insert(`INSERT INTO roadmap_nodes(project_id, title, description) VALUES(?, 'a', '')`, projectID)
	to := insert(`INSERT INTO roadmap_nodes(project_id, title, description, parent_id) VALUES(?, 'b', '', ?)`, projectID, from)
	insert(`INSERT INTO roadmap_node_edges(project_id, from_node_id, to_node_id) VALUES(?, ?, ?)`, projectID, from, to)
	insert(`INSERT INTO roadmap_node_items(node_id, item_id) VALUES(?, ?)`, from, item)
	template := insert(`INSERT INTO command_templates(name, template) VALUES(?, 't')`, key)
	insert(`INSERT INTO item_command_templates(item_id, template_id) VALUES(?, ?)`, item, template)
	insert(`INSERT INTO item_related_items(item_id, position, kind, url) VALUES(?, 0, 'url', 'https://example.com/')`, item)
	insert(`INSERT INTO project_board_settings(project_id) VALUES(?)`, projectID)
	insert(`INSERT INTO project_invitations(project_id, login_name, user_id, invited_by_user_id, created_at) VALUES(?, 'x', ?, ?, NOW(6))`, projectID, userID, userID)
	insert(`INSERT INTO weekly_reports(user_id, week_start, fields) VALUES(?, '2027-01-04', '{}')`, userID)
	if _, err := r.UpdateItem(t.Context(), item, ItemPatch{PRURLs: &[]string{outsiderPRURL}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ListItemTemplatesEnsuringSeeds(t.Context(), projectID); err != nil {
		t.Fatal(err)
	}
}

func TestPurgeTrialsLeavesNothingBehindMySQL(t *testing.T) {
	s := newTrialServer(t)
	ended, running := mustStartTrial(t, s.h, "192.0.2.1"), mustStartTrial(t, s.h, "192.0.2.2")
	member := apiKeyTestUser(t, s.r, "member", RoleMember)
	if err := createTrialSample(t.Context(), s.r, member, time.Now()); err != nil {
		t.Fatal(err)
	}
	memberProject := scalar[int64](t, s.r.DB, `SELECT id FROM projects WHERE created_by_user_id = ?`, member.ID)
	addEverything(t, s.r, ended.user.ID, ended.project)
	addEverything(t, s.r, running.user.ID, running.project)
	addEverything(t, s.r, member.ID, memberProject)

	gone := ownedBy(t, s.r, ended.user.ID, ended.project)
	missing := maps.Clone(gone.count(t, s.r))
	maps.DeleteFunc(missing, func(_ string, n int) bool { return n > 0 })
	if len(missing) > 0 {
		t.Errorf("the test has no row in %v: it would not notice one left behind", missing)
	}
	kept := map[string]ownedRows{"a trial with time left": ownedBy(t, s.r, running.user.ID, running.project), "a member": ownedBy(t, s.r, member.ID, memberProject)}
	before := map[string]map[string]int{}
	for who, o := range kept {
		before[who] = o.count(t, s.r)
	}
	// Even a trial that somehow got into the project of someone else takes only its own away.
	mustExec(t, s.r.DB, `INSERT INTO project_members(project_id, user_id) VALUES(?, ?)`, memberProject, ended.user.ID)
	mustExec(t, s.r.DB, `UPDATE trial_users SET expires_at = NOW(6) - INTERVAL 1 MINUTE WHERE user_id = ?`, ended.user.ID)

	if w := requestScheduler(s.h, "POST", "/api/trials/purge", ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"purged":1}` {
		t.Fatal(w.Code, w.Body)
	}
	for column, n := range gone.count(t, s.r) {
		if n != 0 {
			t.Errorf("%d rows left in %s", n, column)
		}
	}
	if n := scalar[int](t, s.r.DB, `SELECT (SELECT COUNT(*) FROM users WHERE id = ?) + (SELECT COUNT(*) FROM projects WHERE id = ?)`, ended.user.ID, ended.project); n != 0 {
		t.Error("the account or its project is left")
	}
	for who, o := range kept {
		if now := o.count(t, s.r); !maps.Equal(now, before[who]) {
			t.Errorf("%s lost rows:\nbefore %v\nafter  %v", who, before[who], now)
		}
	}
}

func TestPurgeTrialsGoesOnAfterAFailureMySQL(t *testing.T) {
	s := newTrialServer(t)
	stuck, other := mustStartTrial(t, s.h, "192.0.2.1"), mustStartTrial(t, s.h, "192.0.2.2")
	mustExec(t, s.r.DB, `UPDATE trial_users SET expires_at = NOW(6) - INTERVAL IF(user_id = ?, 2, 1) MINUTE`, stuck.user.ID)
	mustExec(t, s.r.DB, `INSERT INTO security_audit_events(event, outcome, actor_user_id, target_user_id, detail) VALUES('e', 'success', ?, ?, '{}')`, s.admin.ID, stuck.user.ID)
	owned := ownedBy(t, s.r, stuck.user.ID, stuck.project)
	before := owned.count(t, s.r)
	now := time.Now().UTC()
	n, err := s.r.PurgeTrials(t.Context(), &now, 0)
	if n != 1 || err == nil || !strings.Contains(err.Error(), fmt.Sprint("user ", stuck.user.ID)) {
		t.Errorf("purged %d, %v", n, err)
	}
	if after := owned.count(t, s.r); !maps.Equal(after, before) {
		t.Errorf("a failed purge left half: %v, was %v", after, before)
	}
	if left := scalar[int64](t, s.r.DB, `SELECT GROUP_CONCAT(user_id) FROM trial_users`); left != stuck.user.ID {
		t.Errorf("left %d, not %d; the other was %d", left, stuck.user.ID, other.user.ID)
	}
}

func TestPurgeTrialsScopeMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	member := apiKeyTestUser(t, r, "member", RoleMember)
	for i := range 6 {
		if _, err := r.StartTrial(t.Context(), fmt.Sprint(i), AccountQuota{5, 50}, signUpTestNow.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	end := signUpTestNow.Add(28 * time.Hour) // the fifth ends now, the sixth an hour later
	purge := func(endedBy *time.Time, max int, want, left int64) {
		t.Helper()
		if n, err := r.PurgeTrials(t.Context(), endedBy, max); err != nil || n != want {
			t.Errorf("purged %d %v, want %d", n, err, want)
		}
		if n := scalar[int64](t, r.DB, `SELECT COUNT(*) FROM trial_users`); n != left {
			t.Errorf("%d left, want %d", n, left)
		}
	}
	purge(&end, 3, 3, 3)
	// Someone who is no trial, or has time left, is not deleted even when asked for by id.
	last := scalar[int64](t, r.DB, `SELECT MAX(user_id) FROM trial_users`)
	for _, id := range []int64{member.ID, last} {
		if deleted, err := r.purgeTrial(t.Context(), id, &end); deleted || err != nil {
			t.Errorf("user %d: %v %v", id, deleted, err)
		}
	}
	purge(&end, 0, 2, 1)
	purge(nil, 0, 1, 0)
	if _, err := r.GetUserByLoginName(t.Context(), "member"); err != nil {
		t.Error(err)
	}
}
