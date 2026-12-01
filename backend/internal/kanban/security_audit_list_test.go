package kanban

import (
	"encoding/json"
	"errors"
	"strconv"
	"testing"
)

func TestSecurityAuditListUnauthenticated(t *testing.T) {
	h := NewHandler(fresh())
	w := requestAnon(h, "GET", "/api/security-audit", "")
	if w.Code != 401 {
		t.Fatalf("want 401 got=%d %s", w.Code, w.Body)
	}
}

func TestSecurityAuditListEmptyAndLimitBounds(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)

	w := request(h, "GET", "/api/security-audit", "")
	if w.Code != 200 {
		t.Fatalf("empty list: %d %s", w.Code, w.Body)
	}
	var empty struct {
		Events []SecurityAuditEvent `json:"events"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.Events == nil {
		t.Fatal("events must be non-nil slice")
	}
	if len(empty.Events) != 0 {
		t.Fatalf("want empty events got %#v", empty.Events)
	}

	for i := 0; i < 3; i++ {
		_ = repo.InsertSecurityAuditEvent(t.Context(), SecurityAuditEvent{
			Event: "test.event", Outcome: "success",
		})
	}

	w = request(h, "GET", "/api/security-audit", "")
	if w.Code != 200 {
		t.Fatalf("default limit: %d", w.Code)
	}
	var def struct {
		Events []SecurityAuditEvent `json:"events"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &def); err != nil {
		t.Fatal(err)
	}
	if len(def.Events) != 3 {
		t.Fatalf("default want 3 got %d", len(def.Events))
	}

	w = request(h, "GET", "/api/security-audit?limit=abc", "")
	if w.Code != 400 {
		t.Fatalf("non-numeric limit want 400 got=%d", w.Code)
	}
	w = request(h, "GET", "/api/security-audit?limit=0", "")
	if w.Code != 400 {
		t.Fatalf("limit=0 want 400 got=%d", w.Code)
	}
	w = request(h, "GET", "/api/security-audit?limit=-1", "")
	if w.Code != 400 {
		t.Fatalf("limit=-1 want 400 got=%d", w.Code)
	}
	w = request(h, "GET", "/api/security-audit?limit=1&limit=2", "")
	if w.Code != 400 {
		t.Fatalf("multi limit want 400 got=%d", w.Code)
	}

	w = request(h, "GET", "/api/security-audit?limit=1", "")
	if w.Code != 200 {
		t.Fatalf("limit=1: %d", w.Code)
	}
	var one struct {
		Events []SecurityAuditEvent `json:"events"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &one); err != nil {
		t.Fatal(err)
	}
	if len(one.Events) != 1 {
		t.Fatalf("limit=1 want 1 got %d", len(one.Events))
	}

	for i := 0; i < maxSecurityAuditListLimit+5; i++ {
		_ = repo.InsertSecurityAuditEvent(t.Context(), SecurityAuditEvent{
			Event: "test.flood", Outcome: "success",
		})
	}
	// Over OpenAPI max: handler accepts, repo clamps to maxSecurityAuditListLimit.
	w = request(h, "GET", "/api/security-audit?limit="+strconv.Itoa(maxSecurityAuditListLimit+50), "")
	if w.Code != 200 {
		t.Fatalf("oversize limit: %d %s", w.Code, w.Body)
	}
	var over struct {
		Events []SecurityAuditEvent `json:"events"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &over); err != nil {
		t.Fatal(err)
	}
	if len(over.Events) != maxSecurityAuditListLimit {
		t.Fatalf("clamp want %d got %d", maxSecurityAuditListLimit, len(over.Events))
	}
}

func TestSecurityAuditListRepoFail(t *testing.T) {
	repo := fresh()
	repo.listSecurityAuditFail = errors.New("audit list boom")
	h := NewHandler(repo)
	w := request(h, "GET", "/api/security-audit", "")
	if w.Code < 500 {
		t.Fatalf("want 5xx got=%d %s", w.Code, w.Body)
	}
}
