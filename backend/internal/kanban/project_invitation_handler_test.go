package kanban

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const invitationsPath = "/api/projects/2/invitations"

// The answer, headers included, must not tell whether anyone has the login name.
func TestInvitingTellsNothingAboutTheLoginName(t *testing.T) {
	t.Parallel()
	now := signUpTestNow
	answer := func(name string, again bool) string {
		m, h, _ := memberFixture(t, WithClock(func() time.Time { return now }))
		m.putSession(Session{ID: "c", UserID: 2, ExpiresAt: now.Add(time.Hour)})
		m.nextUserID = 50
		trial, err := m.StartTrial(t.Context(), "a", AccountQuota{5, 5}, now)
		if err != nil {
			t.Fatal(err)
		}
		m.users = append(m.users, User{ID: 90, LoginName: "disabled", Role: RoleMember, Disabled: true})
		if name == "trial" {
			name = trial.LoginName
		}
		send := func() *httptest.ResponseRecorder {
			return requestWithCookie(h, "POST", invitationsPath, `{"loginName":"`+name+`"}`, "c")
		}
		res := send()
		if again {
			res = send()
		}
		list := requestWithCookie(h, "GET", invitationsPath, "", "c")
		return strings.ReplaceAll(fmt.Sprint(res.Code, res.Header(), res.Body, list.Code, list.Header(), list.Body), name, "NAME")
	}
	for again, code := range map[bool]string{false: "201", true: "200"} {
		want := answer("nobody", again)
		inv := `{"id":1,"loginName":"NAME","expiresAt":"2027-01-07T03:00:00Z"}`
		if !strings.HasPrefix(want, code) || !strings.Contains(want, inv) || !strings.Contains(want, `{"invitations":[`+inv+`]}`) {
			t.Fatalf("answer = %s", want)
		}
		for _, name := range []string{"stranger", "admin", "disabled", "trial"} {
			if got := answer(name, again); got != want {
				t.Errorf("%s (again: %v) =\n%s\nwant\n%s", name, again, got, want)
			}
		}
	}
}

func TestProjectInvitationsAPI(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("あ", 80)
	for _, tc := range []struct {
		name         string
		as           int64
		method, path string
		body         string
		want         int
		wantBody     string // contained in the answer
	}{
		{"creator invites", 2, "POST", "", `{"loginName":" new "}`, 201, `"loginName":"new"`},
		{"admin invites", 1, "POST", "", `{"loginName":"new"}`, 201, ""},
		{"member invites", 3, "POST", "", `{"loginName":"new"}`, 403, msgMemberManageForbidden},
		{"stranger invites", 4, "POST", "", `{"loginName":"new"}`, 404, "プロジェクトが見つかりません。"},
		{"a member already", 2, "POST", "", `{"loginName":"member"}`, 409, `{"code":"already_member","message":"既に参加者です。"}`},
		{"longest name", 2, "POST", "", `{"loginName":"` + long + `"}`, 201, long},
		{"too long", 2, "POST", "", `{"loginName":"` + long + `い"}`, 400, "招待する人のログイン名を、80文字以内で入力してください。"},
		{"empty", 2, "POST", "", `{"loginName":" "}`, 400, ""},
		{"line break", 2, "POST", "", `{"loginName":"a\nb"}`, 400, ""},
		{"unknown field", 2, "POST", "", `{"loginName":"new","userId":4}`, 400, ""},
		{"creator lists", 2, "GET", "", "", 200, `"loginName":"stranger"`},
		{"admin lists", 1, "GET", "", "", 200, `"loginName":"stranger"`},
		{"member lists", 3, "GET", "", "", 403, msgMemberManageForbidden},
		{"stranger lists", 4, "GET", "", "", 404, ""},
		{"creator cancels", 2, "DELETE", "/1", "", 204, ""},
		{"admin cancels", 1, "DELETE", "/1", "", 204, ""},
		{"member cancels", 3, "DELETE", "/1", "", 403, msgMemberManageForbidden},
		{"stranger cancels", 4, "DELETE", "/1", "", 404, ""},
		{"nothing to cancel", 2, "DELETE", "/99", "", 404, msgInvitationNotFound},
		{"no id", 2, "DELETE", "/x", "", 400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, h, sessions := memberFixture(t)
			if res := requestWithCookie(h, "POST", invitationsPath, `{"loginName":"stranger"}`, sessions[2]); res.Code != 201 {
				t.Fatal(res.Code, res.Body)
			}
			res := requestWithCookie(h, tc.method, invitationsPath+tc.path, tc.body, sessions[tc.as])
			if res.Code != tc.want || !strings.Contains(res.Body.String(), tc.wantBody) {
				t.Errorf("= %d %s, want %d %s", res.Code, res.Body, tc.want, tc.wantBody)
			}
			left := map[int]int{201: 2, 204: 0}
			if want, ok := left[res.Code]; !ok && len(m.invitations) != 1 || ok && len(m.invitations) != want {
				t.Errorf("invitations = %+v", m.invitations)
			}
			if len(m.members[4]) != 0 {
				t.Error("the stranger is a member without having accepted")
			}
		})
	}
}

