# リポジトリ層の SQL の組み立てと NULL の変換の共通化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** リポジトリ層の `IN (?,…)` の組み立て、`sql.NullXxx` からポインタへの変換、`perf_records` の行の読み取りの重複を、共通の関数の呼び出しにまとめる（振る舞いは変えない）。

**Architecture:** 先に実 MySQL のテストで今の SQL の文字列と返す値を固定し、置き換え前のコードで通してから置き換える。`IN` は既存の `placeholders` / `int64Args`、NULL は `sql_null.go` に移す `nullInt64Ptr` / `nullStringPtr`、perf は新しい `scanPerfRecord` を使う。

**Tech Stack:** Go、MySQL 8.4（実 MySQL テストは `KANBAN_TEST_DSN`）。

設計書: `docs/superpowers/specs/2026-12-23-card383-repo-sql-helpers-design.md`（置き換える場所・触らない場所の一覧はこちらが正）。

このプランのテストとコード例は、リポジトリの写しで確かめてある（テストは置き換え前と置き換え後の両方で通り、Task 1 の変異 6 件で落ちる）。

## Global Constraints

- 発行する SQL の文字列、引数の順序と型、返す値、エラー、公開している名前は変えない。
- `SELECT` の文字列と `CASE WHEN content_type LIKE 'video/%%' …` の行は変えない（`TestListChatImagesSQLSkipsVideoBytes` がソースを読む）。
- 設計書の「触らない場所」は変更しない。`roadmap_repo.go` には元から `gofmt` の差分（空行の重複）が 1 つある。ファイル全体の整形はしない。
- コミット・push・stash はしない。Task の区切りがコミットの単位になる（Task 1: テストと補助、Task 2: `IN`、Task 3: NULL、Task 4: perf の読み取り）。
- 気をつける知見: L-296、L-7906、L-7890、L-309、L-7600。

## 実行環境

個別の実 MySQL テストは `scrumboard-test-mysql`（127.0.0.1:3308）を使う。`scrumboard-test-mysql-1`〜`4` は直接使わない。コンテナは消さない・止めない。以下のコマンドは `backend/internal/kanban` で実行し、先頭で次を設定する（`cd` と `export` は呼び出しごとに必要）。

```sh
export KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3308)/scrumboard_numbering_test?parseTime=true'
T='TestRepositoryInListsKeepSQLAndRows|TestRepositoryNullColumnsBecomePointers|TestPerfRecordReadsKeepFields'
```

この DB はテストのたびに作り直すので、同じ DB を使う実行を同時に 2 つ走らせない。

---

### Task 1: テストと補助を、置き換える前のコードに足す

**Files:**
- Modify: `backend/internal/kanban/ai_project_chat_image_sql_recorder_test.go`（`recordingConn.ExecContext`）
- Create: `backend/internal/kanban/repo_sql_helpers_integration_test.go`

**Interfaces:**
- Consumes: `recordingMySQLDB(t)`、`mysqlTestDB(t, "")`、`scalar[T]`、`mustExec`、`NewMemoryBlobStorage()`。
- Produces: テスト 3 つ（`TestRepositoryInListsKeepSQLAndRows`、`TestRepositoryNullColumnsBecomePointers`、`TestPerfRecordReadsKeepFields`）と、テスト用の `helperFixture`、`must`、`inTx`、`int64Column`、`sortedKeys`、`ptr`、`ptrs`。

- [ ] **Step 1: `ExecContext` でも SQL を記録する。** テストの接続は `InterpolateParams=true` なので、`Exec` の文は `PrepareContext` を通らず、今は記録に残らない。

```go
func (c *recordingConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	c.rec.add(q) // with InterpolateParams an Exec never reaches PrepareContext
	if p, ok := c.inner.(driver.ExecerContext); ok {
		return p.ExecContext(ctx, q, args)
	}
	return nil, driver.ErrSkip
}
```

- [ ] **Step 2: テストを書く。** `backend/internal/kanban/repo_sql_helpers_integration_test.go` を次の内容で作る。

