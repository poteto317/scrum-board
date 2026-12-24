package kanban

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestHistoryHidesRelatedItemsTheViewerCannotSee(t *testing.T) {
	m, _, secret, allowed, _ := relatedACLFixture(t)
	h := handler{repo: m}
	member := m.withMemberProjects(m.users[1])
	hidden := RelatedItem{Kind: relatedKindItem, Number: secret.Number, ProjectID: 1}
	shown := RelatedItem{Kind: relatedKindItem, Number: allowed.Number, ProjectID: 1}
	related := func(before, after []RelatedItem) HistoryChange {
		return HistoryChange{Field: "relatedItems", Before: relatedItemsJSON(before), After: relatedItemsJSON(after)}
	}
	title := HistoryChange{Field: "title", Before: "a", After: "b"}
	created := related(nil, []RelatedItem{hidden})
	created.Before = ""
	events := []HistoryEvent{
		{ID: 1, Changes: []HistoryChange{related(nil, []RelatedItem{hidden})}},
		{ID: 2, Changes: []HistoryChange{title, related([]RelatedItem{hidden}, nil)}},
		{ID: 3, Changes: []HistoryChange{related([]RelatedItem{hidden}, []RelatedItem{hidden, shown})}},
		{ID: 4, Changes: []HistoryChange{related([]RelatedItem{hidden}, nil)}, Note: "note"},
		{ID: 5, Changes: []HistoryChange{{Field: "relatedItems", Before: "[]", After: "not JSON"}}},
		{ID: 6, Changes: []HistoryChange{created}},
		{ID: 7, Changes: []HistoryChange{}},
	}
	want := []HistoryEvent{
		{ID: 2, Changes: []HistoryChange{title}},
		{ID: 3, Changes: []HistoryChange{related(nil, []RelatedItem{shown})}},
		{ID: 4, Changes: []HistoryChange{}, Note: "note"},
		{ID: 6, Changes: []HistoryChange{{Field: "relatedItems", Before: "", After: "[]"}}},
		{ID: 7, Changes: []HistoryChange{}},
	}
	got, err := h.historyForViewer(t.Context(), events, &member)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("as a member = %+v, %v\nwant %+v", got, err, want)
	}

	admin := m.withMemberProjects(m.users[0])
	got, err = h.historyForViewer(t.Context(), events[:4], &admin)
	if err != nil || !reflect.DeepEqual(got, events[:4]) {
		t.Errorf("as an admin = %+v, %v\nwant %+v", got, err, events[:4])
	}
}

func TestHistoryRouteHidesRelatedItemsMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	member := apiKeyTestUser(t, r, "mem", RoleMember)
	if _, err := r.AddProjectMember(t.Context(), 1, member.ID); err != nil {
		t.Fatal(err)
	}
	other, err := r.CreateProject(t.Context(), "other")
	if err != nil {
		t.Fatal(err)
	}
	create := func(project int64, related ...RelatedItem) Item {
		t.Helper()
		it, err := r.CreateItem(t.Context(), ItemInput{ColumnID: columnIn(t, r, project, "Todo"), ProjectID: &project, Title: "x", RelatedItems: related})
		if err != nil {
			t.Fatal(err)
		}
		return it
	}
	peer := func(it Item) RelatedItem {
		return RelatedItem{Kind: relatedKindItem, Number: it.Number, ProjectID: it.ProjectID}
	}
	create(other.ID) // so that the hidden number differs from the others
	create(other.ID)
	create(other.ID)
	hidden, shown, trashed, closed := create(other.ID), create(1), create(1), create(1)
	item := create(1, peer(hidden), peer(shown), peer(trashed), peer(closed))
	mustExec(t, r.DB, fmt.Sprintf(`UPDATE items SET view_access='restricted' WHERE id=%d`, closed.ID))
	mustExec(t, r.DB, fmt.Sprintf(`UPDATE items SET deleted_at=NOW(6) WHERE id IN (%d, %d)`, trashed.ID, closed.ID))
	session, err := r.CreateSession(t.Context(), member.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	res := requestWithCookie(NewHandler(r), "GET", fmt.Sprintf("/api/items/by-number/%d/history?projectId=1", item.Number), "", session.ID)
	var page HistoryPage
	if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil || res.Code != 200 {
		t.Fatalf("= %d %s", res.Code, res.Body)
	}
	var got []RelatedItem
	for _, e := range page.Events {
		for _, c := range e.Changes {
			if c.Field == "relatedItems" {
				got = append(got, parseRelatedHistory(c.After)...)
			}
		}
	}
	if want := []RelatedItem{peer(shown), peer(trashed)}; !slices.Equal(got, want) {
		t.Errorf("related items in the history = %+v, want %+v", got, want)
	}
}
