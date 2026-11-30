package kanban

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRoadmapExportUnauthenticated401(t *testing.T) {
	h := NewHandler(fresh())
	w := requestAnon(h, "GET", "/api/roadmap-export?projectId=1", "")
	if w.Code != 401 {
		t.Fatalf("unauth: %d", w.Code)
	}
}

func TestRoadmapExportProjectValidation(t *testing.T) {
	h := NewHandler(fresh())
	w := request(h, "GET", "/api/roadmap-export", "")
	if w.Code != 400 {
		t.Fatalf("missing projectId: %d", w.Code)
	}
	w = request(h, "GET", "/api/roadmap-export?projectId=999", "")
	if w.Code != 404 {
		t.Fatalf("missing project: %d", w.Code)
	}
}

func TestRoadmapExportDocumentAndHeaders(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"A","description":""}`)
	var a RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &a)
	w = request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"B","description":""}`)
	var b RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &b)
	w = request(h, "PATCH", "/api/roadmap-nodes/"+itoa(b.ID)+"?projectId=1", `{"parentId":`+itoa(a.ID)+`,"canvasX":5,"canvasY":6}`)
	w = request(h, "PUT", "/api/roadmap-edges?projectId=1", `{"edges":[{"fromNodeId":`+itoa(a.ID)+`,"toNodeId":`+itoa(b.ID)+`}]}`)

	w = request(h, "GET", "/api/roadmap-export?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("export: %d %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content-type=%q", ct)
	}
	cd := w.Header().Get("Content-Disposition")
	if !strings.Contains(cd, `filename="roadmap-1-`) || !strings.Contains(cd, `.json"`) {
		t.Fatalf("disposition=%q", cd)
	}
	ymd := time.Now().UTC().Format("20060102")
	if !strings.Contains(cd, ymd) {
		t.Fatalf("utc date missing in %q", cd)
	}

	var doc DrawMyMapDocument
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != 3 || doc.LayoutMode != "manual" {
		t.Fatalf("meta %+v", doc)
	}
	if len(doc.Nodes) != 2 {
		t.Fatalf("nodes=%d", len(doc.Nodes))
	}
	if len(doc.Relations) != 1 {
		t.Fatalf("relations=%d", len(doc.Relations))
	}
	var child *DrawMyMapNode
	for i := range doc.Nodes {
		if doc.Nodes[i].ID == b.ID {
			child = &doc.Nodes[i]
			break
		}
	}
	if child == nil || child.ParentID == nil || *child.ParentID != a.ID {
		t.Fatalf("parent %+v", child)
	}
}

func TestRoadmapExportACLNoteHidesRestricted(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	hash, _ := HashPassword("x")
	r.users = append(r.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	r.putSession(Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)})

	if w := request(h, "POST", "/api/items", `{"title":"open","description":"","columnId":1}`); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	if w := request(h, "POST", "/api/items", `{"title":"secret-title","description":"","columnId":3}`); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	secret := r.cards[2]
	secret.ViewAccess = ViewAccessRestricted
	secret.EditAccess = EditAccessRestricted
	r.cards[2] = secret
	r.aclEntries[2] = ItemACL{ViewUserIDs: []int64{1}, EditUserIDs: []int64{1}}

	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"n","description":""}`)
	var node RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &node)
	if w := request(h, "PUT", "/api/roadmap-nodes/"+itoa(node.ID)+"/items?projectId=1", `{"itemNumbers":[1,2]}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}

	w = requestWithCookie(h, "GET", "/api/roadmap-export?projectId=1", "", "mem-sess")
	if w.Code != 200 {
		t.Fatalf("export: %d %s", w.Code, w.Body.String())
	}
	var doc DrawMyMapDocument
	_ = json.Unmarshal(w.Body.Bytes(), &doc)
	if len(doc.Nodes) != 1 {
		t.Fatalf("nodes=%d", len(doc.Nodes))
	}
	if strings.Contains(doc.Nodes[0].Note, "secret-title") {
		t.Fatalf("leaked note=%q", doc.Nodes[0].Note)
	}
	if !strings.Contains(doc.Nodes[0].Note, "open") {
		t.Fatalf("visible item missing: %q", doc.Nodes[0].Note)
	}
}