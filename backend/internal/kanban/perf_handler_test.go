package kanban

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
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
	w = requestAnon(h, "POST", "/api/perf-records?projectId=1",
		`{"label":"x","samples":[{"path":"/x","medianMs":1}]}`)
	if w.Code != 401 {
		t.Fatalf("anon create: %d", w.Code)
	}
	w = requestAnon(h, "DELETE", "/api/perf-records/1?projectId=1", "")
	if w.Code != 401 {
		t.Fatalf("anon delete: %d", w.Code)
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
	if created.Label != "run-a" || len(created.Samples) != 1 || created.Samples[0].P95Ms == nil ||
		created.SampleCount != 1 || created.MedianMsAvg != 120 {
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
	if len(listed.Items[0].Samples) != 0 || listed.Items[0].SampleCount != 1 || listed.Items[0].MedianMsAvg != 120 {
		t.Fatalf("list should omit samples bodies: %+v", listed.Items[0])
	}
	w = request(h, "GET", "/api/perf-records/"+itoa(created.ID)+"?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("detail %d %s", w.Code, w.Body.String())
	}
	var detail PerfRecord
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Samples) != 1 || detail.SampleCount != 1 {
		t.Fatalf("detail %+v", detail)
	}
	w = request(h, "GET", "/api/perf-records/"+itoa(created.ID)+"?projectId="+itoa(p2.ID), "")
	if w.Code != 404 {
		t.Fatalf("cross detail want 404 got %d", w.Code)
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
	w = request(h, "POST", "/api/perf-records?projectId=1",
		`{"label":"bad-bytes","samples":[{"path":"/x","medianMs":1,"bytes":-1}]}`)
	if w.Code != 400 {
		t.Fatalf("bytes validation want 400 got %d", w.Code)
	}
}

func TestPerfRecordsMemberCanMutate(t *testing.T) {
	r := fresh()
	memberHash, err := HashPassword("member-pass")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	r.users = append(r.users, User{
		ID: 2, LoginName: "member", DisplayName: "Member User",
		PasswordHash: memberHash, Role: RoleMember,
	})
	r.putSession(Session{ID: "member-session", UserID: 2, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
	h := NewHandler(r)

	w := requestWithCookie(h, "POST", "/api/perf-records?projectId=1",
		`{"label":"member-run","samples":[{"path":"/api/board","medianMs":90}]}`, "member-session")
	if w.Code != 201 {
		t.Fatalf("member create: %d %s", w.Code, w.Body.String())
	}
	var created PerfRecord
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.CreatedByName != "Member User" {
		t.Fatalf("created %+v", created)
	}
	w = requestWithCookie(h, "DELETE", "/api/perf-records/"+itoa(created.ID)+"?projectId=1", "", "member-session")
	if w.Code != 204 {
		t.Fatalf("member delete: %d", w.Code)
	}
}

func TestPerfRecordsBodyLimitBoundary(t *testing.T) {
	h := NewHandler(fresh())
	payload := `{"label":"limit","samples":[{"path":"/x","medianMs":1}]}`
	inside := strings.Repeat(" ", perfCreateMaxBodyBytes-len(payload)-100) + payload
	w := request(h, "POST", "/api/perf-records?projectId=1", inside)
	if w.Code != 201 {
		t.Fatalf("body just under the limit: %d %s", w.Code, w.Body.String())
	}
	over := strings.Repeat(" ", perfCreateMaxBodyBytes) + payload
	w = request(h, "POST", "/api/perf-records?projectId=1", over)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "有効なJSONが必要です") {
		t.Fatalf("body over the limit: %d %s", w.Code, w.Body.String())
	}
}