```go
package kanban

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests pin the SQL text and the values of the repository reads that build IN (...) lists or
// turn NULL columns into pointers, so that moving them to shared helpers cannot change them.

const (
	helperPRURL1 = "https://github.com/o/r/pull/1"
	helperPRURL2 = "https://github.com/o/r/pull/2"
	helperPRURL3 = "https://github.com/o/r/pull/3"
)

// helperFixture is the shared data: three items of project 1 in one column, created by the seeded
// admin (a), by a second user (b) and by nobody (n).
type helperFixture struct {
	db      *sql.DB
	rec     *sqlRecorder
	r       MySQLRepository
	u1, u2  int64
	a, b, n Item
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func newHelperFixture(t *testing.T, columnID int64) helperFixture {
	t.Helper()
	db, rec := recordingMySQLDB(t)
	f := helperFixture{db: db, rec: rec, r: MySQLRepository{DB: db}}
	f.u1 = scalar[int64](t, db, `SELECT id FROM users WHERE login_name='admin'`)
	f.u2 = must(f.r.CreateUser(t.Context(), UserCreateInput{LoginName: "second", DisplayName: "second", Password: "test-password"}))(t).ID
	item := func(title string, creator *int64) Item {
		return must(f.r.CreateItem(t.Context(), ItemInput{ColumnID: columnID, Title: title, CreatedByUserID: creator}))(t)
	}
	f.a, f.b, f.n = item("a", &f.u1), item("b", &f.u2), item("n", nil)
	return f
}

func inTx[T any](t *testing.T, db *sql.DB, fn func(*sql.Tx) (T, error)) (T, error) {
	t.Helper()
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	return fn(tx)
}

func int64Column(ctx context.Context, tx *sql.Tx, query string) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func sortedKeys[V any](m map[int64]V) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestRepositoryInListsKeepSQLAndRows(t *testing.T) {
	f := newHelperFixture(t, 1)
	ctx := t.Context()
	r, db := f.r, f.db
	a, b, n := f.a, f.b, f.n

	// Roadmap: one verified node per item.
	node := func(itemID int64, title string) int64 {
		id := must(r.CreateRoadmapNode(ctx, 1, RoadmapNodeInput{Title: title}))(t).ID
		mustExec(t, db, `INSERT INTO roadmap_node_items(node_id, item_id) VALUES(?,?)`, id, itemID)
		mustExec(t, db, `UPDATE roadmap_nodes SET verified_at=UTC_TIMESTAMP() WHERE id=?`, id)
		return id
	}
	na, nb, nn := node(a.ID, "na"), node(b.ID, "nb"), node(n.ID, "nn")

	// Labels, related items, PR links, history evidence, ACL.
	l1 := must(r.CreateLabel(ctx, LabelInput{Name: "l1", Color: "#000000"}))(t).ID
	l2 := must(r.CreateLabel(ctx, LabelInput{Name: "l2", Color: "#000000"}))(t).ID
	for i, pair := range [][2]int64{{a.ID, l1}, {b.ID, l2}, {n.ID, l1}} {
		mustExec(t, db, `INSERT INTO item_labels(item_id, label_id) VALUES(?,?)`, pair[0], pair[1])
		url := []string{"https://example.com/a", "https://example.com/b", "https://example.com/n"}[i]
		mustExec(t, db, `INSERT INTO item_related_items(item_id,position,kind,url,label) VALUES(?,0,'url',?,'')`, pair[0], url)
	}
	mustExec(t, db, `INSERT INTO item_pr_links(item_id,position,pr_url) VALUES(?,0,?),(?,0,?),(?,0,?)`,
		a.ID, helperPRURL1, b.ID, helperPRURL2, n.ID, "https://github.com/o/r/pull/9")
	mustExec(t, db, `INSERT INTO item_history(item_id,kind,occurred_at,changes,note,evidence_url) VALUES(?,'change',UTC_TIMESTAMP(6),JSON_ARRAY(),'',?)`,
		b.ID, helperPRURL3)
	for _, it := range []Item{a, b, n} {
		must(r.ReplaceItemACL(ctx, it.ID, ViewAccessRestricted, EditAccessRestricted, []int64{f.u2}, nil))(t)
	}

	// Images: project, user, image and message ids all differ, so swapped arguments change the result.
	p := must(r.CreateProject(ctx, "second"))(t).ID
	u := must(r.CreateUser(ctx, UserCreateInput{LoginName: "third", DisplayName: "third", Password: "test-password"}))(t).ID
	mustExec(t, db, `ALTER TABLE project_ai_chat_images AUTO_INCREMENT=101`)
	mustExec(t, db, `ALTER TABLE project_ai_messages AUTO_INCREMENT=201`)
	image := func(kind string) int64 {
		return must(r.CreateProjectAIChatImage(ctx, p, u, kind, []byte("x")))(t).ID
	}
	turn := func(ids ...int64) {
		must(r.AppendProjectAITurn(ctx, p, u, nil, ProjectAITurn{Title: "t", UserBody: "q", AssistantBody: "a", ImageIDs: ids}))(t)
	}
	img1, img2, img3 := image("image/png"), image("image/jpeg"), image("image/gif")
	turn(img1)
	turn(img2)
	turn(img3)
	pending1, pending2 := image("image/png"), image("image/png")
	messageOf := func(img int64) int64 {
		return scalar[int64](t, db, `SELECT message_id FROM project_ai_chat_images WHERE id=?`, img)
	}
	m1, m2 := messageOf(img1), messageOf(img2)
	assistant := scalar[int64](t, db, `SELECT MIN(id) FROM project_ai_messages WHERE role='assistant'`)

	// ListItemACLByIDs: 201 ids, so the chunks are 200 and 1; a is in the first chunk and b in the second.
	manyIDs := []int64{a.ID}
	for i := range 199 {
		manyIDs = append(manyIDs, int64(100000+i))
	}
	manyIDs = append(manyIDs, b.ID)
	qs200 := strings.Repeat("?,", 199) + "?"

	for _, tc := range []struct {
		name string
		sql  []string
		run  func() (any, error)
		want any
	}{
		{"clearRoadmapVerified", []string{"SELECT DISTINCT node_id FROM roadmap_node_items WHERE item_id IN (?,?)"}, func() (any, error) {
			return inTx(t, db, func(tx *sql.Tx) ([]int64, error) {
				if err := clearRoadmapVerifiedForItemIDsTx(ctx, tx, []int64{a.ID, b.ID}); err != nil {
					return nil, err
				}
				return int64Column(ctx, tx, "SELECT id FROM roadmap_nodes WHERE verified_at IS NOT NULL ORDER BY id")
			})
		}, []int64{nn}},
		{"deleteRoadmapLinks", []string{"DELETE FROM roadmap_node_items WHERE item_id IN (?,?)"}, func() (any, error) {
			return inTx(t, db, func(tx *sql.Tx) ([]int64, error) {
				if err := deleteRoadmapLinksForItemIDsTx(ctx, tx, []int64{a.ID, b.ID}); err != nil {
					return nil, err
				}
				return int64Column(ctx, tx, "SELECT node_id FROM roadmap_node_items ORDER BY node_id")
			})
		}, []int64{nn}},
		{"roadmapItemLinks", []string{"WHERE rni.node_id IN (?,?)\n"}, func() (any, error) {
			links, err := r.ListRoadmapItemLinksForNodes(ctx, []int64{na, nb})
			return sortedKeys(links), err
		}, []int64{na, nb}},
		{"assertImagesPending", []string{"message_id IS NULL AND id IN (?,?)"}, func() (any, error) {
			return nil, r.AssertProjectAIChatImagesPending(ctx, p, u, []int64{pending1, pending2})
		}, nil},
		{"imagesByMessage", []string{"user_id=? AND message_id IN (?,?) ORDER BY id"}, func() (any, error) {
			got, err := r.ListProjectAIChatImagesByMessageIDs(ctx, p, u, []int64{m1, m2})
			kinds := map[int64]string{}
			for id, list := range got {
				for _, img := range list {
					kinds[id] += img.MediaType
				}
			}
			return kinds, err
		}, map[int64]string{m1: "image/png", m2: "image/jpeg"}},
		{"attachImages", []string{"SELECT id, message_id, content_type FROM project_ai_chat_images\nWHERE project_id=? AND user_id=? AND message_id IN (?,?) ORDER BY id"}, func() (any, error) {
			messages := []ProjectAIMessage{{ID: m1, Role: AIRoleUser}, {ID: assistant, Role: AIRoleAssistant}, {ID: m2, Role: AIRoleUser}}
			err := r.attachProjectAIChatImages(ctx, p, u, messages)
			var ids []int64
			for _, m := range messages {
				for _, img := range m.Images {
					ids = append(ids, img.ID)
				}
			}
			return ids, err
		}, []int64{img1, img2}},
		{"attachLabels", []string{"WHERE il.item_id IN (?,?) ORDER BY"}, func() (any, error) {
			items := []Item{{ID: a.ID}, {ID: b.ID}}
			err := attachLabels(ctx, db, items)
			var ids []int64
			for _, it := range items {
				for _, l := range it.Labels {
					ids = append(ids, l.ID)
				}
			}
			return ids, err
		}, []int64{l1, l2}},
		{"verifyLabels", []string{"SELECT id FROM labels WHERE id IN (?,?) FOR SHARE"}, func() (any, error) {
			return inTx(t, db, func(tx *sql.Tx) (bool, error) {
				if err := verifyLabelsExistForShareTx(ctx, tx, []int64{l1, l2}); err != nil {
					return false, err
				}
				return errors.Is(verifyLabelsExistForShareTx(ctx, tx, []int64{l1, 9999}), ErrUnknownLabel), nil
			})
		}, true},
		{"prURLLinkedItemIDs", []string{"l.pr_url IN (?,?,?)\n", "h.evidence_url IN (?,?,?)\n"}, func() (any, error) {
			return r.prURLLinkedItemIDs(ctx, []string{helperPRURL1, helperPRURL2, helperPRURL3})
		}, map[string][]int64{helperPRURL1: {a.ID}, helperPRURL2: {b.ID}, helperPRURL3: {b.ID}}},
		{"aclEntries", []string{"FROM item_acl_entries WHERE item_id IN (?,?)"}, func() (any, error) {
			got, err := r.ListACLEntriesForItems(ctx, []int64{a.ID, b.ID})
			return sortedKeys(got), err
		}, []int64{a.ID, b.ID}},
		{"itemACLByIDs", []string{"AND id IN (" + qs200 + ")", "AND id IN (?)"}, func() (any, error) {
			got, err := r.ListItemACLByIDs(ctx, manyIDs)
			return sortedKeys(got), err
		}, []int64{a.ID, b.ID}},
		{"attachRelatedItems", []string{"WHERE r.item_id IN (?,?) ORDER BY"}, func() (any, error) {
			items := []Item{{ID: a.ID}, {ID: b.ID}}
			err := attachRelatedItems(ctx, db, items)
			var urls []string
			for _, it := range items {
				for _, rel := range it.RelatedItems {
					urls = append(urls, rel.URL)
				}
			}
			return urls, err
		}, []string{"https://example.com/a", "https://example.com/b"}},
		{"attachPRURLs", []string{"FROM item_pr_links WHERE item_id IN (?,?) ORDER BY"}, func() (any, error) {
			items := []Item{{ID: a.ID}, {ID: b.ID}}
			err := attachPRURLs(ctx, db, items)
			return [][]string{items[0].PRURLs, items[1].PRURLs}, err
		}, [][]string{{helperPRURL1}, {helperPRURL2}}},
		{"lockCardsInColumns", []string{"column_id IN (?,?) ORDER BY id FOR UPDATE"}, func() (any, error) {
			return inTx(t, db, func(tx *sql.Tx) ([]int64, error) {
				cards, err := lockCardsInColumns(ctx, tx, []int64{2, 1}, 1, nil)
				var ids []int64
				for _, c := range cards {
					ids = append(ids, c.ID)
				}
				return ids, err
			})
		}, []int64{1, a.ID, b.ID, n.ID}},
		// Last: it rewrites the command templates of every item.
		{"applyCommandTemplates", []string{"DELETE FROM item_command_templates WHERE item_id IN (?,?,?,?)", "FROM items WHERE id IN (?,?,?,?)"}, func() (any, error) {
			id := must(r.CreateCommandTemplate(ctx, CommandTemplateInput{Name: "c", Template: "c"}))(t).ID
			f.rec.Reset()
			if err := r.ApplyCommandTemplatesToAllItems(ctx, []int64{id}); err != nil {
				return nil, err
			}
			return scalar[int](t, db, `SELECT COUNT(DISTINCT item_id) FROM item_command_templates WHERE template_id=?`, id), nil
		}, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.rec.Reset()
			got, err := tc.run()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
			sqls := f.rec.Snapshot()
			for _, part := range tc.sql {
				if !slices.ContainsFunc(sqls, func(q string) bool { return strings.Contains(q, part) }) {
					t.Errorf("no statement contains %q: %q", part, sqls)
				}
			}
		})
	}
}

// ptr renders a nullable column: "nil" or the value.
func ptr(v *int64) any {
	if v == nil {
		return "nil"
	}
	return *v
}

func ptrs(v ...*int64) []any {
	out := make([]any, len(v))
	for i, p := range v {
		out[i] = ptr(p)
	}
	return out
}

func TestRepositoryNullColumnsBecomePointers(t *testing.T) {
	// Column 3 is Done, so the items also appear in the weekly suggestions.
	f := newHelperFixture(t, 3)
	ctx := t.Context()
	r, db := f.r, f.db
	a, b, n := f.a, f.b, f.n
	created := []any{f.u1, f.u2, "nil"}
	ids := []int64{a.ID, b.ID, n.ID}
	byID := func(m map[int64]*int64) []any { return ptrs(m[a.ID], m[b.ID], m[n.ID]) }
	creators := func(items []Item) []any {
		m := map[int64]*int64{}
		for _, it := range items {
			m[it.ID] = it.CreatedByUserID
		}
		return byID(m)
	}
	check := func(name string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}

	// scanCard
	var cards []Item
	for _, id := range ids {
		cards = append(cards, must(loadCard(ctx, db, "SELECT "+cardFields+numberedCards+" WHERE c.id=?", id))(t))
	}
	check("scanCard", creators(cards), created)

	// ACL reads
	var byNumber []Item
	var keys []RelatedPeerKey
	for _, it := range []Item{a, b, n} {
		byNumber = append(byNumber, must(r.GetItemACLByNumber(ctx, it.Number, 1))(t))
		keys = append(keys, RelatedPeerKey{ProjectID: 1, Number: it.Number})
	}
	// GetItemACLByNumber does not select by id order; ids are filled by the scan.
	check("GetItemACLByNumber", creators(byNumber), created)
	acl := must(r.ListItemACLByIDs(ctx, ids))(t)
	check("ListItemACLByIDs", ptrs(acl[a.ID].CreatedByUserID, acl[b.ID].CreatedByUserID, acl[n.ID].CreatedByUserID), created)
	peers := must(r.ListRelatedPeersForView(ctx, keys))(t)
	check("ListRelatedPeersForView", ptrs(peers[keys[0]].CreatedByUserID, peers[keys[1]].CreatedByUserID, peers[keys[2]].CreatedByUserID), created)
	check("BacklogOrder", creators(must(r.BacklogOrder(ctx))(t)), created)

	// Weekly suggestions do not return the creator: each user sees only the item they created.
	now := time.Now().UTC()
	week := time.Date(now.Year(), now.Month(), now.Day()-int(now.Weekday()), 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		user int64
		want int64
	}{{f.u1, a.Number}, {f.u2, b.Number}} {
		got := must(r.ListWeeklyReportSuggestions(ctx, User{ID: c.user}, week))(t)
		var numbers []int64
		for _, s := range got {
			numbers = append(numbers, s.Number)
		}
		check("ListWeeklyReportSuggestions", numbers, []int64{c.want})
	}

	// Sprint members
	sprint := must(r.CreateSprint(ctx, SprintCreateInput{Name: "s", StartDate: "2026-01-01", EndDate: "2026-01-14", ProjectID: 1}))(t)
	must(r.ReplaceSprintItems(ctx, sprint.ID, ids, nil))(t)
	sprintCreators := func(items []SprintItem) []any {
		m := map[int64]*int64{}
		for _, it := range items {
			m[it.ID] = it.CreatedByUserID
		}
		return byID(m)
	}
	check("scanSprintItem", sprintCreators(must(loadSprintItems(ctx, db, sprint.ID))(t)), created)
	stubs := must(loadSprintItemACLStubsBySprint(ctx, db, []int64{sprint.ID}))(t)
	check("loadSprintItemACLStubsBySprint", sprintCreators(stubs[sprint.ID]), created)

	// Comments and attachments
	c1 := must(r.CreateComment(ctx, a.ID, "x", "one", f.u1))(t)
	c2 := must(r.CreateComment(ctx, a.ID, "x", "two", f.u2))(t)
	mustExec(t, db, `INSERT INTO item_comments(item_id, author, body) VALUES (?, 'x', 'three')`, a.ID)
	var comments []*int64
	for _, c := range must(r.ListComments(ctx, a.ID))(t) {
		comments = append(comments, c.CreatedByUserID)
	}
	check("scanComment", ptrs(comments...), created)

	blobs := NewMemoryBlobStorage()
	var attached []*int64
	var got []*int64
	for _, commentID := range []*int64{&c1.ID, &c2.ID, nil} {
		at := must(r.CreateAttachment(ctx, blobs, a.ID, "comment", commentID, "f.png", "image/png", 8, strings.NewReader("\x89PNG\r\n\x1a\n"), nil))(t)
		attached = append(attached, at.CommentID)
		got = append(got, must(r.GetAttachment(ctx, a.ID, at.ID))(t).CommentID)
	}
	wantComments := []any{c1.ID, c2.ID, "nil"}
	check("getAttachment (create)", ptrs(attached...), wantComments)
	check("getAttachment", ptrs(got...), wantComments)
	var listed []*int64
	for _, at := range must(r.ListAttachments(ctx, a.ID))(t) {
		listed = append(listed, at.CommentID)
	}
	check("ListAttachments", ptrs(listed...), wantComments)

	// Roadmap parents
	var nodes []int64
	for _, title := range []string{"p1", "p2", "c1", "c2"} {
		nodes = append(nodes, must(r.CreateRoadmapNode(ctx, 1, RoadmapNodeInput{Title: title}))(t).ID)
	}
	for i := range 2 {
		must(r.UpdateRoadmapNode(ctx, 1, nodes[2+i], RoadmapNodePatch{ParentID: &nodes[i]}))(t)
	}
	var parents []*int64
	for _, node := range must(r.ListRoadmapNodes(ctx, 1))(t) {
		parents = append(parents, node.ParentID)
	}
	check("scanRoadmapNodeRecord", ptrs(parents...), []any{"nil", "nil", nodes[0], nodes[1]})

	// AI chat images
	image := func() int64 {
		return must(r.CreateProjectAIChatImage(ctx, 1, f.u1, "image/png", []byte("x")))(t).ID
	}
	images := []int64{image(), image(), image()}
	for _, img := range images[:2] {
		must(r.AppendProjectAITurn(ctx, 1, f.u1, nil, ProjectAITurn{Title: "t", UserBody: "q", AssistantBody: "a", ImageIDs: []int64{img}}))(t)
	}
	wantMessages := []any{
		scalar[int64](t, db, `SELECT message_id FROM project_ai_chat_images WHERE id=?`, images[0]),
		scalar[int64](t, db, `SELECT message_id FROM project_ai_chat_images WHERE id=?`, images[1]),
		"nil",
	}
	var full, meta []*int64
	for _, img := range images {
		one, _, err := r.GetProjectAIChatImage(ctx, 1, f.u1, img)
		if err != nil {
			t.Fatal(err)
		}
		full = append(full, one.MessageID)
		meta = append(meta, must(r.GetProjectAIChatImageMeta(ctx, 1, f.u1, img))(t).MessageID)
	}
	check("GetProjectAIChatImage", ptrs(full...), wantMessages)
	check("GetProjectAIChatImageMeta", ptrs(meta...), wantMessages)

	// AI usage limit: NULL, then a value.
	if err := r.SetAICreditLimit(ctx, nil); err != nil {
		t.Fatal(err)
	}
	check("GetAIUsage NULL", ptr(must(r.GetAIUsage(ctx))(t).LimitTokens), "nil")
	limit := int64(42)
	if err := r.SetAICreditLimit(ctx, &limit); err != nil {
		t.Fatal(err)
	}
	check("GetAIUsage", ptr(must(r.GetAIUsage(ctx))(t).LimitTokens), int64(42))

	// Trash (last: it deletes the items).
	for _, id := range ids {
		if err := r.DeleteItem(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	trashed := map[int64]*int64{}
	for _, e := range must(r.ListTrash(ctx, 1))(t) {
		trashed[e.ID] = e.ACL.CreatedByUserID
	}
	check("scanTrashEntries", byID(trashed), created)
}

func TestPerfRecordReadsKeepFields(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := t.Context()
	u := scalar[int64](t, db, `SELECT id FROM users WHERE login_name='admin'`)
	note1, source1, note2, source2 := "note1", "source1", "note2", "source2"
	samples := []PerfSample{{Path: "/a", MedianMs: 10}, {Path: "/b", MedianMs: 30}}
	var created []PerfRecord
	for _, in := range []PreparedPerfInput{
		{Label: "one", Note: &note1, Source: &source1, Samples: samples},
		{Label: "two", Note: &note2, Source: &source2, Samples: samples[:1]},
		{Label: "none", Samples: samples},
	} {
		created = append(created, must(r.CreatePerfRecord(ctx, 1, u, in))(t))
	}

	for _, want := range created {
		got := must(r.GetPerfRecord(ctx, 1, want.ID))(t)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("get %s: got %+v, want %+v", want.Label, got, want)
		}
	}
	list := must(r.ListPerfRecords(ctx, 1))(t)
	want := slices.Clone(created)
	slices.Reverse(want)
	for i := range want {
		want[i].Samples = []PerfSample{}
	}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("list: got %+v, want %+v", list, want)
	}
	for name, key := range map[string][2]int64{"missing id": {1, 9999}, "other project": {2, created[0].ID}} {
		if _, err := r.GetPerfRecord(ctx, key[0], key[1]); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}

	mustExec(t, db, `UPDATE perf_records SET samples_json='{}' WHERE id=?`, created[0].ID)
	got, err := r.GetPerfRecord(ctx, 1, created[0].ID)
	if err == nil || errors.Is(err, ErrNotFound) || !reflect.DeepEqual(got, PerfRecord{}) {
		t.Errorf("get broken samples: %+v, %v", got, err)
	}
	broken, err := r.ListPerfRecords(ctx, 1)
	if err == nil || errors.Is(err, ErrNotFound) || broken != nil {
		t.Errorf("list broken samples: %v, %v", broken, err)
	}
}
```

