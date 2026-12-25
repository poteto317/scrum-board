package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRoomForOne(t *testing.T) {
	for count, want := range map[int]error{0: nil, 19: nil, 20: ErrItemLimit, 21: ErrItemLimit} {
		if err := roomForOne(count, 20, ErrItemLimit); err != want {
			t.Errorf("%d: %v, want %v", count, err, want)
		}
	}
}

func TestLimitedCaller(t *testing.T) {
	admin := withUser(t.Context(), User{ID: 1, Role: RoleAdmin})
	for name, c := range map[string]struct {
		ctx  context.Context
		want bool
	}{
		"nobody":           {t.Context(), true},
		"member":           {withUser(t.Context(), User{ID: 2, Role: RoleMember}), true},
		"admin":            {admin, false},
		"job run by admin": {withoutUser(admin), true},
	} {
		if got := limitedCaller(c.ctx); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestItemLimit(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		alice := asUser(t.Context(), w.alice)
		full, free := w.project(t, w.alice, "full", w.bob), w.project(t, w.alice, "free")
		trashed, kept := w.item(t, full), w.item(t, full)
		if err := w.r.DeleteItem(t.Context(), trashed.ID); err != nil {
			t.Fatal(err)
		}
		w.addItems(full, maxItemsPerProject-3)
		last, err := w.createItem(t, alice, full)
		if err != nil {
			t.Fatalf("the last one: %v", err)
		}
		for who, ctx := range map[string]context.Context{"creator": alice, "member": asUser(t.Context(), w.bob), "nobody": t.Context()} {
			if _, err := w.createItem(t, ctx, full); !errors.Is(err, ErrItemLimit) {
				t.Errorf("%s: %v", who, err)
			}
		}

		moving := w.item(t, free)
		if _, err := w.r.UpdateItem(alice, moving.ID, ItemPatch{ProjectID: &full}); !errors.Is(err, ErrItemLimit) {
			t.Errorf("move in: %v", err)
		}
		if got, err := w.r.GetItem(t.Context(), moving.ID); err != nil || got.ProjectID != free {
			t.Errorf("after the refused move: project %d, %v", got.ProjectID, err)
		}
		title := "renamed"
		if _, err := w.r.UpdateItem(alice, kept.ID, ItemPatch{Title: &title, ProjectID: &full}); err != nil {
			t.Errorf("edit in the full project: %v", err)
		}
		if _, err := w.r.RestoreItem(alice, trashed.ID, full); err != nil {
			t.Errorf("restore in the full project: %v", err)
		}
		w.archive(kept.ID)
		if _, err := w.createItem(t, alice, full); !errors.Is(err, ErrItemLimit) {
			t.Errorf("after archiving one: %v", err)
		}
		if _, err := w.r.(ArchiveRepository).RestoreArchivedItem(alice, kept.ID, full); err != nil {
			t.Errorf("unarchive in the full project: %v", err)
		}
		if _, err := w.r.UpdateItem(alice, last.ID, ItemPatch{ProjectID: &free}); err != nil {
			t.Errorf("move out: %v", err)
		}
		if _, err := w.createItem(t, alice, full); err != nil {
			t.Errorf("after one left: %v", err)
		}
	})
}

func TestItemLimitDoesNotHoldForAdmins(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		ofAlice, ofAdmin := w.project(t, w.alice, "of alice"), w.project(t, w.admin, "of admin", w.alice)
		w.addItems(ofAlice, maxItemsPerProject)
		w.addItems(ofAdmin, maxItemsPerProject)
		if _, err := w.createItem(t, asUser(t.Context(), w.admin), ofAlice); err != nil {
			t.Errorf("admin in the project of a member: %v", err)
		}
		if _, err := w.createItem(t, asUser(t.Context(), w.alice), ofAdmin); err != nil {
			t.Errorf("member in the project of an admin: %v", err)
		}
		if _, err := w.createItem(t, t.Context(), ofAdmin); err != nil {
			t.Errorf("nobody in the project of an admin: %v", err)
		}
	})
}

// Such projects are from before members.
func TestNoItemLimitWithoutACreator(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		w.addItems(1, maxItemsPerProject)
		if _, err := w.createItem(t, asUser(t.Context(), w.alice), 1); err != nil {
			t.Error(err)
		}
	})
}

