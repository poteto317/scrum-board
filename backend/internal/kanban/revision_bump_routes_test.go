package kanban

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

// createdID reads the "id" of a create response, for the DELETE that follows it.
func createdID(t *testing.T, body []byte) string {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.ID == 0 {
		t.Fatalf("create response has no id: %s (%v)", body, err)
	}
	return strconv.FormatInt(out.ID, 10)
}

// Saving the header menu, the list filter, a weekly report, a perf or coverage record, or an
// API key changes nothing the board, backlog or item endpoints answer with, so none of
// them may move the board revision (that would drop everybody's 304 shortcut).
// The requests run against the in-memory repository: this fixes which routes are excluded and
// that they answer 2xx, not what the SQL repository does.
func TestRevisionBumpExcludedSettingsAndRecordsLeaveTheRevisionAlone(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	check := func(name, method, path, body string, want int) []byte {
		t.Helper()
		before := repo.revisionBumps.Load()
		w := request(h, method, path, body)
		if w.Code != want {
			t.Errorf("%s: status=%d, want %d (%s)", name, w.Code, want, w.Body.String())
		}
		if got := repo.revisionBumps.Load(); got != before {
			t.Errorf("%s: the revision moved by %d, want 0", name, got-before)
		}
		return w.Body.Bytes()
	}

	// control: a write that does change the board still bumps (twice)
	before := repo.revisionBumps.Load()
	if w := request(h, http.MethodPost, "/api/items", `{"title":"c","description":"d","columnId":1}`); w.Code != http.StatusCreated {
		t.Fatalf("control create item: status=%d %s", w.Code, w.Body.String())
	}
	if got := repo.revisionBumps.Load() - before; got != 2 {
		t.Fatalf("control: POST /api/items bumped %d times, want 2", got)
	}

	check("header-menu", http.MethodPut, "/api/header-menu",
		`{"board":{"hiddenIds":["open_item_templates"]},"backlog":{"hiddenIds":[]},"itemDetail":{"hiddenIds":["open_item_templates"]}}`, http.StatusOK)
	check("hidden project", http.MethodPut, "/api/projects/1/hidden", `{"hidden":true}`, http.StatusOK)
	check("list-filter", http.MethodPut, "/api/list-filter",
		`{"board":{"query":"q","statusIds":[1]},"backlog":{"query":"","statusIds":[]}}`, http.StatusOK)
	// 2026-11-29 is a Sunday, the only weekday a weekly report accepts
	check("weekly-reports", http.MethodPut, "/api/weekly-reports?weekStart=2026-11-29",
		`{"fields":{"accomplishments":"ship","nextWeek":"more","blockers":""}}`, http.StatusOK)

	perf := check("perf-records create", http.MethodPost, "/api/perf-records?projectId=1",
		`{"label":"run-a","samples":[{"path":"/api/board","medianMs":120,"p95Ms":0}]}`, http.StatusCreated)
	check("perf-records delete", http.MethodDelete, "/api/perf-records/"+createdID(t, perf)+"?projectId=1", "", http.StatusNoContent)

	cov := check("coverage-records create", http.MethodPost, "/api/coverage-records?projectId=1",
		`{"percent":88.5,"branch":"main","commitSha":"abc","note":"ok"}`, http.StatusCreated)
	check("coverage-records delete", http.MethodDelete, "/api/coverage-records/"+createdID(t, cov)+"?projectId=1", "", http.StatusNoContent)

	lines := check("code-line-records create", http.MethodPost, "/api/code-line-records?projectId=1",
		`{"productLines":10,"testLines":5,"branch":"main"}`, http.StatusCreated)
	check("code-line-records delete", http.MethodDelete, "/api/code-line-records/"+createdID(t, lines)+"?projectId=1", "", http.StatusNoContent)

	key := check("api-keys create", http.MethodPost, "/api/users/me/api-keys", `{"name":"k"}`, http.StatusCreated)
	check("api-keys delete", http.MethodDelete, "/api/users/me/api-keys/"+createdID(t, key), "", http.StatusNoContent)
}

// A request refused before anything is written (bad body, missing row, duplicate name) has
// nothing to publish, so it leaves the revision alone. (In-memory repository, like the test above.)
func TestRevisionBumpSkipsRejectionsDecidedBeforeAnyWrite(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	for _, tc := range []struct {
		name, method, path, body string
		want                     int
	}{
		{"400 malformed body", http.MethodPost, "/api/items", `{`, http.StatusBadRequest},
		{"404 missing item", http.MethodPatch, "/api/items/999999", `{"title":"x"}`, http.StatusNotFound},
		{"409 duplicate column", http.MethodPost, "/api/columns", `{"name":"Todo"}`, http.StatusConflict},
	} {
		before := repo.revisionBumps.Load()
		w := request(h, tc.method, tc.path, tc.body)
		if w.Code != tc.want {
			t.Errorf("%s: status=%d, want %d (%s)", tc.name, w.Code, tc.want, w.Body.String())
		}
		if got := repo.revisionBumps.Load(); got != before {
			t.Errorf("%s: the revision moved by %d, want 0", tc.name, got-before)
		}
	}
}