- [ ] **Step 3: 置き換える前のコードで通す。**

```sh
go test -count=1 -run "$T|TestProjectAIChatImage304|TestBuildIntCaseColumnUpdateSQL" .
```

期待: `ok  	scrumboard/internal/kanban`。`KANBAN_TEST_DSN` が無いと skip で `ok` になるので、`-v` を足して 3 つが `--- PASS`（`SKIP` でない）ことも確かめる。`buildIntCaseColumnUpdateSQL` の引数の順は、既存の `TestBuildIntCaseColumnUpdateSQL` が固定している。

- [ ] **Step 4: テストが取り違えを検出することを確かめる。** 写しを作り、1 件ずつ壊して実行する。写しはスクラッチパッドに置き、元のファイルは変えない。同じ DB を使うので順に実行する（全部で 1 分以内）。置き換える前のコードでは、区切りは `strings.Join` の側、NULL の変換は `if` の側を壊す。

| # | ファイル | 壊し方（置き換える前） | 落ちる場所 |
| --- | --- | --- | --- |
| 1 | `label_repo.go` | `attachLabels` の `strings.Join(holders, ",")` の区切りを `", "` | `attachLabels` |
| 2 | `ai_project_chat_image_repo.go` | `AssertProjectAIChatImagesPending` の `args = append(args, projectID, userID)` を `userID, projectID` | `assertImagesPending` |
| 3 | `comment.go` | `c.CreatedByUserID = &v` を `_ = v` | `scanComment` |
| 4 | `item_acl_store.go` | `ListItemACLByIDs` の `make([]any, len(chunk))` 以下を `ids` 全体を詰める形（`args := int64Args(ids)` にし、ループは `for i := range chunk { placeholders[i] = "?" }` にする。`id` を残すと未使用でコンパイルできない） | `itemACLByIDs` |
| 5 | `ai_project_chat_image_repo.go` | `attachProjectAIChatImages` の `make([]string, len(ids))` を `len(messages)` にし、空の要素に `?` を詰める | `attachImages` |
| 6 | `perf_repo.go` | `GetPerfRecord` の `dbError(err)` を `err` | `TestPerfRecordReadsKeepFields` の `missing id` |

