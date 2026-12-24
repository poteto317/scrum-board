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

func (f failingTodoRepo) CountVisibleStatuses(context.Context, ItemSearchViewer) (StatusCounts, error) {
	return StatusCounts{}, errors.New("count failed")
}

func TestTodoCount(t *testing.T) {
	m := fresh()
	h := NewHandler(m)
	const path = "/api/todo-count"
	if w := requestAnon(h, "GET", path, ""); w.Code != 401 {
		t.Fatalf("anonymous: %d", w.Code)
	}
	check := func(todo, doing, review int) {
		t.Helper()
		w := request(h, "GET", path+"?projectId=1", "")
		want := fmt.Sprintf(`{"count":%d,"doing":%d,"review":%d}`, todo, doing, review)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || strings.TrimSpace(w.Body.String()) != want {
			t.Fatalf("want %s, got %d %v %s", want, w.Code, w.Header(), w.Body.String())
		}
	}
	check(0, 0, 0)
	now := time.Now()
	uid := m.users[0].ID
	m.columns = append(m.columns, Column{ID: 5, Name: "Review"}, Column{ID: 4, Name: " REview "})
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
	m.cards[9] = Item{ID: 9, ColumnID: 4, ProjectID: 2}
	m.cards[10] = Item{ID: 10, ColumnID: 4, ProjectID: 1, ViewAccess: ViewAccessRestricted}
	m.cards[11] = Item{ID: 11, ColumnID: 5, ProjectID: 1}
	m.cards[12] = Item{ID: 12, ColumnID: 3, ProjectID: 1}
	m.aclEntries = map[int64]ItemACL{8: {ViewUserIDs: []int64{uid}}}
	check(5, 1, 2)
	m.users[0].Role = RoleMember
	if _, err := m.CreateProject(t.Context(), "second"); err != nil {
		t.Fatal(err)
	}
	check(4, 1, 1)
	m.members = map[int64][]int64{uid: {1}}
	check(1, 1, 0) // only project 1, whose Review item 11 is in the second Review column
	m.members = nil
	m.columns = m.columns[1:]
	check(0, 1, 1)
	m.columns = nil
	check(0, 0, 0)
	if w := request(NewHandler(failingTodoRepo{m}), "GET", path, ""); w.Code != 500 {
		t.Fatalf("failure: %d", w.Code)
	}
}

func (m *memoryRepo) CountVisibleStatuses(_ context.Context, v ItemSearchViewer) (StatusCounts, error) {
	count := func(name string) int {
		id, ok := resolveNamedColumnID(m.columns, name)
		if !ok {
			return 0
		}
		n := 0
		for _, c := range m.cards {
			if c.ColumnID == id && c.DeletedAt == nil && c.ArchivedAt == nil && m.searchViewerCanView(c, v) {
				n++
			}
		}
		return n
	}
	return StatusCounts{Todo: count("Todo"), Doing: count("Doing"), Review: count("Review")}, nil
}

func TestTodoCountMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	admin, member, _ := mysqlToolUsers(t, r)
	ctx := t.Context()
	counts := func(user User) StatusCounts {
		t.Helper()
		n, err := r.CountVisibleStatuses(ctx, itemSearchViewer(&user))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	count := func(user User) int { return counts(user).Todo }
	initial := count(member)
	project, err := r.CreateProject(ctx, "other")
	if err != nil {
		t.Fatal(err)
	}
	member = joinProjects(t, r, member, project.ID)
	card, err := r.CreateItem(ctx, ItemInput{ProjectID: &project.ID, Title: "private", ColumnID: columnIn(t, r, project.ID, "Todo")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.ReplaceItemACL(ctx, card.ID, ViewAccessRestricted, EditAccessRestricted, nil, nil); err != nil {
		t.Fatal(err)
	}
	if count(member) != initial || count(admin) != initial+1 {
		t.Fatal("restricted Todo should only increase admin's count")
	}
	for _, grant := range []bool{true, true, false} {
		var viewers []int64
		want := initial
		if grant {
			viewers = []int64{member.ID}
			want++
		}
		if _, err := r.ReplaceItemACL(ctx, card.ID, ViewAccessRestricted, EditAccessRestricted, viewers, nil); err != nil {
			t.Fatal(err)
		}
		if got := count(member); got != want {
			t.Fatalf("view grant=%t: got %d Todos, want %d", grant, got, want)
		}
	}
	mustExec(t, r.DB, "UPDATE items SET archived_at=NOW() WHERE id=?", card.ID)
	if count(admin) != initial {
		t.Fatal("archive must remove Todo from count")
	}

	for _, name := range []string{"Doing", "Review"} {
		cols, err := r.Columns(ctx)
		if err != nil {
			t.Fatal(err)
		}
		id, ok := resolveNamedColumnID(cols, name)
		if !ok {
			col, err := r.CreateColumn(ctx, 1, name)
			if err != nil {
				t.Fatal(err)
			}
			id = col.ID
		}
		before := counts(member)
		want := counts(admin)
		if name == "Doing" {
			want.Doing++
		} else {
			want.Review++
		}
		mustExec(t, r.DB, "UPDATE items SET archived_at=NULL, column_id=? WHERE id=?", id, card.ID)
		if got := counts(admin); got != want {
			t.Fatalf("%s: got %+v, want %+v", name, got, want)
		}
		if got := counts(member); got != before {
			t.Fatalf("restricted %s leaked: %+v", name, got)
		}
		mustExec(t, r.DB, "UPDATE items SET archived_at=NOW() WHERE id=?", card.ID)
	}
}
