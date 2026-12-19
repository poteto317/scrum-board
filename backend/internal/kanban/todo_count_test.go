package kanban

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type failingTodoRepo struct{ *memoryRepo }

func (f failingTodoRepo) CountVisibleTodo(context.Context, ItemSearchViewer) (int, error) {
	return 0, errors.New("count failed")
}

func TestTodoCount(t *testing.T) {
	m := fresh()
	h := NewHandler(m)
	const path = "/api/todo-count"
	if w := requestAnon(h, "GET", path, ""); w.Code != 401 {
		t.Fatalf("anonymous: %d", w.Code)
	}
	check := func(want int) {
		t.Helper()
		w := request(h, "GET", path+"?projectId=1", "")
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || strings.TrimSpace(w.Body.String()) != fmt.Sprintf(`{"count":%d}`, want) {
			t.Fatalf("want %d, got %d %v %s", want, w.Code, w.Header(), w.Body.String())
		}
	}
	check(0)
	now := time.Now()
	uid := m.users[0].ID
	m.cards = map[int64]Item{
		1: {ID: 1, ColumnID: 1, ProjectID: 1},
		2: {ID: 2, ColumnID: 1, ProjectID: 2, ViewAccess: ViewAccessPublic},
		3: {ID: 3, ColumnID: 1, ProjectID: 2, ViewAccess: ViewAccessRestricted},
		4: {ID: 4, ColumnID: 2, ProjectID: 1},
		5: {ID: 5, ColumnID: 1, ProjectID: 1, ArchivedAt: &now},
		6: {ID: 6, ColumnID: 1, ProjectID: 1, DeletedAt: &now},
		7: {ID: 7, ColumnID: 1, ProjectID: 2, ViewAccess: ViewAccessRestricted, CreatedByUserID: &uid},
		8: {ID: 8, ColumnID: 1, ProjectID: 2, ViewAccess: ViewAccessRestricted},
	}
	m.aclEntries = map[int64]ItemACL{8: {ViewUserIDs: []int64{uid}}}
	check(5)
	m.users[0].Role = RoleMember
	check(4)
	m.columns = m.columns[1:]
	check(0)
	if w := request(NewHandler(failingTodoRepo{m}), "GET", path, ""); w.Code != 500 {
		t.Fatalf("failure: %d", w.Code)
	}
}

func (m *memoryRepo) CountVisibleTodo(_ context.Context, v ItemSearchViewer) (int, error) {
	id, ok := resolveTodoColumnID(m.columns)
	if !ok {
		return 0, nil
	}
	n := 0
	for _, c := range m.cards {
		if c.ColumnID == id && c.DeletedAt == nil && c.ArchivedAt == nil && m.searchViewerCanView(c, v) {
			n++
		}
	}
	return n, nil
}

func TestTodoCountMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	admin, member, _ := mysqlToolUsers(t, r)
	ctx := t.Context()
	count := func(user User) int {
		t.Helper()
		n, err := r.CountVisibleTodo(ctx, itemSearchViewer(&user))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	initial := count(member)
	project, err := r.CreateProject(ctx, "other")
	if err != nil {
		t.Fatal(err)
	}
	card, err := r.CreateItem(ctx, ItemInput{ProjectID: &project.ID, Title: "private", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.ReplaceItemACL(ctx, card.ID, ViewAccessRestricted, EditAccessRestricted, nil, nil); err != nil {
		t.Fatal(err)
	}
	if count(member) != initial || count(admin) != initial+1 {
		t.Fatal("restricted Todo should only increase admin's count")
	}
	mustExec(t, r.DB, "INSERT INTO item_acl_entries(item_id,user_id,capability) VALUES (?,?,?)", card.ID, member.ID, ACLCapabilityView)
	if count(member) != initial+1 {
		t.Fatal("view grant must include the other project's Todo")
	}
	mustExec(t, r.DB, "UPDATE items SET archived_at=NOW() WHERE id=?", card.ID)
	if count(admin) != initial {
		t.Fatal("archive must remove Todo from count")
	}
}
