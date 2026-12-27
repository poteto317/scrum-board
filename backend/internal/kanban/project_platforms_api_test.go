package kanban

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestProjectPlatformsAPI(t *testing.T) {
	_, h, sessions := memberFixture(t)
	const path = "/api/projects/2"
	patch := func(as int64, body string, status int) Project {
		t.Helper()
		w := requestWithCookie(h, "PATCH", path, body, sessions[as])
		if w.Code != status {
			t.Fatalf("user %d PATCH %s: got %d %s, want %d", as, body, w.Code, w.Body.String(), status)
		}
		var p Project
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}

	want := []string{"Web", "Android", "iOS", "iPadOS", "Windows", "Mac", "Linux"}
	p := patch(2, `{"platforms":["Linux","Mac","Windows","iPadOS","iOS","Android","Web"]}`, 200)
	if !slices.Equal(p.Platforms, want) || !p.CanManage {
		t.Fatalf("creator update: %+v", p)
	}
	patch(3, `{"name":"changed","platforms":[]}`, 403)
	patch(4, `{"platforms":["Web"]}`, 404)
	for _, bad := range []string{`["FreeBSD"]`, `["Linux","Linux"]`, `["Web","Web"]`, `"iOS"`, `[null]`, `[1]`} {
		patch(1, `{"name":"changed","platforms":`+bad+`}`, 400)
	}
	patch(1, `{"platforms":null}`, 400)

	w := requestWithCookie(h, "GET", "/api/projects", "", sessions[3])
	var list struct {
		Projects []Project `json:"projects"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Projects) != 1 {
		t.Fatalf("member list: %s, %v", w.Body.String(), err)
	}
	shared := list.Projects[0]
	if shared.ID != 2 || shared.CanManage || shared.Name != "shared" || !slices.Equal(shared.Platforms, want) {
		t.Fatalf("member view after rejected updates: %+v", shared)
	}
	for _, body := range []string{`{"name":"updated"}`, `{"name":"renamed","platforms":null}`} {
		if p := patch(3, body, 200); !slices.Equal(p.Platforms, want) {
			t.Fatalf("platforms lost: %+v", p)
		}
	}
	if p := patch(1, `{"platforms":[]}`, 200); p.Platforms == nil || len(p.Platforms) != 0 {
		t.Fatalf("admin clear: %+v", p)
	}
}

func TestProjectPlatformsDefaultToEmptyArray(t *testing.T) {
	h := NewHandler(fresh())
	w := request(h, "POST", "/api/projects", `{"name":"new"}`)
	var created Project
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &created) != nil || created.Platforms == nil || len(created.Platforms) != 0 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "GET", "/api/projects", "")
	var list struct {
		Projects []Project `json:"projects"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Projects) < 2 {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	for _, project := range list.Projects {
		if project.Platforms == nil || len(project.Platforms) != 0 {
			t.Fatalf("default platforms: %+v", project)
		}
	}
}
