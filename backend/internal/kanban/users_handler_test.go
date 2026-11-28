package kanban

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestUsersAPIListCreatePatch(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)

	w := request(h, "GET", "/api/users", "")
	if w.Code != 200 {
		t.Fatalf("list=%d %s", w.Code, w.Body)
	}
	var list []UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].LoginName != "admin" {
		t.Fatalf("list=%#v", list)
	}
	if strings.Contains(w.Body.String(), "passwordHash") || strings.Contains(w.Body.String(), "$2a$") {
		t.Fatal("list leaked password")
	}

	w = request(h, "POST", "/api/users", `{"loginName":"bob","password":"secret-bob","displayName":"Bob"}`)
	if w.Code != 201 {
		t.Fatalf("create=%d %s", w.Code, w.Body)
	}
	var bob UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &bob); err != nil {
		t.Fatal(err)
	}
	if bob.Role != RoleMember || bob.DisplayName != "Bob" {
		t.Fatalf("bob=%#v", bob)
	}

	w = request(h, "POST", "/api/users", `{"loginName":"bob","password":"secret-dup","displayName":"X"}`)
	if w.Code != 409 {
		t.Fatalf("dup=%d", w.Code)
	}
	w = request(h, "POST", "/api/users", `{"loginName":"","password":"x","displayName":"X"}`)
	if w.Code != 400 {
		t.Fatalf("missing=%d", w.Code)
	}
	w = request(h, "POST", "/api/users", `{"loginName":"short","password":"1234567","displayName":"S"}`)
	if w.Code != 400 {
		t.Fatalf("create short password=%d %s", w.Code, w.Body)
	}
	w = request(h, "POST", "/api/users", `{"loginName":"ok8","password":"12345678","displayName":"Ok"}`)
	if w.Code != 201 {
		t.Fatalf("create 8-char password=%d %s", w.Code, w.Body)
	}

	w = request(h, "PATCH", "/api/users/"+strconv.FormatInt(bob.ID, 10), `{"displayName":"Bobby","role":"admin"}`)
	if w.Code != 200 {
		t.Fatalf("patch=%d %s", w.Code, w.Body)
	}
	w = request(h, "PATCH", "/api/users/"+strconv.FormatInt(bob.ID, 10), `{"password":"1234567"}`)
	if w.Code != 400 {
		t.Fatalf("patch short password=%d %s", w.Code, w.Body)
	}
	w = request(h, "PATCH", "/api/users/"+strconv.FormatInt(bob.ID, 10), `{"password":"12345678"}`)
	if w.Code != 200 {
		t.Fatalf("patch 8-char password=%d %s", w.Code, w.Body)
	}
}

