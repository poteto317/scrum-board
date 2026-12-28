package kanban

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// trialAllowedRoutes are the routes a trial may use. A new route fails TestEveryRouteIsDecidedForTrials
// until it is here or in trialForbiddenRoutes. Allow only what stays within the trial's own projects.
var trialAllowedRoutes = []string{
	"GET /api/auth/me",
	"GET /api/weekly-reports",
	"POST /api/auth/logout-all",
	"PUT /api/weekly-reports",
	"GET /api/ai/credits",
	"PUT /api/ai/chat-models",
	"GET /api/command-template-defaults",
	"GET /api/command-templates",
	"GET /api/users",
	"POST /api/items/proofread",
	"POST /api/link-previews",
	"PUT /api/columns/order",
	"DELETE /api/code-line-records/{id}",
	"DELETE /api/coverage-records/{id}",
	"DELETE /api/items/by-number/{number}/ai-chat",
	"DELETE /api/items/by-number/{number}/attachments/{id}",
	"DELETE /api/items/by-number/{number}/comments/{id}",
	"DELETE /api/items/{id}",
	"DELETE /api/labels/{id}",
	"DELETE /api/perf-records/{id}",
	"DELETE /api/projects/{id}",
	"DELETE /api/projects/{id}/ai-chat",
	"DELETE /api/projects/{id}/ai-conversations/{cid}",
	"DELETE /api/recurring-rules/{id}",
	"DELETE /api/sprints/{id}",
	"DELETE /api/trash/{id}",
	"GET /api/archive",
	"GET /api/backlog",
	"GET /api/board",
	"GET /api/code-line-records",
	"GET /api/coverage-records",
	"GET /api/coverage-records/{id}",
	"GET /api/header-menu",
	"GET /api/item-templates",
	"GET /api/item-titles",
	"GET /api/items/by-number/{number}",
	"GET /api/items/by-number/{number}/ai-chat",
	"GET /api/items/by-number/{number}/attachments",
	"GET /api/items/by-number/{number}/attachments/{id}/content",
	"GET /api/items/by-number/{number}/command-templates",
	"GET /api/items/by-number/{number}/comments",
	"GET /api/items/by-number/{number}/history",
	"GET /api/items/{id}",
	"GET /api/labels",
	"GET /api/board/meta",
	"GET /api/list-filter",
	"GET /api/perf-records",
	"GET /api/perf-records/{id}",
	"GET /api/projects",
	"GET /api/projects/{id}/ai-chat",
	"GET /api/projects/{id}/members",
	"GET /api/projects/{id}/ai-chat-images/{iid}/content",
	"GET /api/projects/{id}/ai-conversations",
	"GET /api/projects/{id}/ai-conversations/{cid}",
	"GET /api/recurring-rules",
	"GET /api/roadmap-embed",
	"GET /api/roadmap-export",
	"GET /api/sprint-weekly-rules",
	"GET /api/sprints",
	"GET /api/sprints/{id}",
	"GET /api/todo-count",
	"GET /api/trash",
	"GET /api/weekly-reports/suggestions",
	"PATCH /api/board/settings",
	"PATCH /api/items/by-number/{number}/assignee",
	"PATCH /api/items/by-number/{number}/comments/{id}",
	"PATCH /api/items/by-number/{number}/status",
	"PATCH /api/items/{id}",
	"PATCH /api/items/{id}/acl",
	"PATCH /api/labels/{id}",
	"PATCH /api/projects/{id}",
	"PATCH /api/projects/{id}/ai-proposals/{pid}",
	"PATCH /api/recurring-rules/{id}",
	"PATCH /api/sprint-weekly-rules/{id}",
	"PATCH /api/sprints/{id}",
	"POST /api/code-line-records",
	"POST /api/coverage-records",
	"POST /api/item-search",
	"POST /api/items",
	"POST /api/items/by-number/{number}/ai-chat",
	"POST /api/items/by-number/{number}/comments",
	"POST /api/items/refined",
	"POST /api/items/{id}/restore",
	"POST /api/items/{id}/unarchive",
	"POST /api/labels",
	"POST /api/perf-records",
	"POST /api/pr-titles",
	"POST /api/projects",
	"POST /api/projects/{id}/ai-chat",
	"POST /api/recurring-rules",
	"POST /api/sprints",
	"POST /api/sprints/{id}/activate",
	"POST /api/sprints/{id}/complete",
	"PUT /api/backlog/order",
	"PUT /api/header-menu",
	"PUT /api/items/order",
	"POST /api/columns",
	"PUT /api/list-filter",
	"PUT /api/projects/order",
	"PUT /api/projects/{id}/hidden",
	"GET /api/projects/{id}/tech-doc",
	"PUT /api/projects/{id}/tech-doc",
	"PUT /api/sprints/{id}/items",
}