```sh
S=<スクラッチパッド>/c383-mut; rm -rf $S; mkdir -p $S; cp -R /Users/mash/Desktop/scrum-board/backend /Users/mash/Desktop/scrum-board/database $S/
# 1 件ごとに、$S の 1 ファイルを書き換えて実行し、元のファイルから戻して差分が無いことを確かめる。
(cd $S/backend/internal/kanban && go test -count=1 -run "$T" .)
cp /Users/mash/Desktop/scrum-board/backend/internal/kanban/<壊したファイル> $S/backend/internal/kanban/
diff -r /Users/mash/Desktop/scrum-board/backend $S/backend   # 何も出ないことを確かめて次へ
```

期待: 6 件ともビルドは通り、表の「落ちる場所」のサブテスト名（6 は `missing id`）が失敗の出力に出る。ビルドの失敗（`build failed`）は検出と数えない。

---

### Task 2: `IN (?,…)` と引数の組み立てを置き換える

**Files:**
- Modify: `roadmap_repo.go`、`ai_project_chat_image_repo.go`、`label_repo.go`、`pr_title_access.go`、`item_acl_store.go`、`related_item_read.go`、`pr_link.go`、`card_command_template_repo.go`、`card_order.go`、`case_update_sql.go`（すべて `backend/internal/kanban/`）

