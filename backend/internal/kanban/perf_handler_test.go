package kanban

import (
	"encoding/json"
	"testing"
)

func TestPerfRecordsCRUDAndScope(t *testing.T) {
	r := fresh()
	p2, err := r.CreateProject(t.Context(), "他")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(r)

	w := request(h, "GET", "/api/perf-records", "")
	if w.Code != 400 {
		t.Fatalf("missing projectId: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "GET", "/api/perf-records?projectId=999", "")
	if w.Code != 404 {
		t.Fatalf("missing project: %d", w.Code)
	}
	w = requestAnon(h, "GET", "/api/perf-records?projectId=1", "")
	if w.Code != 401 {
		t.Fatalf("anon list: %d", w.Code)
	}

	w = request(h, "GET", "/api/perf-records?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("empty list: %d %s", w.Code, w.Body.String())
	}

	w = request(h, "POST", "/api/perf-records?projectId=1",
		`{"label":"run-a","samples":[{"path":"/api/board","medianMs":120,"p95Ms":0}]}`)
	if w.Code != 201 {
		t.Fatalf("create %d %s", w.Code, w.Body.String())
	}
	var created PerfRecord
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Label != "run-a" || len(created.Samples) != 1 || created.Samples[0].P95Ms == nil {
		t.Fatalf("created %+v", created)
	}

	w = request(h, "POST", "/api/perf-records?projectId="+itoa(p2.ID),
		`{"label":"run-b","samples":[{"path":"/api/health","medianMs":40}]}`)
	if w.Code != 201 {
		t.Fatalf("p2 create %d", w.Code)
	}

	w = request(h, "GET", "/api/perf-records?projectId=1", "")
	var listed struct {
		Items []PerfRecord `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) != 1 || listed.Items[0].ProjectID != 1 {
		t.Fatalf("want project1 only, got %+v", listed.Items)
	}

	w = request(h, "DELETE", "/api/perf-records/"+itoa(created.ID)+"?projectId="+itoa(p2.ID), "")
	if w.Code != 404 {
		t.Fatalf("cross delete want 404 got %d", w.Code)
	}
	w = request(h, "DELETE", "/api/perf-records/"+itoa(created.ID)+"?projectId=1", "")
	if w.Code != 204 {
		t.Fatalf("delete %d", w.Code)
	}
	w = request(h, "POST", "/api/perf-records?projectId=1", `{"label":"","samples":[]}`)
	if w.Code != 400 {
		t.Fatalf("validation want 400 got %d", w.Code)
	}
}
