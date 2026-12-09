package kanban

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestValidateRepositoryURL(t *testing.T) {
	if !validateRepositoryURL("") || !validateRepositoryURL("  ") {
		t.Fatal("empty clears")
	}
	if !isAllowedRepositoryURL("https://github.com/org/repo") {
		t.Fatal("github https")
	}
	if !isAllowedRepositoryURL("https://gitlab.example.com/g/r") {
		t.Fatal("non-github https host allowed")
	}
	for _, bad := range []string{
		"http://github.com/o/r",
		"HTTPS://github.com/o/r",
		"https://user:pass@github.com/o/r",
		"https://@github.com/o/r",
		"https:///evil.com",
		"https:/evil.com",
		"https:evil.com",
		"ftp://github.com/o/r",
		"not-a-url",
		"https://github.com/" + strings.Repeat("a", maxRepositoryURLLen),
	} {
		if isAllowedRepositoryURL(bad) {
			t.Fatalf("want reject %q", bad)
		}
	}
}

func assertRepositoryURLKey(t *testing.T, raw []byte, want string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	v, ok := m["repositoryUrl"]
	if !ok {
		t.Fatalf("repositoryUrl key missing in %s", raw)
	}
	if string(v) != want {
		t.Fatalf("repositoryUrl raw=%s want %s", v, want)
	}
}

func TestProjectPatchRepositoryURLAPI(t *testing.T) {
	h := NewHandler(fresh())
	valid := "https://github.com/poteto317/scrum-board"
	w := request(h, "PATCH", "/api/projects/1", `{"repositoryUrl":"`+valid+`"}`)
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	assertRepositoryURLKey(t, w.Body.Bytes(), `"`+valid+`"`)
	var p Project
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.RepositoryURL == nil || *p.RepositoryURL != valid {
		t.Fatalf("got %#v", p.RepositoryURL)
	}
	// list always includes the key (null or string)
	w = request(h, "GET", "/api/projects", "")
	if w.Code != 200 {
		t.Fatalf("list=%d", w.Code)
	}
	var list struct {
		Projects []json.RawMessage `json:"projects"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, raw := range list.Projects {
		var proj Project
		if err := json.Unmarshal(raw, &proj); err != nil {
			t.Fatal(err)
		}
		if proj.ID == 1 {
			found = true
			assertRepositoryURLKey(t, raw, `"`+valid+`"`)
			if proj.RepositoryURL == nil || *proj.RepositoryURL != valid {
				t.Fatalf("list repo %#v", proj.RepositoryURL)
			}
		}
	}
	if !found {
		t.Fatal("project 1 missing")
	}
	tooLong := "https://github.com/o/" + strings.Repeat("a", maxRepositoryURLLen)
	for _, bad := range []string{
		`{"repositoryUrl":"http://github.com/o/r"}`,
		`{"repositoryUrl":"https://u:p@github.com/o/r"}`,
		`{"repositoryUrl":"` + tooLong + `"}`,
	} {
		w = request(h, "PATCH", "/api/projects/1", bad)
		if w.Code != 400 {
			t.Fatalf("bad → %d body=%s", w.Code, w.Body.String())
		}
	}
	w = request(h, "PATCH", "/api/projects/1", `{"repositoryUrl":""}`)
	if w.Code != 200 {
		t.Fatalf("clear=%d", w.Code)
	}
	assertRepositoryURLKey(t, w.Body.Bytes(), "null")
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.RepositoryURL != nil {
		t.Fatalf("cleared want null, got %#v", p.RepositoryURL)
	}
}

func TestProjectPatchRepositoryURLMemberAllowed(t *testing.T) {
	r := fresh()
	hash, _ := HashPassword("mem-pass")
	r.users = append(r.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	r.putSession(Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)})
	h := NewHandler(r)
	w := requestWithCookie(h, "PATCH", "/api/projects/1", `{"repositoryUrl":"https://github.com/o/r"}`, "mem-sess")
	if w.Code != 200 {
		t.Fatalf("member patch repositoryUrl: %d %s", w.Code, w.Body.String())
	}
}

func TestProjectPatchRepositoryURLNullLeavesValue(t *testing.T) {
	h := NewHandler(fresh())
	valid := "https://github.com/org/repo"
	w := request(h, "PATCH", "/api/projects/1", `{"repositoryUrl":"`+valid+`"}`)
	if w.Code != 200 {
		t.Fatalf("set=%d %s", w.Code, w.Body.String())
	}
	w = request(h, "PATCH", "/api/projects/1", `{"repositoryUrl":null,"name":"メイン"}`)
	if w.Code != 200 {
		t.Fatalf("null patch=%d %s", w.Code, w.Body.String())
	}
	assertRepositoryURLKey(t, w.Body.Bytes(), `"`+valid+`"`)
	var p Project
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.RepositoryURL == nil || *p.RepositoryURL != valid {
		t.Fatalf("null must not clear, got %#v", p.RepositoryURL)
	}
}