**Interfaces:**
- Consumes: 既存の `placeholders(n int) string`、`int64Args(ids []int64) []any`（`case_update_sql.go`）。
- Produces: なし。

手書きのローカル変数 `placeholders` は関数を隠すので、必ず削除する。

- [ ] **Step 1: 引数が id だけの 6 か所。** ループ（`make` 2 行と `for`）を削除し、呼び出しに直接書く。

| 関数 | `?` | 引数 |
| --- | --- | --- |
| `clearRoadmapVerifiedForItemIDsTx` | `placeholders(len(itemIDs))` | `int64Args(itemIDs)...` |
| `deleteRoadmapLinksForItemIDsTx` | `placeholders(len(itemIDs))` | `int64Args(itemIDs)...` |
| `readRoadmapItemLinkChunk` | `placeholders(len(nodeIDs))` | `int64Args(nodeIDs)...` |
| `verifyLabelsExistForShareTx` | `placeholders(len(ids))` | `int64Args(ids)...` |
| `ListACLEntriesForItems` | `placeholders(len(itemIDs))` | `int64Args(itemIDs)...` |
| `ListItemACLByIDs` | `placeholders(len(chunk))` | `int64Args(chunk)...` |

例（`clearRoadmapVerifiedForItemIDsTx`）。

```go
	query := fmt.Sprintf(`SELECT DISTINCT node_id FROM roadmap_node_items WHERE item_id IN (%s)`, placeholders(len(itemIDs)))
	rows, err := tx.QueryContext(ctx, query, int64Args(itemIDs)...)
```

