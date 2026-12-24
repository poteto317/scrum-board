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

// inRolledBackTx runs fn in a transaction that is always rolled back, so the fixture stays as it was.
func inRolledBackTx[T any](t *testing.T, db *sql.DB, fn func(*sql.Tx) (T, error)) (T, error) {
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
	l1 := must(r.CreateLabel(ctx, 1, LabelInput{Name: "l1", Color: "#000000"}))(t).ID
	l2 := must(r.CreateLabel(ctx, 1, LabelInput{Name: "l2", Color: "#000000"}))(t).ID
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
		run  func(t *testing.T) (any, error)
		want any
	}{
		{"clearRoadmapVerified", []string{"SELECT DISTINCT node_id FROM roadmap_node_items WHERE item_id IN (?,?)"}, func(t *testing.T) (any, error) {
			return inRolledBackTx(t, db, func(tx *sql.Tx) ([]int64, error) {
				if err := clearRoadmapVerifiedForItemIDsTx(ctx, tx, []int64{a.ID, b.ID}); err != nil {
					return nil, err
				}
				return int64Column(ctx, tx, "SELECT id FROM roadmap_nodes WHERE verified_at IS NOT NULL ORDER BY id")
			})
		}, []int64{nn}},
		{"deleteRoadmapLinks", []string{"DELETE FROM roadmap_node_items WHERE item_id IN (?,?)"}, func(t *testing.T) (any, error) {
			return inRolledBackTx(t, db, func(tx *sql.Tx) ([]int64, error) {
				if err := deleteRoadmapLinksForItemIDsTx(ctx, tx, []int64{a.ID, b.ID}); err != nil {
					return nil, err
				}
				return int64Column(ctx, tx, "SELECT node_id FROM roadmap_node_items ORDER BY node_id")
			})
		}, []int64{nn}},
		{"roadmapItemLinks", []string{"WHERE rni.node_id IN (?,?)\n"}, func(t *testing.T) (any, error) {
			links, err := r.ListRoadmapItemLinksForNodes(ctx, []int64{na, nb})
			return sortedKeys(links), err
		}, []int64{na, nb}},
		{"assertImagesPending", []string{"message_id IS NULL AND id IN (?,?)"}, func(t *testing.T) (any, error) {
			return nil, r.AssertProjectAIChatImagesPending(ctx, p, u, []int64{pending1, pending2})
		}, nil},
		{"imagesByMessage", []string{"user_id=? AND message_id IN (?,?) ORDER BY id"}, func(t *testing.T) (any, error) {
			got, err := r.ListProjectAIChatImagesByMessageIDs(ctx, p, u, []int64{m1, m2})
			kinds := map[int64]string{}
			for id, list := range got {
				for _, img := range list {
					kinds[id] += img.MediaType
				}
			}
			return kinds, err
		}, map[int64]string{m1: "image/png", m2: "image/jpeg"}},
		{"attachImages", []string{"SELECT id, message_id, content_type FROM project_ai_chat_images\nWHERE project_id=? AND user_id=? AND message_id IN (?,?) ORDER BY id"}, func(t *testing.T) (any, error) {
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
		{"attachLabels", []string{"WHERE il.item_id IN (?,?) ORDER BY"}, func(t *testing.T) (any, error) {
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
		{"verifyLabels", []string{"SELECT id FROM labels WHERE project_id=? AND id IN (?,?) FOR SHARE"}, func(t *testing.T) (any, error) {
			return inRolledBackTx(t, db, func(tx *sql.Tx) (bool, error) {
				if err := verifyLabelsForShareTx(ctx, tx, 1, []int64{l1, l2}); err != nil {
					return false, err
				}
				return errors.Is(verifyLabelsForShareTx(ctx, tx, 1, []int64{l1, 9999}), ErrUnknownLabel) &&
					errors.Is(verifyLabelsForShareTx(ctx, tx, 2, []int64{l1, l2}), ErrUnknownLabel), nil
			})
		}, true},
		{"prURLLinkedItemIDs", []string{"l.pr_url IN (?,?,?)\n", "h.evidence_url IN (?,?,?)\n"}, func(t *testing.T) (any, error) {
			return r.prURLLinkedItemIDs(ctx, []string{helperPRURL1, helperPRURL2, helperPRURL3})
		}, map[string][]int64{helperPRURL1: {a.ID}, helperPRURL2: {b.ID}, helperPRURL3: {b.ID}}},
		{"aclEntries", []string{"FROM item_acl_entries WHERE item_id IN (?,?)"}, func(t *testing.T) (any, error) {
			got, err := r.ListACLEntriesForItems(ctx, []int64{a.ID, b.ID})
			return sortedKeys(got), err
		}, []int64{a.ID, b.ID}},
		{"itemACLByIDs", []string{"AND id IN (" + qs200 + ")", "AND id IN (?)"}, func(t *testing.T) (any, error) {
			got, err := r.ListItemACLByIDs(ctx, manyIDs)
			return sortedKeys(got), err
		}, []int64{a.ID, b.ID}},
		{"attachRelatedItems", []string{"WHERE r.item_id IN (?,?) ORDER BY"}, func(t *testing.T) (any, error) {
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
		{"attachPRURLs", []string{"FROM item_pr_links WHERE item_id IN (?,?) ORDER BY"}, func(t *testing.T) (any, error) {
			items := []Item{{ID: a.ID}, {ID: b.ID}}
			err := attachPRURLs(ctx, db, items)
			return [][]string{items[0].PRURLs, items[1].PRURLs}, err
		}, [][]string{{helperPRURL1}, {helperPRURL2}}},
		{"lockCardsInColumns", []string{"column_id IN (?,?) ORDER BY id FOR UPDATE"}, func(t *testing.T) (any, error) {
			return inRolledBackTx(t, db, func(tx *sql.Tx) ([]int64, error) {
				cards, err := lockCardsInColumns(ctx, tx, []int64{2, 1}, 1, nil)
				var ids []int64
				for _, c := range cards {
					ids = append(ids, c.ID)
				}
				return ids, err
			})
		}, []int64{1, a.ID, b.ID, n.ID}},
		// Last: it rewrites the command templates of every item.
		{"applyCommandTemplates", []string{"DELETE FROM item_command_templates WHERE item_id IN (?,?,?,?)", "FROM items WHERE id IN (?,?,?,?)"}, func(t *testing.T) (any, error) {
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
			got, err := tc.run(t)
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

// derefOrNil renders a nullable column for comparison: "nil" or the value.
func derefOrNil(v *int64) any {
	if v == nil {
		return "nil"
	}
	return *v
}

func derefAll(v ...*int64) []any {
	out := make([]any, len(v))
	for i, p := range v {
		out[i] = derefOrNil(p)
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
	byID := func(m map[int64]*int64) []any { return derefAll(m[a.ID], m[b.ID], m[n.ID]) }
	creators := func(items []Item) []any {
		m := map[int64]*int64{}
		for _, it := range items {
			m[it.ID] = it.CreatedByUserID
		}
		return byID(m)
	}
	check := func(t *testing.T, name string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}

	// scanCard
	t.Run("scanCard", func(t *testing.T) {
		var cards []Item
		for _, id := range ids {
			cards = append(cards, must(loadCard(ctx, db, "SELECT "+cardFields+numberedCards+" WHERE c.id=?", id))(t))
		}
		check(t, "scanCard", creators(cards), created)
	})

	// ACL reads
	t.Run("ACL reads", func(t *testing.T) {
		var byNumber []Item
		var keys []RelatedPeerKey
		for _, it := range []Item{a, b, n} {
			byNumber = append(byNumber, must(r.GetItemACLByNumber(ctx, it.Number, 1))(t))
			keys = append(keys, RelatedPeerKey{ProjectID: 1, Number: it.Number})
		}
		check(t, "GetItemACLByNumber", creators(byNumber), created)
		acl := must(r.ListItemACLByIDs(ctx, ids))(t)
		check(t, "ListItemACLByIDs", derefAll(acl[a.ID].CreatedByUserID, acl[b.ID].CreatedByUserID, acl[n.ID].CreatedByUserID), created)
		peers := must(r.ListRelatedPeersForView(ctx, keys))(t)
		check(t, "ListRelatedPeersForView", derefAll(peers[keys[0]].CreatedByUserID, peers[keys[1]].CreatedByUserID, peers[keys[2]].CreatedByUserID), created)
		check(t, "BacklogOrder", creators(must(r.BacklogOrder(ctx))(t)), created)
	})

	// Weekly suggestions do not return the creator: each user sees only the item they created.
	t.Run("weekly suggestions", func(t *testing.T) {
		now := time.Now().UTC()
		week := time.Date(now.Year(), now.Month(), now.Day()-int(now.Weekday()), 0, 0, 0, 0, time.UTC)
		for _, c := range []struct {
			user int64
			want int64
		}{{f.u1, a.Number}, {f.u2, b.Number}} {
			got := must(r.ListWeeklyReportSuggestions(ctx, User{ID: c.user, memberOf: someProjects([]int64{1})}, week))(t)
			var numbers []int64
			for _, s := range got {
				numbers = append(numbers, s.Number)
			}
			check(t, "ListWeeklyReportSuggestions", numbers, []int64{c.want})
		}
	})

	// Sprint members
	t.Run("sprint members", func(t *testing.T) {
		sprint := must(r.CreateSprint(ctx, SprintCreateInput{Name: "s", StartDate: "2026-01-01", EndDate: "2026-01-14", ProjectID: 1}))(t)
		must(r.ReplaceSprintItems(ctx, sprint.ID, ids, nil))(t)
		sprintCreators := func(items []SprintItem) []any {
			m := map[int64]*int64{}
			for _, it := range items {
				m[it.ID] = it.CreatedByUserID
			}
			return byID(m)
		}
		check(t, "scanSprintItem", sprintCreators(must(loadSprintItems(ctx, db, sprint.ID))(t)), created)
		stubs := must(loadSprintItemACLStubsBySprint(ctx, db, []int64{sprint.ID}))(t)
		check(t, "loadSprintItemACLStubsBySprint", sprintCreators(stubs[sprint.ID]), created)
	})

	// Comments and attachments
	t.Run("comments and attachments", func(t *testing.T) {
		c1 := must(r.CreateComment(ctx, a.ID, "x", "one", f.u1))(t)
		c2 := must(r.CreateComment(ctx, a.ID, "x", "two", f.u2))(t)
		mustExec(t, db, `INSERT INTO item_comments(item_id, author, body) VALUES (?, 'x', 'three')`, a.ID)
		var comments []*int64
		for _, c := range must(r.ListComments(ctx, a.ID))(t) {
			comments = append(comments, c.CreatedByUserID)
		}
		check(t, "scanComment", derefAll(comments...), created)

		blobs := NewMemoryBlobStorage()
		var attached []*int64
		var got []*int64
		for _, commentID := range []*int64{&c1.ID, &c2.ID, nil} {
			at := must(r.CreateAttachment(ctx, blobs, a.ID, "comment", commentID, "f.png", "image/png", 8, strings.NewReader("\x89PNG\r\n\x1a\n"), nil))(t)
			attached = append(attached, at.CommentID)
			got = append(got, must(r.GetAttachment(ctx, a.ID, at.ID))(t).CommentID)
		}
		wantComments := []any{c1.ID, c2.ID, "nil"}
		check(t, "getAttachment (create)", derefAll(attached...), wantComments)
		check(t, "getAttachment", derefAll(got...), wantComments)
		var listed []*int64
		for _, at := range must(r.ListAttachments(ctx, a.ID))(t) {
			listed = append(listed, at.CommentID)
		}
		check(t, "ListAttachments", derefAll(listed...), wantComments)
	})

	// Roadmap parents
	t.Run("roadmap parents", func(t *testing.T) {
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
		check(t, "scanRoadmapNodeRecord", derefAll(parents...), []any{"nil", "nil", nodes[0], nodes[1]})
	})

	// AI chat images
	t.Run("AI chat images", func(t *testing.T) {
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
		check(t, "GetProjectAIChatImage", derefAll(full...), wantMessages)
		check(t, "GetProjectAIChatImageMeta", derefAll(meta...), wantMessages)
	})

	// AI usage limit: NULL, then a value.
	t.Run("AI usage limit", func(t *testing.T) {
		if err := r.SetAICreditLimit(ctx, nil); err != nil {
			t.Fatal(err)
		}
		check(t, "GetAIUsage NULL", derefOrNil(must(r.GetAIUsage(ctx))(t).LimitTokens), "nil")
		limit := int64(42)
		if err := r.SetAICreditLimit(ctx, &limit); err != nil {
			t.Fatal(err)
		}
		check(t, "GetAIUsage", derefOrNil(must(r.GetAIUsage(ctx))(t).LimitTokens), int64(42))
	})

	// Trash (last: it deletes the items).
	t.Run("project embed URL", func(t *testing.T) {
		second := must(r.CreateProject(ctx, "second"))(t).ID
		mustExec(t, db, `UPDATE projects SET draw_my_map_embed_url='https://example.com/embed' WHERE id=1`)
		if got := must(r.GetProjectDrawMyMapEmbedURL(ctx, 1))(t); got == nil || *got != "https://example.com/embed" {
			t.Errorf("GetProjectDrawMyMapEmbedURL: got %v", got)
		}
		if got := must(r.GetProjectDrawMyMapEmbedURL(ctx, second))(t); got != nil {
			t.Errorf("GetProjectDrawMyMapEmbedURL NULL: got %q", *got)
		}
	})

	t.Run("trash", func(t *testing.T) {
		for _, id := range ids {
			if err := r.DeleteItem(ctx, id); err != nil {
				t.Fatal(err)
			}
		}
		trashed := map[int64]*int64{}
		for _, e := range must(r.ListTrash(ctx, 1))(t) {
			trashed[e.ID] = e.ACL.CreatedByUserID
		}
		check(t, "scanTrashEntries", byID(trashed), created)
	})
}

func TestPerfRecordReadsKeepFields(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := t.Context()
	// A second user, so that the creator id differs from the project id (both are 1 for the seeded admin).
	u := must(r.CreateUser(ctx, UserCreateInput{LoginName: "second", DisplayName: "second", Password: "test-password"}))(t).ID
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