func TestInvitationLimitAPI(t *testing.T) {
	t.Parallel()
	_, h, sessions := memberFixture(t)
	var res *httptest.ResponseRecorder
	for i := range maxProjectInvitations + 1 {
		res = requestWithCookie(h, "POST", invitationsPath, fmt.Sprintf(`{"loginName":"n%d"}`, i), sessions[2])
	}
	if want := `{"code":"invitation_limit","message":"招待中は 20 件までです。使わない招待を取り消してください。"}`; res.Code != 409 || strings.TrimSpace(res.Body.String()) != want {
		t.Errorf("= %d %s, want 409 %s", res.Code, res.Body, want)
	}
}

func TestAnsweringInvitations(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) (*memoryRepo, http.Handler, map[int64]string) {
		m, h, sessions := memberFixture(t)
		requestWithCookie(h, "POST", invitationsPath, `{"loginName":"stranger"}`, sessions[2])
		return m, h, sessions
	}
	received := func(t *testing.T, h http.Handler, session string) []map[string]any {
		t.Helper()
		res := requestWithCookie(h, "GET", "/api/invitations", "", session)
		var body struct{ Invitations []map[string]any }
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || res.Code != 200 || body.Invitations == nil {
			t.Fatalf("= %d %s %v", res.Code, res.Body, err)
		}
		return body.Invitations
	}
	t.Run("what the invited person sees", func(t *testing.T) {
		t.Parallel()
		_, h, sessions := setup(t)
		list := received(t, h, sessions[4])
		if len(list) != 1 {
			t.Fatalf("list = %v", list)
		}
		delete(list[0], "expiresAt")
		if got, want := fmt.Sprint(list[0]), "map[id:1 invitedBy:map[displayName:CREATOR loginName:creator] projectName:shared]"; got != want {
			t.Errorf("= %s, want %s", got, want)
		}
		for _, user := range []int64{1, 2, 3} {
			if list := received(t, h, sessions[user]); len(list) != 0 {
				t.Errorf("user %d received %v", user, list)
			}
		}
		if res := requestWithCookie(h, "GET", "/api/projects/2", "", sessions[4]); res.Code == 200 {
			t.Error("the invited person can read the project before accepting")
		}
	})
	t.Run("accept", func(t *testing.T) {
		t.Parallel()
		m, h, sessions := setup(t)
		res := requestWithCookie(h, "POST", "/api/invitations/1/accept", "", sessions[4])
		if res.Code != 200 || strings.TrimSpace(res.Body.String()) != `{"projectId":2}` || fmt.Sprint(m.members[4]) != "[2]" {
			t.Errorf("= %d %s, member of %v", res.Code, res.Body, m.members[4])
		}
	})
	t.Run("decline", func(t *testing.T) {
		t.Parallel()
		m, h, sessions := setup(t)
		before := requestWithCookie(h, "GET", invitationsPath, "", sessions[2]).Body.String()
		if res := requestWithCookie(h, "POST", "/api/invitations/1/decline", "", sessions[4]); res.Code != 204 || len(m.members[4]) != 0 {
			t.Errorf("= %d %s, member of %v", res.Code, res.Body, m.members[4])
		}
		if list := received(t, h, sessions[4]); len(list) != 0 {
			t.Errorf("still shows %v", list)
		}
		if after := requestWithCookie(h, "GET", invitationsPath, "", sessions[2]).Body.String(); after != before {
			t.Errorf("the creator sees %s, saw %s", after, before)
		}
	})
	t.Run("not theirs", func(t *testing.T) {
		t.Parallel()
		m, h, sessions := setup(t)
		for _, path := range []string{"/api/invitations/1/accept", "/api/invitations/1/decline", "/api/invitations/99/accept", "/api/invitations/99/decline"} {
			res := requestWithCookie(h, "POST", path, "", sessions[3])
			if want := `{"message":"招待が見つかりません。期限が切れたか、取り消されました。"}`; res.Code != 404 || strings.TrimSpace(res.Body.String()) != want {
				t.Errorf("%s = %d %s, want 404 %s", path, res.Code, res.Body, want)
			}
		}
		if m.invitations[0].declined || len(received(t, h, sessions[4])) != 1 {
			t.Error("someone else changed the invitation")
		}
	})
	t.Run("bad id", func(t *testing.T) {
		t.Parallel()
		_, h, sessions := setup(t)
		for _, answer := range []string{"accept", "decline"} {
			if res := requestWithCookie(h, "POST", "/api/invitations/x/"+answer, "", sessions[4]); res.Code != 400 {
				t.Errorf("%s = %d %s", answer, res.Code, res.Body)
			}
		}
	})
}