- [ ] **Step 2: `ai_project_chat_image_repo.go` の 3 か所。** `make` 2 行・`append`・`for` を次の 1 行にし、`strings.Join(placeholders, ",")` を `placeholders(len(...))` にする。`AssertProjectAIChatImagesPending` と `attachProjectAIChatImages` は `ids`、`ListProjectAIChatImagesByMessageIDs` は `messageIDs`。

```go
	args := append([]any{projectID, userID}, int64Args(ids)...)
	q := fmt.Sprintf(`SELECT COUNT(*) FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IS NULL AND id IN (%s)`, placeholders(len(ids)))
```

`attachProjectAIChatImages` の `ids` を作るループ（user のメッセージだけを集める）は残す。

- [ ] **Step 3: ループを残す 4 か所。**
  - `attachLabels`: `holders` の宣言と `holders[i] = "?"` を消し、`placeholders(len(items))`。
  - `attachRelatedItems`、`attachPRURLs`: `placeholders` の宣言と、`if i > 0 { … ',' }`・`'?'` の追記を消し、`string(placeholders)` を `placeholders(len(cards))`。
  - `prURLLinkedItemIDs`: `placeholders` の宣言と `placeholders[i] = "?"` を消し、`inList := placeholders(len(urls))`。

- [ ] **Step 4: 引数だけの 3 か所。**