// A project can hold more than the limit: an admin may add, or it is from before the limit.
func TestItemsAboveTheLimit(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		project := w.project(t, w.alice, "p")
		item := w.item(t, project)
		w.addItems(project, maxItemsPerProject)
		if err := w.r.HardDeleteItem(t.Context(), item.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := w.createItem(t, asUser(t.Context(), w.alice), project); !errors.Is(err, ErrItemLimit) {
			t.Errorf("still at the limit: %v", err)
		}
	})
}

func TestRecurringRuleLimit(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		create := func(u User, projectID int64, enabled bool) (RecurringRule, error) {
			return w.r.CreateRecurringRule(asUser(t.Context(), u), projectID, RecurringRuleInput{
				Name: "n", Title: "t", Cron: "0 9 * * *", Timezone: "Asia/Tokyo", ColumnID: w.column(t, projectID), Enabled: &enabled,
			})
		}
		ofAlice, ofAdmin := w.project(t, w.alice, "of alice"), w.project(t, w.admin, "of admin", w.alice)
		var last RecurringRule
		for i := range maxRecurringRulesPerProject {
			var err error
			if last, err = create(w.alice, ofAlice, i > 0); err != nil {
				t.Fatal(i, err)
			}
			if _, err = create(w.alice, ofAdmin, true); err != nil {
				t.Fatal(i, err)
			}
		}
		if _, err := create(w.alice, ofAlice, true); !errors.Is(err, ErrRecurringRuleLimit) {
			t.Errorf("one too many: %v", err)
		}
		if _, err := create(w.alice, ofAdmin, true); err != nil {
			t.Errorf("member in the project of an admin: %v", err)
		}
		name := "renamed"
		if _, err := w.r.UpdateRecurringRule(asUser(t.Context(), w.alice), ofAlice, last.ID, RecurringRulePatch{Name: &name, Enabled: new(true)}); err != nil {
			t.Errorf("edit at the limit: %v", err)
		}
		if err := w.r.DeleteRecurringRule(t.Context(), ofAlice, last.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := create(w.alice, ofAlice, true); err != nil {
			t.Errorf("after deleting one: %v", err)
		}
		if _, err := create(w.admin, ofAlice, true); err != nil {
			t.Errorf("admin in the project of a member: %v", err)
		}
	})
}

func TestRecurringRunAtTheItemLimit(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		project := w.project(t, w.alice, "p")
		enabled := true
		rule, err := w.r.CreateRecurringRule(t.Context(), project, RecurringRuleInput{
			Name: "n", Title: "t", Cron: "* * * * *", Timezone: "Asia/Tokyo", ColumnID: w.column(t, project), Enabled: &enabled,
		})
		if err != nil {
			t.Fatal(err)
		}
		if w.db != nil {
			mustExec(t, w.db, `UPDATE recurring_rules SET created_at = NOW(3) - INTERVAL 2 DAY`)
		} else {
			m := w.r.(*memoryRepo)
			rule.CreatedAt = rule.CreatedAt.Add(-48 * time.Hour)
			m.recurringRules[rule.ID] = rule
		}
		w.addItems(project, maxItemsPerProject-1)
		item := w.item(t, project)
		// A run started by an admin follows the same limit.
		created, skipped, failed, err := w.r.RunRecurring(asUser(t.Context(), w.admin))
		if err != nil || created != 0 || skipped != 1 || failed != 0 {
			t.Fatalf("full: created %d, skipped %d, failed %d, %v", created, skipped, failed, err)
		}
		rules, err := w.r.ListRecurringRules(t.Context(), project)
		if err != nil || len(rules) != 1 || rules[0].LastFiredAt != nil {
			t.Fatalf("the rule counts as run: %+v, %v", rules, err)
		}
		if err := w.r.HardDeleteItem(t.Context(), item.ID); err != nil {
			t.Fatal(err)
		}
		if created, _, _, err := w.r.RunRecurring(t.Context()); err != nil || created != 1 {
			t.Fatalf("with room again: created %d, %v", created, err)
		}
	})
}

func TestItemLimitConcurrentMySQL(t *testing.T) {
	w := mysqlLimitsWorld(t)
	project := w.project(t, w.alice, "p")
	w.addItems(project, maxItemsPerProject-2)
	column := w.column(t, project)
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = w.r.CreateItem(asUser(t.Context(), w.alice), ItemInput{ColumnID: column, ProjectID: &project, Title: "t"})
		})
	}
	wg.Wait()
	refused := 0
	for _, err := range errs {
		if errors.Is(err, ErrItemLimit) {
			refused++
		} else if err != nil {
			t.Error(err)
		}
	}
	if refused != 4 {
		t.Fatalf("refused %d, want 4", refused)
	}
}

