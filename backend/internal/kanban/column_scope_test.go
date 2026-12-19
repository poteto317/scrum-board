package kanban

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestColumnScopeOrder(t *testing.T) {
	cols := []Column{{ID: 1}, {ID: 2, ProjectIDs: []int64{8}}, {ID: 3}}
	ids, err := mergeVisibleOrder(cols, []int64{3, 1}, 1)
	if err != nil || !slices.Equal(ids, []int64{3, 2, 1}) {
		t.Fatal(ids, err)
	}
	if _, err = mergeVisibleOrder(cols, []int64{1, 2, 3}, 1); !errors.Is(err, ErrColumnMismatch) {
		t.Fatal(err)
	}
	if len(visibleColumns(cols, 8)) != 3 {
		t.Fatal("allowed column missing")
	}
}

func TestColumnScopeInput(t *testing.T) {
	for _, tc := range []struct {
		role, body string
		want       int
	}{
		{"member", `{"projectIds":[]}`, 403},
		{"admin", "{}", 400},
		{"admin", `{"projectIds":null}`, 400},
		{"admin", `{"projectIds":[8,8]}`, 400},
		{"admin", `{"projectIds":[0]}`, 400},
	} {
		req := httptest.NewRequest("PUT", "/api/columns/1/projects", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		handler{}.setColumnProjects(w, req.WithContext(withUser(context.Background(), User{Role: tc.role})))
		if w.Code != tc.want {
			t.Fatalf("%+v got %v", tc, w.Code)
		}
	}
}

func (m *memoryRepo) SetColumnProjects(_ context.Context, id int64, ids []int64) (Column, error) {
	for i, c := range m.columns {
		if c.ID == id {
			m.columns[i].ProjectIDs = ids
			return m.columns[i], nil
		}
	}
	return Column{}, ErrColumn
}

func (m *memoryRepo) ReorderProjectColumns(ctx context.Context, pid int64, ids []int64) ([]Column, error) {
	merged, err := mergeVisibleOrder(m.sortedColumns(), ids, pid)
	if err != nil {
		return nil, err
	}
	cols, err := m.ReorderColumns(ctx, merged)
	return visibleColumns(cols, pid), err
}

func TestColumnScopeAdminRoundTrip(t *testing.T) {
	h := NewHandler(fresh())
	if w := request(h, "PUT", "/api/columns/2/projects", `{"projectIds":[1]}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"projectIds":[1]`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(h, "PUT", "/api/columns/order", `{"projectId":1,"columnIds":[3,2,1]}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(h, "PUT", "/api/columns/2/projects", `{"projectIds":[]}`); w.Code != 200 || strings.Contains(w.Body.String(), "projectIds") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestFindRestoreColumnRespectsScope(t *testing.T) {
	cols := []Column{{ID: 1, Name: "Todo"}, {ID: 3, Name: "Done", ProjectIDs: []int64{8}}, {ID: 4, Name: "Close"}}
	if _, err := findRestoreColumn(cols, 1, 1); !errors.Is(err, ErrColumn) {
		t.Fatalf("unexpected fallback outside scope: %v", err)
	}
	if c, err := findRestoreColumn(cols, 1, 8); err != nil || c.ID != 3 {
		t.Fatal(c, err)
	}
	if c, err := findRestoreColumn(cols, 4, 1); err != nil || c.ID != 4 {
		t.Fatal(c, err)
	}
}