```go
// card_command_template_repo.go ApplyCommandTemplatesToAllItems
	args := int64Args(cardIDs)

// card_order.go lockCardsInColumns
	args := append([]any{projectID}, int64Args(columnIDs)...)

// case_update_sql.go buildIntCaseColumnUpdateSQL（最後のループを置き換える）
	args = append(args, int64Args(ids)...)
```

- [ ] **Step 5: 不要になったものを消す。** `roadmap_repo.go` の `joinPlaceholders`。`strings` の import は `roadmap_repo.go`、`ai_project_chat_image_repo.go`、`label_repo.go` から消す（`item_acl_store.go` と `pr_title_access.go` は残る）。

- [ ] **Step 6: 確認。**

```sh
go build ./ && go vet . && go test -count=1 -run "$T|TestProjectAIChatImage304|TestBuildIntCaseColumnUpdateSQL|TestListChatImagesSQLSkipsVideoBytes" .
grep -nE 'strings\.Join\((placeholders|holders)|joinPlaceholders' $(ls *.go | grep -v _test.go)
```

期待: テストは `ok`。`grep` は `item_acl_store.go` の `ListRelatedPeersForView`（`(n.project_id, n.item_number) IN`）の 1 行だけ。

---

### Task 3: NULL の変換をヘルパーに置き換える

**Files:**
- Create: `backend/internal/kanban/sql_null.go`
- Modify: `ai_project_proposal_repo.go`、`ai_chat.go`、`comment.go`、`attachment.go`、`weekly_report_repo.go`、`sprint.go`、`item_acl_store.go`、`backlog.go`、`trash.go`、`repository.go`、`roadmap_repo.go`、`ai_project_chat_image_repo.go`

**Interfaces:**
- Produces: `sql_null.go` の `nullInt64Ptr` / `nullStringPtr` / `nullBoolPtr`（シグネチャと中身は移す前と同じ）。Task 4 が `nullStringPtr` を使う。

- [ ] **Step 1: 3 つのヘルパーを移す。** `ai_project_proposal_repo.go` から削除し、次のファイルを作る（移す元の `database/sql` の import は他で使うので残る）。

```go
package kanban

import "database/sql"

func nullInt64Ptr(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func nullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func nullBoolPtr(v sql.NullBool) *bool {
	if !v.Valid {
		return nil
	}
	b := v.Bool
	return &b
}
```

- [ ] **Step 2: `if x.Valid { … }`（4 行）を代入の 1 行にする。** 変数の宣言と Scan は変えない。

| ファイル | 関数 | 置き換え後の行 |
| --- | --- | --- |
| `ai_chat.go` | `GetAIUsage` | `u.LimitTokens = nullInt64Ptr(lim)` |
| `comment.go` | `scanComment` | `c.CreatedByUserID = nullInt64Ptr(createdBy)` |
| `attachment.go` | `getAttachment` | `a.CommentID = nullInt64Ptr(commentID)` |
| `attachment.go` | `ListAttachments` | `a.CommentID = nullInt64Ptr(commentID)` |
| `weekly_report_repo.go` | `ListWeeklyReportSuggestions` | `it.CreatedByUserID = nullInt64Ptr(createdBy)` |
| `sprint.go` | `scanSprintItem` | `it.CreatedByUserID = nullInt64Ptr(createdBy)` |
| `sprint.go` | `loadSprintItemACLStubsBySprint` | `it.CreatedByUserID = nullInt64Ptr(createdBy)` |
| `item_acl_store.go` | `GetItemACLByNumber` | `it.CreatedByUserID = nullInt64Ptr(created)` |
| `item_acl_store.go` | `ListItemACLByIDs` | `it.CreatedByUserID = nullInt64Ptr(created)` |
| `item_acl_store.go` | `ListRelatedPeersForView` | `it.CreatedByUserID = nullInt64Ptr(created)` |
| `backlog.go` | `BacklogOrder` | `it.CreatedByUserID = nullInt64Ptr(creator)` |
| `trash.go` | `scanTrashEntries` | `e.ACL.CreatedByUserID = nullInt64Ptr(createdBy)` |
| `repository.go` | `scanCard` | `c.CreatedByUserID = nullInt64Ptr(createdBy)` |
| `roadmap_repo.go` | `scanRoadmapNodeRecord` | `n.ParentID = nullInt64Ptr(parent)` |
| `ai_project_chat_image_repo.go` | `GetProjectAIChatImage` | `img.MessageID = nullInt64Ptr(messageID)` |
| `ai_project_chat_image_repo.go` | `GetProjectAIChatImageMeta` | `meta.MessageID = nullInt64Ptr(messageID)` |

- [ ] **Step 3: 確認。**