// The count must see what was committed while the request waited for the lock.
func TestContentLimitsCountAfterTheLockMySQL(t *testing.T) {
	w := mysqlLimitsWorld(t)
	project, other := w.project(t, w.alice, "p"), w.project(t, w.alice, "other")
	column, moving := w.column(t, project), w.item(t, other)
	w.addItems(project, maxItemsPerProject-1)
	ctx := asUser(t.Context(), w.alice)
	enabled := true
	rule := RecurringRuleInput{Name: "n", Title: "t", Cron: "0 9 * * *", Timezone: "Asia/Tokyo", ColumnID: column, Enabled: &enabled}
	for range maxRecurringRulesPerProject - 1 {
		if _, err := w.r.CreateRecurringRule(ctx, project, rule); err != nil {
			t.Fatal(err)
		}
	}
	const addItem = `INSERT INTO items (column_id, project_id, title, description) VALUES (?, ?, 'last', '')`
	const addRule = `INSERT INTO recurring_rules (column_id, project_id, name, title, description, cron, timezone) VALUES (?, ?, 'last', 't', '', '0 9 * * *', 'Asia/Tokyo')`
	for _, c := range []struct {
		name, addLast, removeLast string
		request                   func() error
		want                      error
	}{
		{"create", addItem, `DELETE FROM items WHERE title = 'last'`, func() error {
			_, err := w.r.CreateItem(ctx, ItemInput{ColumnID: column, ProjectID: &project, Title: "t"})
			return err
		}, ErrItemLimit},
		{"move", addItem, `DELETE FROM items WHERE title = 'last'`, func() error {
			_, err := w.r.UpdateItem(ctx, moving.ID, ItemPatch{ProjectID: &project})
			return err
		}, ErrItemLimit},
		{"rule", addRule, `DELETE FROM recurring_rules WHERE name = 'last'`, func() error {
			_, err := w.r.CreateRecurringRule(ctx, project, rule)
			return err
		}, ErrRecurringRuleLimit},
	} {
		t.Run(c.name, func(t *testing.T) {
			tx, err := w.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := lockColumnRows(t.Context(), tx); err != nil {
				t.Fatal(err)
			}
			result := make(chan error, 1)
			go func() { result <- c.request() }()
			select {
			case err := <-result:
				t.Fatalf("did not wait for the lock: %v", err)
			case <-time.After(500 * time.Millisecond):
			}
			if _, err := tx.Exec(c.addLast, column, project); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if err := <-result; !errors.Is(err, c.want) {
				t.Errorf("got %v", err)
			}
			mustExec(t, w.db, c.removeLast)
		})
	}
}

func TestContentLimitAnswers(t *testing.T) {
	m := fresh()
	m.users[0].Role = RoleMember
	m.projects[0].CreatedByUserID = &m.users[0].ID
	h := NewHandler(m, WithItemFormatter(&fakeFormatter{fn: ok("題名", "説明")}))
	for i := range maxItemsPerProject {
		id := int64(i + 1)
		m.cards[id] = Item{ID: id, Number: id, ProjectID: 1, ColumnID: 1}
	}
	m.next = maxItemsPerProject + 1
	rule := `{"projectId":1,"name":"n","title":"t","cron":"0 9 * * *","timezone":"Asia/Tokyo","columnId":1}`
	for range maxRecurringRulesPerProject {
		if w := request(h, "POST", "/api/recurring-rules", rule); w.Code != 201 {
			t.Fatal(w.Code, w.Body)
		}
	}
	for _, c := range []struct{ path, body, code, message string }{
		{"/api/items", `{"title":"t","columnId":1,"projectId":1}`, "item_limit", msgItemLimit},
		{"/api/items/refined", `{"title":"t","description":"d"}`, "item_limit", msgItemLimit},
		{"/api/recurring-rules", rule, "recurring_rule_limit", msgRecurringRuleLimit},
	} {
		w := request(h, "POST", c.path, c.body)
		var got apiError
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 409 || !strings.Contains(w.Body.String(), `"`+c.code+`"`) || !strings.Contains(w.Body.String(), c.message) {
			t.Errorf("%s: %d %s", c.path, w.Code, w.Body)
		}
	}
	if len(m.cards) != maxItemsPerProject {
		t.Errorf("%d items", len(m.cards))
	}
}