func TestTrialRouteLists(t *testing.T) {
	// From the design, so that taking one out of the code is noticed.
	forbidden := []string{
		"POST /api/projects/{id}/members", "DELETE /api/projects/{id}/members/{userId}",
		"GET /api/projects/{id}/invitations", "POST /api/projects/{id}/invitations", "DELETE /api/projects/{id}/invitations/{invitationId}",
		"GET /api/invitations", "POST /api/invitations/{id}/accept", "POST /api/invitations/{id}/decline",
		"GET /api/users/me/api-keys", "POST /api/users/me/api-keys", "POST /api/users/me/api-keys/projects/{projectId}", "DELETE /api/users/me/api-keys/{id}",
		"GET /api/users/me/google", "POST /api/users/me/google",
		"GET /api/users/me/github", "POST /api/users/me/github/start",
		"GET /api/users/me/apple", "POST /api/users/me/apple/start",
		"GET /api/users/me/x", "POST /api/users/me/x/start",
		"POST /api/auth/change-password",
		"POST /api/items/by-number/{number}/attachments", "POST /api/items/by-number/{number}/attachments/from-ai-chat-images", "POST /api/projects/{id}/ai-chat-images",
		"PUT /api/items/by-number/{number}/command-templates",
	}
	uncounted := []string{"POST /api/auth/logout-all", "POST /api/item-search", "POST /api/link-previews", "POST /api/pr-titles"}
	for name, lists := range map[string][2][]string{"forbidden": {trialForbiddenRoutes, forbidden}, "uncounted": {trialUncountedRoutes, uncounted}} {
		got, want := slices.Sorted(slices.Values(lists[0])), slices.Sorted(slices.Values(lists[1]))
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
}

func TestEveryRouteIsDecidedForTrials(t *testing.T) {
	decided := map[string]int{}
	for _, p := range slices.Concat(trialAllowedRoutes, trialForbiddenRoutes) {
		decided[p]++
	}
	for _, access := range []routeAccess{routeSelf, routeShared, routeProject} {
		for _, p := range routeAccessTable[access] {
			if decided[p] != 1 {
				t.Errorf("%s is in %d of trialAllowedRoutes and trialForbiddenRoutes, want 1", p, decided[p])
			}
			delete(decided, p)
		}
	}
	for p := range decided {
		t.Errorf("%s is no route of a user", p)
	}
}

// asTrial turns a user of m into a trial that started at start.
func asTrial(m *memoryRepo, id int64, start time.Time) *memoryTrial {
	i := slices.IndexFunc(m.users, func(u User) bool { return u.ID == id })
	trial := newTrial(start)
	m.users[i].Trial = &trial
	if m.trials == nil {
		m.trials = map[int64]*memoryTrial{}
	}
	m.trials[id] = &memoryTrial{}
	return m.trials[id]
}

func sendPattern(h http.Handler, pattern, session string) *httptest.ResponseRecorder {
	method, path, _ := strings.Cut(pattern, " ")
	for _, name := range []string{"{id}", "{number}", "{userId}", "{cid}", "{pid}", "{iid}", "{projectId}"} {
		path = strings.ReplaceAll(path, name, "1")
	}
	return requestWithCookie(h, method, path, `{}`, session)
}

func TestTrialGateOnEveryRoute(t *testing.T) {
	m := trialRepo()
	session := memberSession(t, m)
	trial := asTrial(m, 2, time.Now())
	h := openTrials(m)
	for _, p := range trialForbiddenRoutes {
		before := outsiderState(m)
		wantCode(t, sendPattern(h, p, session), 403, "trial_forbidden")
		for name, was := range before {
			if now := outsiderState(m)[name]; now != was {
				t.Errorf("%s changed %s", p, name)
			}
		}
	}
	for _, p := range trialAllowedRoutes {
		trial.writes = 0
		m.putSession(Session{ID: session, UserID: 2, ExpiresAt: time.Now().Add(time.Hour)}) // logout-all ends it
		w := sendPattern(h, p, session)
		if w.Code == 401 || strings.Contains(w.Body.String(), `"trial_`) {
			t.Errorf("%s: %d %s", p, w.Code, w.Body)
		}
		want := 1
		if strings.HasPrefix(p, "GET ") || slices.Contains(trialUncountedRoutes, p) {
			want = 0
		}
		if trial.writes != want {
			t.Errorf("%s counts as %d writes, want %d", p, trial.writes, want)
		}
	}
	// A member who is no trial is not stopped by the gate.
	m.users[1].Trial = nil
	for _, p := range trialForbiddenRoutes {
		if w := sendPattern(h, p, session); strings.Contains(w.Body.String(), "trial_forbidden") {
			t.Errorf("%s stops a member", p)
		}
	}
}

func TestTrialWriteLimit(t *testing.T) {
	m := trialRepo()
	h := openTrials(m)
	s := mustStartTrial(t, h, "192.0.2.1")
	m.trials[s.user.ID].writes = 499
	label := func(name string) *httptest.ResponseRecorder {
		return requestWithCookie(h, "POST", fmt.Sprintf("/api/labels?projectId=%d", s.project), `{"name":"`+name+`","color":"#ef4444"}`, s.session)
	}
	if w := label("a"); w.Code != 201 && w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	w := label("b")
	wantCode(t, w, 429, "trial_write_limit")
	if msg := decodeError(t, w).Message; msg != "お試しで変更できる回数の上限に達しました。" {
		t.Errorf("message %q", msg)
	}
	if w := requestWithCookie(h, "GET", "/api/projects", "", s.session); w.Code != 200 {
		t.Errorf("reading is stopped too: %d", w.Code)
	}
}

// A trial must not make the server fetch anything. Every address is new, as answers are cached.
func TestTrialFetchesNothingFromOutside(t *testing.T) {
	calls := 0
	rt := func(*http.Request) (*http.Response, error) {
		calls++
		return htmlResponse(`{"title":"<title>T</title>"}`, ""), nil
	}
	m := trialRepo()
	session := memberSession(t, m)
	h := openTrials(m,
		WithPRTitleResolver(NewPRTitleResolver(roundTripFunc(rt))),
		WithLinkPreviewResolver(newLinkPreviewResolverWithClient(&http.Client{Transport: linkPreviewRoundTripFunc(rt)}, publicLookup)))
	n := 0
	outside := func(who string, want int) {
		t.Helper()
		for name, send := range map[string]func(pr string, it Item) *httptest.ResponseRecorder{
			"item": func(_ string, it Item) *httptest.ResponseRecorder {
				return requestWithCookie(h, "GET", fmt.Sprint("/api/items/", it.ID), "", session)
			},
			"by number": func(_ string, it Item) *httptest.ResponseRecorder {
				return requestWithCookie(h, "GET", fmt.Sprint("/api/items/by-number/", it.Number, "?projectId=1"), "", session)
			},
			"acl": func(_ string, it Item) *httptest.ResponseRecorder {
				return requestWithCookie(h, "PATCH", fmt.Sprintf("/api/items/%d/acl", it.ID), `{"viewAccess":"open","editAccess":"open","viewUserIds":[],"editUserIds":[]}`, session)
			},
			"pr titles": func(pr string, _ Item) *httptest.ResponseRecorder {
				return requestWithCookie(h, "POST", "/api/pr-titles", `{"urls":["`+pr+`"]}`, session)
			},
			"links": func(string, Item) *httptest.ResponseRecorder {
				return requestWithCookie(h, "POST", "/api/link-previews", fmt.Sprintf(`{"urls":["https://example.com/%d"]}`, n), session)
			},
		} {
			n++
			pr, me := fmt.Sprintf("https://github.com/o/r/pull/%d", n), int64(2)
			it, err := m.CreateItem(context.Background(), ItemInput{ColumnID: 1, Title: "t", PRURLs: []string{pr}, CreatedByUserID: &me})
			if err != nil {
				t.Fatal(err)
			}
			calls = 0
			if w := send(pr, it); w.Code != 200 || calls != want {
				t.Errorf("%s, %s: %d with %d requests to the outside, want %d: %s", who, name, w.Code, calls, want, w.Body)
			}
		}
	}
	outside("member", 1)
	asTrial(m, 2, time.Now())
	outside("trial", 0)
}

func TestTrialSeesNothingOfTheWorkspace(t *testing.T) {
	m := trialRepo()
	session := memberSession(t, m)
	h := openTrials(m, WithProjectChatModels(ProjectChatModel{Provider: AIProviderOpenAI, Model: "chat-model"}))
	it, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	m.templates = []CommandTemplate{{ID: 7, Name: "secret-template", Template: "secret-template"}}
	m.defaultTemplateIDs = []int64{7}
	m.cardTemplateIDs[it.ID] = []int64{7}
	m.aiUsage = AIUsage{InputTokens: 4321, OutputTokens: 1}
	limit := int64(98765)
	if err := m.SetAICreditLimit(t.Context(), &limit); err != nil {
		t.Fatal(err)
	}
	get := func(path string) string {
		t.Helper()
		w := requestWithCookie(h, "GET", path, "", session)
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body)
		}
		return strings.TrimSpace(w.Body.String())
	}
	lists := map[string]string{
		"/api/command-templates":         `{"templates":[]}`,
		"/api/command-template-defaults": `{"templateIds":[]}`,
		fmt.Sprintf("/api/items/by-number/%d/command-templates?projectId=1", it.Number): `{"templates":[]}`,
	}
	for path, empty := range lists {
		if got := get(path); got == empty || !strings.Contains(got, "7") {
			t.Errorf("a member gets %s from %s", got, path)
		}
	}
	asTrial(m, 2, time.Now())
	if w := requestWithCookie(h, "GET", "/api/ai/usage", "", session); w.Code != 403 {
		t.Errorf("usage of the workspace: %d %s", w.Code, w.Body)
	}
	for path, empty := range lists {
		if got := get(path); got != empty {
			t.Errorf("%s: %s", path, got)
		}
	}
	if got := get("/api/ai/credits"); !strings.Contains(got, `"limitTokens":null,"usedTokens":0,"remainingTokens":null,"unlimited":true`) {
		t.Errorf("credits %s", got)
	} else if !strings.Contains(got, `"chatModels":[{"provider":"openai","model":"chat-model"}]`) || !strings.Contains(got, `"formatConfigured":false`) {
		t.Errorf("a trial must see which AI it can ask: %s", got)
	}
	if err := m.SetAICreditLimit(t.Context(), new(int64)); err != nil {
		t.Fatal(err)
	}
	if got := get("/api/ai/credits"); !strings.Contains(got, `"limitTokens":null,"usedTokens":0,"remainingTokens":0,"unlimited":false`) {
		t.Errorf("used up: %s", got)
	}
}

