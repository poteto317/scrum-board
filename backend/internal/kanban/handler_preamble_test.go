package kanban

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The tests in this file call the handler methods without the router: withSessionAuth answers the
// same 401 first, so a request through NewHandler never reaches the check in the handler.

const (
	preambleLoginRequired = "ログインが必要です。"
	preambleForbidden     = "権限がありません。"
)

var preambleAdmin = User{ID: 1, LoginName: "admin", DisplayName: "admin", Role: RoleAdmin}

// preambleRequest has path values that are not ids, so a check that moves behind the parsing
// answers 400 instead. A nil user is a request without a login.
func preambleRequest(user *User, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for _, name := range []string{"id", "number", "cid", "pid", "iid", "projectId"} {
		r.SetPathValue(name, "x")
	}
	if user != nil {
		r = r.WithContext(withUser(r.Context(), *user))
	}
	return r
}

func assertPreambleReply(t *testing.T, w *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	body := strings.TrimSuffix(w.Body.String(), "\n")
	if want := `{"message":"` + message + `"}`; w.Code != status || body != want {
		t.Fatalf("reply = %d %s, want %d %s", w.Code, body, status, want)
	}
	if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
}

// projectCheckNotExpected fails a request that reaches the project check. It writes a body because
// the status no longer changes once a reply is written.
func projectCheckNotExpected(w http.ResponseWriter, _ *http.Request) (int64, bool) {
	w.WriteHeader(http.StatusTeapot)
	_, _ = io.WriteString(w, "project check reached")
	return 0, false
}

// failIfAllowed adds to the reply when a check that answered also lets its caller go on.
func failIfAllowed(w http.ResponseWriter, ok bool) {
	if ok {
		_, _ = io.WriteString(w, "allowed to go on")
	}
}

func TestHandlerLoginRequired(t *testing.T) {
	// No repository: these answer before they read anything.
	h := handler{}
	coverage := coverageHandler{requireProjectID: projectCheckNotExpected}
	codeLines := codeLineHandler{requireProjectID: projectCheckNotExpected}
	public := fresh()
	public.projects[0].RoadmapView = RoadmapViewPublic

	cases := []struct {
		name string
		call func(http.ResponseWriter, *http.Request)
	}{
		{"getAIUsage", h.getAIUsage},
		{"getAICredits", h.getAICredits},
		{"projectChatScope", func(w http.ResponseWriter, r *http.Request) {
			_, _, ok := h.projectChatScope(w, r)
			failIfAllowed(w, ok)
		}},
		{"updateProjectAIProposal", h.updateProjectAIProposal},
		{"getProjectAIChatImageContent", h.getProjectAIChatImageContent},
		{"me", h.me},
		{"listCodeLineRecords", codeLines.listCodeLineRecords},
		{"createCodeLineRecord", codeLines.createCodeLineRecord},
		{"deleteCodeLineRecord", codeLines.deleteCodeLineRecord},
		{"listCoverageRecords", coverage.listCoverageRecords},
		{"getCoverageRecord", coverage.getCoverageRecord},
		{"createCoverageRecord", coverage.createCoverageRecord},
		{"deleteCoverageRecord", coverage.deleteCoverageRecord},
		{"listPerfRecords", h.listPerfRecords},
		{"getPerfRecord", h.getPerfRecord},
		{"createPerfRecord", h.createPerfRecord},
		{"deletePerfRecord", h.deletePerfRecord},
		{"getWeeklyReport", h.getWeeklyReport},
		{"putWeeklyReport", h.putWeeklyReport},
		{"listWeeklyReportSuggestions", h.listWeeklyReportSuggestions},
		{"batchPRTitles", h.batchPRTitles},
		{"batchLinkPreviews", h.batchLinkPreviews},
		{"searchItems", h.searchItems},
		{"listUsers", h.listUsers},
		{"requireCommentModifyACL", func(w http.ResponseWriter, r *http.Request) {
			_, ok := h.requireCommentModifyACL(w, r, Item{ID: 1}, 1)
			failIfAllowed(w, ok)
		}},
		{"allowRoadmapView", func(w http.ResponseWriter, r *http.Request) {
			failIfAllowed(w, h.allowRoadmapView(w, r, Project{RoadmapView: RoadmapViewMembers}))
		}},
		{"requireRoadmapEdit", func(w http.ResponseWriter, r *http.Request) {
			failIfAllowed(w, handler{repo: public}.requireRoadmapEdit(w, r, 1))
		}},
		{"requireManage", func(w http.ResponseWriter, r *http.Request) {
			_, ok := handler{repo: fresh()}.requireManage(w, r, Item{ID: 1})
			failIfAllowed(w, ok)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c.call(w, preambleRequest(nil, "{"))
			assertPreambleReply(t, w, 401, preambleLoginRequired)
		})
	}
}