```sh
go build ./ && go vet . && go test -count=1 -run "$T|TestProjectAIChatImage|TestMySQLListTrash|TestMySQLSprint" .
grep -nE '\.Valid \{' $(ls *.go | grep -v _test.go)
```

期待: テストは `ok`。`grep` に出るのは次だけ（ほかに、この時点では `perf_repo.go` の 4 行が出る。Task 4 で消える）。
- ヘルパー本体: `sql_null.go`（3 行）。
- ポインタ以外への変換など、設計書で触らないとしたもの: `ai_chat.go`（`inTok` / `outTok`）、`ai_project_chat.go`（同）、`api_key.go`、`archive.go`、`card_position.go`、`project.go`、`recurring.go`、`related_item.go`、`repository.go`（`dueAt` / `doneAt` / `archivedAt`）、`roadmap_repo.go`（`verified`）、`sprint.go`（`end` / `vel`）、`trash.go`（`doneAt`）。

---

### Task 4: `perf_records` の行の読み取りを `scanPerfRecord` にまとめる

**Files:**
- Modify: `backend/internal/kanban/perf_repo.go`

**Interfaces:**
- Consumes: `scanner`（`repository.go`）、`nullStringPtr`（Task 3）。
- Produces: `func scanPerfRecord(s scanner) (PerfRecord, error)`。

- [ ] **Step 1: 関数を足す。** `ListPerfRecords` の直前に置く。

```go
// scanPerfRecord reads one row of the perf record columns, with its samples and their summary.
// Errors are returned unwrapped.
func scanPerfRecord(s scanner) (PerfRecord, error) {
	var rec PerfRecord
	var note, source sql.NullString
	var samplesRaw string
	if err := s.Scan(
		&rec.ID, &rec.ProjectID, &rec.Label, &note, &source, &samplesRaw,
		&rec.CreatedByUserID, &rec.CreatedByName, &rec.CreatedAt,
	); err != nil {
		return PerfRecord{}, err
	}
	rec.Note = nullStringPtr(note)
	rec.Source = nullStringPtr(source)
	samples, err := decodePerfSamplesJSON(samplesRaw)
	if err != nil {
		return PerfRecord{}, err
	}
	rec.Samples = samples
	applyPerfSampleSummary(&rec)
	return rec, nil
}
```

- [ ] **Step 2: 一覧の `for rows.Next()` の中身を置き換える。**

```go
	for rows.Next() {
		rec, err := scanPerfRecord(rows)
		if err != nil {
			return nil, err
		}
		// List omits sample bodies (FE loads via GET by id). Keep [] key.
		rec.Samples = []PerfSample{}
		list = append(list, rec)
	}
```

- [ ] **Step 3: `GetPerfRecord` を置き換える。** `SELECT` の文字列は変えない。

```go
func (r MySQLRepository) GetPerfRecord(ctx context.Context, projectID, id int64) (PerfRecord, error) {
	rec, err := scanPerfRecord(r.DB.QueryRowContext(ctx, `
SELECT pr.id, pr.project_id, pr.label, pr.note, pr.source, pr.samples_json,
       pr.created_by_user_id, COALESCE(u.display_name, ''), pr.created_at
FROM perf_records pr
LEFT JOIN users u ON u.id = pr.created_by_user_id
WHERE pr.id=? AND pr.project_id=?`, id, projectID))
	if err != nil {
		return PerfRecord{}, dbError(err)
	}
	return rec, nil
}
```

- [ ] **Step 4: 確認。**

```sh
go build ./ && go vet . && go test -count=1 -run "$T|TestPerfRecords" .
```

期待: `ok`。

- [ ] **Step 5: 全件。** 最後に 1 回ずつ実行する。2 つは独立しているので同時に実行してよい（`mysql` の側はバックグラウンドで約 3 分）。

```sh
env -u KANBAN_TEST_DSN /private/tmp/claude-501/s/584194714422/scratchpad/gotest.sh
/private/tmp/claude-501/s/584194714422/scratchpad/gotest.sh mysql
```

この 2 つは上の「実行環境」の `export` の対象外で、`KANBAN_TEST_DSN` を引き継がせない（4 組が同じ DB を同時に作り直してしまう）。`mysql` なしの側では実 MySQL のテストは skip になる。

期待: どちらも `listed` と `ran` が同じ数で `fail=0`。`mysql` の側は、元から失敗する `TestReplaceAndAppendProjectAITurnRollsBackOnInsertFailureMySQL`（Error 1419）だけは失敗してよい。「単独で再実行」で成功したテストは問題ない。

## 実装で変えた点

Task 1 のコード例は書いた時点の案で、実装した `repo_sql_helpers_integration_test.go` が正。SRP の確認を受けて次を変えた（確かめる内容は同じ）。

- `TestRepositoryInListsKeepSQLAndRows` の表の `run` は `func(t *testing.T) (any, error)` にし、サブテストの `t` を渡す。失敗しても後のケースが実行される。
- `TestRepositoryNullColumnsBecomePointers` は、同じ準備のまま機能の区切りごとに `t.Run` に分けた（9 個。ゴミ箱は最後）。`check` は `t` を引数に取る。
- 補助の名前を `ptr` → `derefOrNil`、`ptrs` → `derefAll`、`inTx` → `inRolledBackTx` に変えた。

- ローカルレビューで、`project.go` の `GetProjectDrawMyMapEmbedURL` に `nullStringPtr` と同じ手書きが残っていると分かったので置き換え、値ありと NULL のテスト（`project embed URL`）を足した。

ほかの本体のコードは、プランのコード例のとおり。