const trialAIRefused = "お試しで AI を使えるのは 3 回までです。"

// newTrialDaily is a dailyFixture whose member started a trial at start.
func newTrialDaily(t *testing.T, start time.Time, opts ...Option) *dailyFixture {
	t.Helper()
	f := dailyMemory(t, append([]Option{WithTrial(TrialConfig{Enabled: true, PerDay: 50})}, opts...)...)
	asTrial(f.repo, 2, start)
	f.now = start
	return f
}

func (f *dailyFixture) trialUses(start time.Time) int {
	uses, _ := f.repo.AIDailyUses(context.Background(), 2, tokyoDay(start))
	return uses["trial"]
}

func TestTrialAIUses(t *testing.T) {
	late := time.Date(2026, 12, 24, 23, 0, 0, 0, tokyo)
	noLimits := DefaultAILimits()
	noLimits.ChatPerDay, noLimits.FormatPerDay = 0, 0
	for name, opts := range map[string][]Option{"limits of the environment": nil, "no limits": {WithAILimits(noLimits)}} {
		t.Run(name, func(t *testing.T) {
			f := newTrialDaily(t, late, opts...)
			routes := f.routes()
			for i, want := range []string{`"used":0,"remaining":3`, `"used":1,"remaining":2`, `"used":2,"remaining":1`} {
				w := requestWithCookie(f.h, "GET", "/api/ai/credits", "", f.session)
				if body := w.Body.String(); strings.Count(body, `"limit":3,`+want) != 2 || !strings.Contains(body, `"resetAt":""`) {
					t.Errorf("before use %d: %s", i+1, body)
				}
				if w := f.post(routes[i]); w.Code != routes[i].ok { // two chats and one proofreading
					t.Fatal(w.Code, w.Body)
				}
			}
			for _, after := range []time.Duration{0, 2 * time.Hour} { // the second is the next day
				f.now = late.Add(after)
				for _, rt := range routes {
					w := f.post(rt)
					wantCode(t, w, 429, "ai_daily_limit")
					if msg := decodeError(t, w).Message; msg != trialAIRefused {
						t.Errorf("message %q", msg)
					}
				}
				w := requestWithCookie(f.h, "GET", "/api/ai/credits", "", f.session)
				if strings.Count(w.Body.String(), `"used":3,"remaining":0`) != 2 {
					t.Errorf("after %v: %s", after, w.Body)
				}
			}
			if f.modelCalls() != 3 {
				t.Errorf("%d model calls", f.modelCalls())
			}
		})
	}
}

func TestTrialAIUseIsGivenBackToTheDayItStarted(t *testing.T) {
	start := time.Date(2026, 12, 24, 23, 0, 0, 0, tokyo)
	f := newTrialDaily(t, start)
	if w := f.post(f.routes()[1]); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	f.now = start.Add(2 * time.Hour)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second) // too short to call the model
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "POST", projectChatPath(1), strings.NewReader(`{"message":"hi"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: f.session})
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	wantCode(t, w, 502, "ai_failed")
	if got := f.trialUses(start); got != 1 || f.modelCalls() != 1 {
		t.Errorf("%d uses, %d model calls", got, f.modelCalls())
	}
}

// A handler that took a resolver from its field would make requests to the outside for a trial.
func TestResolversAreTakenPerCaller(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "trial_gate.go" || name == "handler.go" {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{".prTitleResolver", ".linkPreviewResolver"} {
			if strings.Contains(string(src), field) {
				t.Errorf("%s uses %s: take it from prTitlesFor or linkPreviewsFor", name, field)
			}
		}
	}
}
