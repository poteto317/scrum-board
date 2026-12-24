package kanban

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRoadmapEmbedSanitizesStoredInvalidURL(t *testing.T) {
	r := fresh()
	r.drawMyMapEmbedURLs = map[int64]string{1: "https://evil.example/?q=/share/"}
	h := NewHandler(r)
	w := request(h, "GET", "/api/roadmap-embed?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("embed: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		EmbedURL *string `json:"embedUrl"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.EmbedURL != nil {
		t.Fatalf("want null for invalid stored URL got %q", *body.EmbedURL)
	}
}

func TestRoadmapEmbedUnsetNull(t *testing.T) {
	h := NewHandler(fresh())
	w := request(h, "GET", "/api/roadmap-embed?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("embed: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		EmbedURL *string `json:"embedUrl"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.EmbedURL != nil {
		t.Fatalf("want null embedUrl got %q", *body.EmbedURL)
	}
}

func TestRoadmapEmbedPublicRequiresLogin(t *testing.T) {
	r := fresh()
	const share = "https://draw-my-map.example/share/abc"
	r.drawMyMapEmbedURLs = map[int64]string{1: share}
	for i, p := range r.projects {
		if p.ID == 1 {
			p.RoadmapView = RoadmapViewPublic
			r.projects[i] = p
			break
		}
	}
	h := NewHandler(r)
	w := requestAnon(h, "GET", "/api/roadmap-embed?projectId=1", "")
	if w.Code != 401 || strings.Contains(w.Body.String(), share) {
		t.Fatalf("anon: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "GET", "/api/roadmap-embed?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("signed-in: %d %s", w.Code, w.Body)
	}
	var body struct {
		EmbedURL *string `json:"embedUrl"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.EmbedURL == nil || *body.EmbedURL != share {
		t.Fatalf("embedUrl=%v", body.EmbedURL)
	}
}

func TestProjectPatchDrawMyMapEmbedURLValidation(t *testing.T) {
	h := NewHandler(fresh())
	valid := "https://draw-my-map.example/share/map-1"
	w := request(h, "PATCH", "/api/projects/1", `{"drawMyMapEmbedUrl":"`+valid+`"}`)
	if w.Code != 200 {
		t.Fatalf("valid: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "GET", "/api/roadmap-embed?projectId=1", "")
	var body struct {
		EmbedURL *string `json:"embedUrl"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.EmbedURL == nil || *body.EmbedURL != valid {
		t.Fatalf("stored %v", body.EmbedURL)
	}

	for _, bad := range []string{
		`http://draw-my-map.example/share/x`,
		`https://draw-my-map.example/edit/x`,
		`https://evil.example/share/hijack`,
		`https://evil.example/?q=/share/`,
		`https://evil.example/#/share/x`,
		`https://draw-my-map@evil.example/share/x`,
		`https://draw-my-map.example/share/` + strings.Repeat("a", 2100),
		`not-a-url`,
	} {
		w = request(h, "PATCH", "/api/projects/1", `{"drawMyMapEmbedUrl":"`+bad+`"}`)
		if w.Code != 400 {
			t.Fatalf("%q: want 400 got %d", bad, w.Code)
		}
	}

	w = request(h, "PATCH", "/api/projects/1", `{"drawMyMapEmbedUrl":""}`)
	if w.Code != 200 {
		t.Fatalf("clear: %d", w.Code)
	}
	w = request(h, "GET", "/api/roadmap-embed?projectId=1", "")
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.EmbedURL != nil {
		t.Fatalf("after clear: %v", body.EmbedURL)
	}
}

func TestProjectPatchDrawMyMapEmbedURLRoadmapEdit(t *testing.T) {
	r := fresh()
	hash, _ := HashPassword("mem-pass")
	r.users = append(r.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	r.putSession(Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)})
	for i, p := range r.projects {
		if p.ID == 1 {
			p.RoadmapEdit = RoadmapEditAdmins
			r.projects[i] = p
			break
		}
	}
	h := NewHandler(r)
	w := requestWithCookie(h, "PATCH", "/api/projects/1", `{"drawMyMapEmbedUrl":"https://draw-my-map.example/share/x"}`, "mem-sess")
	if w.Code != 403 || !strings.Contains(w.Body.String(), msgEditForbidden) {
		t.Fatalf("member patch embed: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "PATCH", "/api/projects/1", `{"drawMyMapEmbedUrl":"https://draw-my-map.example/share/x"}`)
	if w.Code != 200 {
		t.Fatalf("admin patch embed: %d %s", w.Code, w.Body.String())
	}
}

func TestRoadmapNodesCRUDRemoved404(t *testing.T) {
	h := NewHandler(fresh())
	w := request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	if w.Code != 404 {
		t.Fatalf("nodes GET: %d", w.Code)
	}
	w = request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"x"}`)
	if w.Code != 404 {
		t.Fatalf("nodes POST: %d", w.Code)
	}
}
func TestRoadmapEmbedSanitizesDisallowedHost(t *testing.T) {
	r := fresh()
	r.drawMyMapEmbedURLs = map[int64]string{1: "https://evil.example/share/hijack"}
	h := NewHandler(r)
	w := request(h, "GET", "/api/roadmap-embed?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("embed: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		EmbedURL *string `json:"embedUrl"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.EmbedURL != nil {
		t.Fatalf("want null for disallowed host got %q", *body.EmbedURL)
	}
}
