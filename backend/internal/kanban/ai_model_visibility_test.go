package kanban

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestChatModelVisibility(t *testing.T) {
	fixture := newToolFixture(t)
	repo := fixture.repo
	c := &fakeProjectChatter{fn: answers("claude answer", 1, 1)}
	o := &fakeProjectChatter{fn: answers("openai answer", 1, 1)}
	store := &testKeyStore{value: "sk-sample-only"}
	h := NewHandler(repo, WithProjectChatModels(claudeModel(c)), WithOpenAIKeyStore(store, func(string) []ProjectChatModel { return []ProjectChatModel{openAIModel(o)} }))
	const path = "/api/ai/chat-models"
	const claude = `{"provider":"claude","model":"claude-test","visible":false}`
	const open = `{"provider":"openai","model":"gpt-test","visible":true}`
	const data = `{"expectedUserId":1,"models":[` + claude + "," + open + "]}"
	put := func(body string, want int) {
		t.Helper()
		w := request(h, "PUT", path, body)
		if w.Code != want || (want == 409 && !strings.Contains(w.Body.String(), "読み直")) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	check := func(session string, want, all int) {
		t.Helper()
		w := requestWithCookie(h, "GET", "/api/ai/credits", "", session)
		var body struct{ ChatModels, AvailableChatModels []AIChatModelView }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.ChatModels) != want || len(body.AvailableChatModels) != all {
			t.Fatal(w.Code, w.Body)
		}
	}
	check(HandlerTestSessionID, 2, 2)
	if w := requestWithCookie(h, "PUT", path, data, "member-session"); w.Code != 409 {
		t.Fatal(w.Code, w.Body)
	}
	check("member-session", 2, 2)
	memberData := strings.Replace(data, `"expectedUserId":1`, fmt.Sprintf(`"expectedUserId":%d`, fixture.member.ID), 1)
	if w := requestWithCookie(h, "PUT", path, memberData, "member-session"); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	check("member-session", 1, 2)
	check(HandlerTestSessionID, 2, 2)
	put(data, 204)
	check(HandlerTestSessionID, 1, 2)
	check("member-session", 1, 2)
	put(strings.Replace(data, "true", "false", 1), 400)
	put(strings.Replace(data, open, claude, 1), 400)
	put(strings.Replace(data, `,"visible":false`, "", 1), 400)
	put(strings.Replace(data, "gpt-test", "unknown", 1), 409)
	put(`{"expectedUserId":1,"models":[`+open+"]}", 409)
	check(HandlerTestSessionID, 1, 2)
	send := func(extra string, code int) {
		t.Helper()
		w := request(h, "POST", projectChatPath(1), `{"message":"q"`+extra+"}")
		if w.Code != code {
			t.Fatal(w.Code, w.Body)
		}
	}
	send(`,"provider":"claude","model":"claude-test"`, 400)
	send(`,"provider":"claude"`, 503)
	send("", 200)
	if c.callCount() != 0 || o.callCount() != 1 {
		t.Fatal("wrong destination")
	}
	store.value = ""
	check(HandlerTestSessionID, 0, 1)
	send("", 503)
	if c.callCount() != 0 || o.callCount() != 1 {
		t.Fatal("called hidden model")
	}
	store.value = "sk-sample-only"
	put(strings.Replace(data, "false", "true", 1), 204)
	check("member-session", 1, 2)
	check(HandlerTestSessionID, 2, 2)
	send(`,"provider":"claude"`, 200)
	if c.callCount() != 1 {
		t.Fatal("not restored")
	}
	put(strings.Replace(strings.Replace(data, "true", "false", 1), "false", "true", 1), 204)
	store.value = ""
	put(`{"expectedUserId":1,"models":[`+strings.Replace(claude, "false", "true", 1)+"]}", 204)
	store.value = "sk-sample-only"
	check(HandlerTestSessionID, 1, 2)
}