func TestHandlerAdminRequired(t *testing.T) {
	h := handler{}
	member := User{ID: 2, LoginName: "member", DisplayName: "member", Role: RoleMember}
	cases := []struct {
		name        string
		call        func(http.ResponseWriter, *http.Request)
		body        string
		contentType string
	}{
		{"createUser", h.createUser, "{", "application/json"},
		{"patchUser", h.patchUser, "{", "application/json"},
		{"putAICredits", h.putAICredits, "{", "text/plain"},
		{"updateBoardSettings", h.updateBoardSettings, `{"passwordMaxAgeDays":-1}`, "application/json"},
	}
	for _, c := range cases {
		for _, who := range []struct {
			name    string
			user    *User
			status  int
			message string
		}{
			{"anonymous", nil, 401, preambleLoginRequired},
			{"member", &member, 403, preambleForbidden},
		} {
			t.Run(c.name+"/"+who.name, func(t *testing.T) {
				r := preambleRequest(who.user, c.body)
				r.Header.Set("Content-Type", c.contentType)
				w := httptest.NewRecorder()
				c.call(w, r)
				assertPreambleReply(t, w, who.status, who.message)
			})
		}
	}
	t.Run("updateBoardSettings/no admin check without passwordMaxAgeDays", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.updateBoardSettings(w, preambleRequest(&member, `{"cardLayout":"x"}`))
		assertPreambleReply(t, w, 400, "cardLayout は pack または free を指定してください。")
	})
}

func TestPathIDFunctions(t *testing.T) {
	cases := []struct {
		name    string
		parse   func(http.ResponseWriter, *http.Request) (int64, bool)
		path    string
		message string
	}{
		{"id", id, "id", "アイテムIDが不正です。"},
		{"taskNumber", taskNumber, "number", "タスク番号が不正です。"},
		{"projectAIConversationPathID", projectAIConversationPathID, "cid", "会話IDが不正です。"},
		{"attachmentPathID", attachmentPathID, "id", "添付IDが不正です。"},
		{"commandTemplateID", commandTemplateID, "id", "テンプレートIDが不正です。"},
		{"commentPathID", commentPathID, "id", "コメントIDが不正です。"},
		{"coveragePathID", coveragePathID, "id", "カバレッジ記録IDが不正です。"},
		{"itemTemplatePathID", itemTemplatePathID, "id", "テンプレートIDが不正です。"},
		{"labelPathID", labelPathID, "id", "ラベルIDが不正です。"},
		{"perfPathID", perfPathID, "id", "計測記録IDが不正です。"},
		{"projectPathID", projectPathID, "id", "プロジェクトIDが不正です。"},
		{"recurringPathID", recurringPathID, "id", "繰り返しルールIDが不正です。"},
		{"sprintPathID", sprintPathID, "id", "スプリントIDが不正です。"},
		{"sprintWeeklyRulePathID", sprintWeeklyRulePathID, "id", "週次ルールIDが不正です。"},
	}
	// parse calls the function with value in the path name it is expected to read, and no other.
	parse := func(f func(http.ResponseWriter, *http.Request) (int64, bool), path, value string) (*httptest.ResponseRecorder, int64, bool) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue(path, value)
		w := httptest.NewRecorder()
		n, ok := f(w, r)
		return w, n, ok
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if w, n, ok := parse(c.parse, c.path, "5"); !ok || n != 5 || w.Body.Len() != 0 {
				t.Fatalf("5: (%d, %v) %s", n, ok, w.Body)
			}
			for _, value := range []string{"", "x", "0", "-1", "9223372036854775808"} {
				w, n, ok := parse(c.parse, c.path, value)
				if ok || n != 0 {
					t.Fatalf("%q: (%d, %v), want (0, false)", value, n, ok)
				}
				assertPreambleReply(t, w, 400, c.message)
			}
		})
	}
}

// The path ids that have no function of their own.
func TestHandlerInlinePathIDs(t *testing.T) {
	codeLines := codeLineHandler{requireProjectID: projectCheckNotExpected}
	// The project chat's routes read the project from {id} before their own path value.
	inProject := func(r *http.Request) { r.SetPathValue("id", "1") }
	cases := []struct {
		name    string
		call    func(http.ResponseWriter, *http.Request)
		user    *User
		setup   func(*http.Request)
		message string
	}{
		{"deleteCodeLineRecord", codeLines.deleteCodeLineRecord, &preambleAdmin, nil, "コード行数の記録IDが不正です。"},
		{"updateProjectAIProposal", handler{repo: fresh()}.updateProjectAIProposal, &preambleAdmin, inProject, "提案IDが不正です。"},
		{"getProjectAIChatImageContent", handler{repo: fresh()}.getProjectAIChatImageContent, &preambleAdmin, inProject, "IDが不正です。"},
		// No cookie: the id is read before the login check.
		{"createProjectAPIKey", handler{}.createProjectAPIKey, nil, nil, "プロジェクトIDが不正です。"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := preambleRequest(c.user, "{")
			if c.setup != nil {
				c.setup(r)
			}
			w := httptest.NewRecorder()
			c.call(w, r)
			assertPreambleReply(t, w, 400, c.message)
		})
	}
}
