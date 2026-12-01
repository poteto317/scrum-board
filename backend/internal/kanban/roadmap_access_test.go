package kanban

import (
	"testing"
	"time"
)

func TestRoadmapPublicViewAnonymousGET(t *testing.T) {
	r := fresh()
	for i, p := range r.projects {
		if p.ID == 1 {
			p.RoadmapView = RoadmapViewPublic
			r.projects[i] = p
			break
		}
	}
	h := NewHandler(r)
	w := requestAnon(h, "GET", "/api/roadmap-embed?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("public embed: %d %s", w.Code, w.Body.String())
	}
	w = requestAnon(h, "GET", "/api/roadmap-export?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("public export: %d", w.Code)
	}
}

func TestRoadmapMembersViewAnonymous401(t *testing.T) {
	h := NewHandler(fresh())
	for _, path := range []string{
		"/api/roadmap-embed?projectId=1",
		"/api/roadmap-export?projectId=1",
	} {
		w := requestAnon(h, "GET", path, "")
		if w.Code != 401 {
			t.Fatalf("%s: want 401 got %d", path, w.Code)
		}
	}
}

func TestProjectPatchRoadmapSettingsAdminOnly(t *testing.T) {
	r := fresh()
	hash, _ := HashPassword("mem-pass")
	r.users = append(r.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	r.putSession(Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)})
	h := NewHandler(r)
	w := requestWithCookie(h, "PATCH", "/api/projects/1", `{"roadmapView":"public"}`, "mem-sess")
	if w.Code != 403 {
		t.Fatalf("member patch roadmap: %d", w.Code)
	}
	w = request(h, "PATCH", "/api/projects/1", `{"roadmapView":"public"}`)
	if w.Code != 200 {
		t.Fatalf("admin patch: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "PATCH", "/api/projects/1", `{"roadmapView":"nope"}`)
	if w.Code != 400 {
		t.Fatalf("bad view: %d", w.Code)
	}
}
