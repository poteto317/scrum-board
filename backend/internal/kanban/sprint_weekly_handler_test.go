package kanban

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCreateSprintWeeklyAndFixedValidation(t *testing.T) {
	h := NewHandler(fresh())
	if w := request(h, "POST", "/api/sprints", `{"name":"W","startDate":"2026-01-07","endDate":null}`); w.Code != 400 {
		t.Fatalf("missing weekly + null end: %d %s", w.Code, w.Body.String())
	}
	sp := createSprintOK(t, h, `{"name":"W","startDate":"2026-01-07","weekly":true}`)
	if sp.EndDate != nil {
		t.Fatalf("endDate want null, got %v", sp.EndDate)
	}
	if sp.StartDate != "2026-01-11" {
		t.Fatalf("first start want 2026-01-11 (Wed base), got %s", sp.StartDate)
	}
	sp = createSprintOK(t, h, `{"name":"W2","startDate":"2026-01-08","weekly":true}`)
	if sp.StartDate != "2026-01-11" {
		t.Fatalf("re-post same instance start %s", sp.StartDate)
	}
	w := request(h, "GET", "/api/sprint-weekly-rules?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("list rules: %d", w.Code)
	}
	var rules struct {
		Rules []SprintWeeklyRule `json:"rules"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rules); err != nil {
		t.Fatal(err)
	}
	if len(rules.Rules) != 1 || !rules.Rules[0].Enabled {
		t.Fatalf("rules: %+v", rules.Rules)
	}
}

func TestSprintWeeklyRulePatchOtherProject404(t *testing.T) {
	h := NewHandler(fresh())
	createSprintOK(t, h, `{"name":"W","startDate":"2026-01-04","weekly":true,"projectId":1}`)
	otherProj := request(h, "POST", "/api/projects", `{"name":"other"}`)
	var p2 Project
	if err := json.Unmarshal(otherProj.Body.Bytes(), &p2); err != nil {
		t.Fatal(err)
	}
	w := request(h, "GET", "/api/sprint-weekly-rules?projectId=1", "")
	var rules struct {
		Rules []SprintWeeklyRule `json:"rules"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rules); err != nil {
		t.Fatal(err)
	}
	if len(rules.Rules) != 1 {
		t.Fatal("need rule")
	}
	rid := rules.Rules[0].ID
	if w = request(h, "PATCH", "/api/sprint-weekly-rules/"+itoa(rid)+"?projectId="+itoa(p2.ID), `{"enabled":false}`); w.Code != 404 {
		t.Fatalf("other project: %d %s", w.Code, w.Body.String())
	}
}

func TestRunWeeklySprintsSundayOnly(t *testing.T) {
	h := NewHandler(fresh())
	createSprintOK(t, h, `{"name":"Auto","startDate":"2026-01-04","weekly":true}`)
	prev := sprintWeeklyNow
	defer func() { sprintWeeklyNow = prev }()
	sprintWeeklyNow = func() time.Time {
		return time.Date(2026, 1, 10, 12, 0, 0, 0, tokyo)
	}
	w := requestScheduler(h, "POST", "/api/sprints/run-weekly", "{}")
	if w.Code != 200 {
		t.Fatalf("non-sunday: %d", w.Code)
	}
	var satRes struct {
		Created int `json:"created"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &satRes); err != nil {
		t.Fatal(err)
	}
	if satRes.Created != 0 {
		t.Fatalf("saturday created=%d want 0", satRes.Created)
	}
	before := sprintCount(t, h)
	sprintWeeklyNow = func() time.Time {
		return time.Date(2026, 1, 11, 8, 0, 0, 0, tokyo)
	}
	w = requestScheduler(h, "POST", "/api/sprints/run-weekly", "{}")
	if w.Code != 200 {
		t.Fatalf("sunday: %d", w.Code)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &satRes); err != nil {
		t.Fatal(err)
	}
	if satRes.Created != 1 {
		t.Fatalf("sunday created=%d want 1", satRes.Created)
	}
	after := sprintCount(t, h)
	if after != before+1 {
		t.Fatalf("sprint count %d -> %d", before, after)
	}
	w = requestScheduler(h, "POST", "/api/sprints/run-weekly", "{}")
	if err := json.Unmarshal(w.Body.Bytes(), &satRes); err != nil {
		t.Fatal(err)
	}
	if satRes.Created != 0 {
		t.Fatalf("rerun created=%d want 0", satRes.Created)
	}
}

func sprintCount(t *testing.T, h http.Handler) int {
	t.Helper()
	w := request(h, "GET", "/api/sprints", "")
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	var body struct {
		Sprints []json.RawMessage `json:"sprints"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return len(body.Sprints)
}

func TestRunWeeklySchedulerAuthLikeRecurring(t *testing.T) {
	h := NewHandler(fresh())
	if w := requestAnon(h, "POST", "/api/sprints/run-weekly", "{}"); w.Code != 403 {
		t.Fatalf("anon: %d", w.Code)
	}
	if w := requestScheduler(h, "POST", "/api/sprints/run-weekly", "{}"); w.Code != 200 {
		t.Fatalf("scheduler: %d %s", w.Code, strings.TrimSpace(w.Body.String()))
	}
}