func TestInvitationsAreAudited(t *testing.T) { // not parallel: it replaces the default logger
	_, h, sessions := memberFixture(t)
	log := withAuditLog(t)
	invite := func(name string) {
		requestWithCookie(h, "POST", invitationsPath, `{"loginName":"`+name+`"}`, sessions[2])
	}
	invite("stranger")
	invite("stranger") // changes nothing
	invite("my-secret-password")
	requestWithCookie(h, "POST", "/api/invitations/1/decline", "", sessions[4])
	requestWithCookie(h, "DELETE", invitationsPath+"/1", "", sessions[2])
	requestWithCookie(h, "DELETE", invitationsPath+"/1", "", sessions[2])
	invite("stranger")
	requestWithCookie(h, "POST", "/api/invitations/3/accept", "", sessions[4])
	requestWithCookie(h, "POST", "/api/invitations/3/accept", "", sessions[4])
	var got []string
	for _, line := range strings.Split(strings.TrimSpace(log.String()), "\n") {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprint(e["event"], " ", e["outcome"], " by ", e["actor_user_id"], " in ", e["project_id"], " #", e["invitation_id"], " for ", e["target_user_id"]))
	}
	want := `project.member.invite success by 2 in 2 #1 for 4
project.member.invite success by 2 in 2 #2 for 0
project.member.invite_decline success by 4 in 2 #1 for <nil>
project.member.invite_cancel success by 2 in 2 #1 for <nil>
project.member.invite success by 2 in 2 #3 for 4
project.member.invite_accept success by 4 in 2 #3 for <nil>`
	if strings.Join(got, "\n") != want {
		t.Errorf("audit log =\n%s\nwant\n%s", strings.Join(got, "\n"), want)
	}
	if strings.Contains(log.String(), "my-secret-password") {
		t.Error("the typed name is in the log")
	}
}