func TestUsersAPIAdminGuards(t *testing.T) {
	repo := fresh()
	member, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "mem", Password: "password1", DisplayName: "Mem", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := repo.CreateSession(t.Context(), member.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo)

	w := requestWithCookie(h, "POST", "/api/users", `{"loginName":"x","password":"password1","displayName":"X"}`, sess.ID)
	if w.Code != 403 {
		t.Fatalf("member create=%d", w.Code)
	}
	w = requestWithCookie(h, "PATCH", "/api/users/1", `{"displayName":"A"}`, sess.ID)
	if w.Code != 403 {
		t.Fatalf("member patch=%d", w.Code)
	}

	w = request(h, "PATCH", "/api/users/1", `{"disabled":true}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), msgSelfDisable) {
		t.Fatalf("self disable=%d %s", w.Code, w.Body)
	}

	w = request(h, "PATCH", "/api/users/1", `{"role":"member"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), msgLastAdmin) {
		t.Fatalf("last admin demote=%d %s", w.Code, w.Body)
	}

	admin2, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "a2", Password: "password1", DisplayName: "A2", Role: RoleAdmin,
	})
	if err != nil {
		t.Fatal(err)
	}
	dis := true
	if _, err := repo.UpdateUser(t.Context(), admin2.ID, UserPatch{Disabled: &dis}, 1); err != nil {
		t.Fatal(err)
	}
	w = request(h, "PATCH", "/api/users/1", `{"role":"member"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), msgLastAdmin) {
		t.Fatalf("last admin demote after other disabled=%d %s", w.Code, w.Body)
	}
}

func TestUsersAPIRejectPasswordEqualsEdgeBasic(t *testing.T) {
	const edgePass = "edge-basic-1" // >= MinPasswordLength so length check does not mask (L-174)
	t.Setenv("AUTH_PASSWORD", edgePass)

	repo := fresh()
	h := NewHandler(repo)

	w := request(h, "POST", "/api/users", `{"loginName":"edge-user","password":"edge-basic-1","displayName":"Edge"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), msgPasswordEqualsEdgeBasic) {
		t.Fatalf("create same as AUTH_PASSWORD: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), edgePass) {
		t.Fatal("create error leaked password")
	}

	_, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "edge-user", Password: edgePass, DisplayName: "Edge", Role: RoleMember,
	})
	if !errors.Is(err, ErrPasswordEqualsEdgeBasic) {
		t.Fatalf("repo CreateUser same: %v", err)
	}

	w = request(h, "POST", "/api/users", `{"loginName":"ok-user","password":"other-pass-1","displayName":"Ok"}`)
	if w.Code != 201 {
		t.Fatalf("create different password: %d %s", w.Code, w.Body)
	}
	var created UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	w = request(h, "PATCH", "/api/users/"+strconv.FormatInt(created.ID, 10), `{"password":"edge-basic-1"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), msgPasswordEqualsEdgeBasic) {
		t.Fatalf("patch same as AUTH_PASSWORD: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), edgePass) {
		t.Fatal("patch error leaked password")
	}

	pass := edgePass
	_, err = repo.UpdateUser(t.Context(), created.ID, UserPatch{Password: &pass}, 1)
	if !errors.Is(err, ErrPasswordEqualsEdgeBasic) {
		t.Fatalf("repo UpdateUser same: %v", err)
	}

	w = request(h, "PATCH", "/api/users/"+strconv.FormatInt(created.ID, 10), `{"password":"changed-ok1"}`)
	if w.Code != 200 {
		t.Fatalf("patch different password: %d %s", w.Code, w.Body)
	}
}

func TestUsersAPIAllowWhenAuthPasswordEmpty(t *testing.T) {
	t.Setenv("AUTH_PASSWORD", "")
	repo := fresh()
	h := NewHandler(repo)

	w := request(h, "POST", "/api/users", `{"loginName":"empty-edge","password":"any-pass-1","displayName":"E"}`)
	if w.Code != 201 {
		t.Fatalf("create with empty AUTH_PASSWORD: %d %s", w.Code, w.Body)
	}
}

func TestUsersAPIRejectWhitespaceEqualsEdgeBasic(t *testing.T) {
	const edgePass = "        " // 8 spaces; no Trim (L-174 / seed parity)
	t.Setenv("AUTH_PASSWORD", edgePass)
	repo := fresh()
	h := NewHandler(repo)

	w := request(h, "POST", "/api/users", `{"loginName":"ws-user","password":"        ","displayName":"WS"}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), msgPasswordEqualsEdgeBasic) {
		t.Fatalf("create whitespace equals AUTH_PASSWORD: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), edgePass) {
		t.Fatal("create error leaked password")
	}

	w = request(h, "POST", "/api/users", `{"loginName":"ws-ok","password":"other-pass","displayName":"Ok"}`)
	if w.Code != 201 {
		t.Fatalf("create other: %d %s", w.Code, w.Body)
	}
	var created UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	w = request(h, "PATCH", "/api/users/"+strconv.FormatInt(created.ID, 10), `{"password":"        "}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), msgPasswordEqualsEdgeBasic) {
		t.Fatalf("patch whitespace equals AUTH_PASSWORD: %d %s", w.Code, w.Body)
	}
}

func TestValidatePasswordAssignment(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name string
		pass string
		env  map[string]string
		want error
	}{
		{"ok different", "user-pass1", map[string]string{"AUTH_PASSWORD": "edge-pass1"}, nil},
		{"ok empty edge", "user-pass1", map[string]string{"AUTH_PASSWORD": ""}, nil},
		{"reject equal", "edge-pass1", map[string]string{"AUTH_PASSWORD": "edge-pass1"}, ErrPasswordEqualsEdgeBasic},
		{"reject short before edge", "short", map[string]string{"AUTH_PASSWORD": "short"}, ErrInvalidUserInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validatePasswordAssignment(tc.pass, env(tc.env))
			if tc.want == nil {
				if err != nil {
					t.Fatalf("got %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v want %v", err, tc.want)
			}
		})
	}
}
