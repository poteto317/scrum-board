package kanban

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	agentStatusPath = "/api/items/by-number/9/status"
	agentItemPath   = "/api/items/5"
)

// agentFixture has item 5 (number 9) in Todo of project 1. Project 2 has its own Todo (21) and Doing (22),
// project 3 has no Todo column.
func agentFixture() *memoryRepo {
	m := inputFixture()
	m.projects = []Project{{ID: 1, Name: "one"}, {ID: 2, Name: "two"}, {ID: 3, Name: "three"}}
	m.columns = []Column{
		newColumn(1, 1, "Todo", 0), newColumn(1, 2, "Doing", 1), newColumn(1, 3, "Review", 2),
		newColumn(2, 21, "Todo", 0), newColumn(2, 22, "Doing", 1),
		newColumn(3, 31, "Ideas", 0), newColumn(3, 32, "Doing", 1),
	}
	return m
}

func requestWithHeader(h http.Handler, path, body, name, value string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("PATCH", path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(name, value)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestLeavingTodoNeedsAnAgentAssignee(t *testing.T) {
	for _, tt := range []struct{ name, path, body string }{
		{"status without assignee", agentStatusPath, `{"status":"Doing"}`},
		{"status with empty", agentStatusPath, `{"status":"Doing","assignee":" "}`},
		{"status with another name", agentStatusPath, `{"status":"Doing","assignee":"Taro"}`},
		{"status straight to Review", agentStatusPath, `{"status":"Review"}`},
		{"item without assignee", agentItemPath, `{"columnId":2}`},
		{"item with empty", agentItemPath, `{"columnId":2,"assignee":""}`},
		{"item with another name", agentItemPath, `{"columnId":2,"assignee":"Taro"}`},
		{"item with other fields", agentItemPath, `{"columnId":2,"title":"new"}`},
		{"Doing of another project", agentItemPath, `{"projectId":2,"columnId":22}`},
		{"another project without Todo", agentItemPath, `{"projectId":3,"columnId":31}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := agentFixture()
			// A name left by an earlier agent does not stand in for the parameter.
			c := m.cards[5]
			c.Assignee = "Cursor"
			m.cards[5] = c
			w := request(NewHandler(m), "PATCH", tt.path, tt.body)
			var got struct{ Code, Message string }
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 400 || got.Code != "assignee_required" {
				t.Fatalf("got %d %s", w.Code, w.Body)
			}
			for _, name := range PresetAssignees {
				if !strings.Contains(got.Message, name) {
					t.Errorf("message does not offer %s: %s", name, got.Message)
				}
			}
			after := m.cards[5]
			if after.ColumnID != 1 || after.ProjectID != 1 || after.Assignee != "Cursor" || after.Title != "t" {
				t.Errorf("item changed: %+v", after)
			}
		})
	}
}

func TestLeavingTodoSavesTheAgentWithTheMove(t *testing.T) {
	for _, tt := range []struct{ path, body string }{
		{agentStatusPath, `{"status":"Doing","assignee":"claude"}`},
		{agentItemPath, `{"columnId":2,"assignee":"claude"}`},
	} {
		m := agentFixture()
		w := request(NewHandler(m), "PATCH", tt.path, tt.body)
		if c := m.cards[5]; w.Code != 200 || c.ColumnID != 2 || c.Assignee != "Claude" {
			t.Errorf("%s: %d %s", tt.path, w.Code, w.Body)
		}
	}
}

func TestBrowserMovesNeedNoAssignee(t *testing.T) {
	for _, header := range [][2]string{{"Origin", "http://example.com"}, {"Sec-Fetch-Site", "same-origin"}} {
		for path, body := range map[string]string{agentStatusPath: `{"status":"Doing"}`, agentItemPath: `{"columnId":2}`} {
			m := agentFixture()
			w := requestWithHeader(NewHandler(m), path, body, header[0], header[1])
			if w.Code != 200 || m.cards[5].ColumnID != 2 {
				t.Errorf("%s %s: %d %s", header[0], path, w.Code, w.Body)
			}
		}
	}
}

func TestOtherChangesNeedNoAssignee(t *testing.T) {
	for _, tt := range []struct {
		name            string
		project, column int64
		path, body      string
	}{
		{"Doing to Review by status", 1, 2, agentStatusPath, `{"status":"Review"}`},
		{"Doing to Review by item", 1, 2, agentItemPath, `{"columnId":3}`},
		{"back to Todo by status", 1, 2, agentStatusPath, `{"status":"Todo"}`},
		{"back to Todo by item", 1, 2, agentItemPath, `{"columnId":1}`},
		{"Todo to Todo by status", 1, 1, agentStatusPath, `{"status":"Todo"}`},
		{"Todo to Todo by item", 1, 1, agentItemPath, `{"columnId":1}`},
		{"title in Todo", 1, 1, agentItemPath, `{"title":"new"}`},
		{"Todo of another project", 1, 1, agentItemPath, `{"projectId":2,"columnId":21}`},
		{"project without Todo", 3, 31, agentItemPath, `{"columnId":32}`},
	} {
		m := agentFixture()
		c := m.cards[5]
		c.ProjectID, c.ColumnID = tt.project, tt.column
		m.cards[5] = c
		if w := request(NewHandler(m), "PATCH", tt.path, tt.body); w.Code != 200 {
			t.Errorf("%s: %d %s", tt.name, w.Code, w.Body)
		}
	}
}

func TestStatusChangeTakesAnOptionalAssignee(t *testing.T) {
	m := agentFixture()
	c := m.cards[5]
	c.ColumnID, c.Assignee = 2, "Cursor"
	m.cards[5] = c
	h := NewHandler(m)
	for _, value := range []string{`"x\ny"`, `1`, `null`} {
		w := request(h, "PATCH", agentStatusPath, `{"status":"Review","assignee":`+value+`}`)
		requireMessage(t, value, w.Code, w.Body.String(), 400, msgInvalidAssignee)
	}
	if w := request(h, "PATCH", agentStatusPath, `{"status":"Review"}`); w.Code != 200 || m.cards[5].Assignee != "Cursor" {
		t.Errorf("omitted: %d %s", w.Code, w.Body)
	}
	if w := request(h, "PATCH", agentStatusPath, `{"status":"Doing","assignee":"codex"}`); w.Code != 200 || m.cards[5].Assignee != "Codex" {
		t.Errorf("given: %d %s", w.Code, w.Body)
	}
}

// The answer must not tell which column of a project the caller may not use is its Todo.
func TestLeavingTodoDoesNotRevealColumnsOfOtherProjects(t *testing.T) {
	m := agentFixture()
	member := memberSession(t, m)
	m.members = map[int64][]int64{1: {1}, 2: {1}}
	h := NewHandler(m)
	bodies := []string{`{"projectId":2,"columnId":21}`, `{"projectId":2,"columnId":22}`, `{"projectId":99,"columnId":21}`}
	want := requestWithCookie(h, "PATCH", agentItemPath, bodies[2], member)
	if want.Code != 400 || !strings.Contains(want.Body.String(), codeAgentAssigneeRequired) {
		t.Fatalf("missing project: %d %s", want.Code, want.Body)
	}
	for _, body := range bodies {
		w := requestWithCookie(h, "PATCH", agentItemPath, body, member)
		if w.Code != want.Code || w.Body.String() != want.Body.String() {
			t.Errorf("%s: %d %s, want the answer for a missing project", body, w.Code, w.Body)
		}
	}
}
