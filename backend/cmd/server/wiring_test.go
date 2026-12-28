package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"scrumboard/internal/kanban"
)

const (
	secretKey   = "SENTINEL-NOT-A-REAL-API-KEY"
	secretReply = "SENTINEL-UPSTREAM-body"
)

// smallRepo implements only what POST /api/items/refined touches and counts card creations.
type smallRepo struct {
	kanban.Repository
	created  atomic.Int32
	deadline atomic.Value // time.Time of the context given to GetColumnByName
	revision atomic.Int64
	bumpFail atomic.Bool
}

func (r *smallRepo) ActiveProjectID(context.Context) (int64, error) { return 1, nil }

func (r *smallRepo) GetColumnByName(ctx context.Context, _ int64, _ string) (kanban.Column, error) {
	if d, ok := ctx.Deadline(); ok {
		r.deadline.Store(d)
	}
	return kanban.Column{ID: 1, Name: "Todo"}, nil
}

func (r *smallRepo) CreateItem(_ context.Context, in kanban.ItemInput) (kanban.Item, error) {
	r.created.Add(1)
	return kanban.Item{ID: 1, Number: 1, ColumnID: in.ColumnID, Title: in.Title, Description: in.Description}, nil
}

func (r *smallRepo) ReserveAIDailyUse(context.Context, int64, kanban.AIDailyKind, string, int) (bool, error) {
	return true, nil
}

func (r *smallRepo) ReleaseAIDailyUse(context.Context, int64, kanban.AIDailyKind, string) error {
	return nil
}

func (r *smallRepo) SharedAIUses(context.Context, string) (int, error) { return 0, nil }

func (r *smallRepo) AIDailyUses(context.Context, int64, string) (map[kanban.AIDailyKind]int, error) {
	return nil, nil
}

// Image-less path stubs: avoid nil-embedded Repository panics on AI chat POST.
func (r *smallRepo) AssertProjectAIChatImagesPending(context.Context, int64, int64, []int64) error {
	return nil
}

func (r *smallRepo) ListProjectAIChatImagesByMessageIDs(
	context.Context, int64, int64, []int64,
) (map[int64][]kanban.ChatImage, error) {
	return map[int64][]kanban.ChatImage{}, nil
}

// Board revision: the production wrapper bumps it after every write.
func (r *smallRepo) BoardRevision(context.Context) (int64, error) { return r.revision.Load(), nil }

func (r *smallRepo) BumpBoardRevision(context.Context) error {
	if r.bumpFail.Load() {
		return errors.New("bump failed")
	}
	r.revision.Add(1)
	return nil
}

func (r *smallRepo) UserBySessionID(_ context.Context, sessionID string, _ time.Time) (kanban.User, error) {
	if sessionID != kanban.HandlerTestSessionID {
		return kanban.User{}, kanban.ErrUnauthorized
	}
	return kanban.User{ID: 1, LoginName: "admin", DisplayName: "admin", Role: kanban.RoleAdmin}, nil
}

func (r *smallRepo) UserByFirebaseUID(context.Context, string) (kanban.User, error) {
	return kanban.User{}, kanban.ErrNotFound
}

func (r *smallRepo) CreateProjectAPIKey(context.Context, int64, int64, string) (kanban.APIKeyCreated, error) {
	return kanban.APIKeyCreated{}, kanban.ErrNotFound
}

func (r *smallRepo) CreateAPIKey(context.Context, int64, string) (kanban.APIKeyCreated, error) {
	return kanban.APIKeyCreated{}, kanban.ErrNotFound
}

func (r *smallRepo) ListAPIKeys(context.Context, int64) ([]kanban.APIKey, error) {
	return nil, nil
}

func (r *smallRepo) RevokeAPIKey(context.Context, int64, int64) error {
	return kanban.ErrNotFound
}

func (r *smallRepo) UserByAPIKeyHash(context.Context, string) (kanban.User, kanban.APIKey, error) {
	return kanban.User{}, kanban.APIKey{}, kanban.ErrUnauthorized
}

func (r *smallRepo) TouchAPIKeyLastUsed(context.Context, int64, time.Time) error {
	return nil
}

func (r *smallRepo) ListHiddenProjectIDs(context.Context) ([]int64, error) { return nil, nil }

// ListProjects records the request deadline that the project routes see.
func (r *smallRepo) ListProjects(ctx context.Context) ([]kanban.Project, error) {
	if d, ok := ctx.Deadline(); ok {
		r.deadline.Store(d)
	}
	return []kanban.Project{{ID: 1, Name: "メイン"}}, nil
}

func (r *smallRepo) ListProjectAIMessages(context.Context, int64, int64, int64) ([]kanban.ProjectAIMessage, error) {
	return []kanban.ProjectAIMessage{}, nil
}

// LatestProjectAIConversation: a POST without a conversation asks for the latest one. There is none.
func (r *smallRepo) LatestProjectAIConversation(context.Context, int64, int64) (*kanban.ProjectAIConversation, error) {
	return nil, nil
}

func (r *smallRepo) HiddenChatModels(context.Context, int64) ([]kanban.ChatModelID, error) {
	return nil, nil
}

func (r *smallRepo) GetAIUsage(context.Context) (kanban.AIUsage, error) {
	return kanban.AIUsage{}, nil
}

func (r *smallRepo) AddAIUsage(context.Context, int64, int64, int64) error {
	return nil
}

func getenvFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func isolate(t *testing.T) {
	t.Helper()
	for _, name := range []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_PROFILE", "ANTHROPIC_CUSTOM_HEADERS"} {
		t.Setenv(name, "")
	}
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}
func (b *safeBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.String() }

func captureLogs(t *testing.T) *safeBuffer {
	t.Helper()
	buf := &safeBuffer{}
	previous, output, flags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	// slog.SetDefault also redirects the standard log package, and restoring the old logger does not undo that.
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(output)
		log.SetFlags(flags)
	})
	return buf
}

func postRefined(h http.Handler, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/items/refined", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: kanban.SessionCookieName, Value: kanban.HandlerTestSessionID})
	h.ServeHTTP(w, r)
	return w
}

func answer(title, description string) string {
	text, _ := json.Marshal(map[string]string{"title": title, "description": description})
	body, _ := json.Marshal(map[string]any{
		"id": "msg_test", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
		"content":     []map[string]any{{"type": "text", "text": string(text)}},
		"stop_reason": "end_turn", "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 1, "output_tokens": 1},
	})
	return string(body)
}

func TestWithoutAKeyOnlyTheRefinedEndpointIsUnavailable(t *testing.T) {
	isolate(t)
	repo := &smallRepo{}
	h := buildHandler(repo, getenvFrom(nil))
	w := postRefined(h, `{"title":"x"}`)
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 503 || body["code"] != "ai_not_configured" {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	health := httptest.NewRecorder()
	h.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if health.Code != 200 || repo.created.Load() != 0 {
		t.Fatalf("health=%d created=%d", health.Code, repo.created.Load())
	}
	if newFormatter(getenvFrom(nil)) != nil {
		t.Fatal("a missing key must give a nil formatter")
	}
}

func TestWithAKeyTheRefinedEndpointReachesTheModelFromTheEnvironment(t *testing.T) {
	isolate(t)
	var model atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var sent map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &sent)
		model.Store(sent["model"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, answer("整えた題名", "整えた説明"))
	}))
	defer srv.Close()
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"default model":                     {map[string]string{"ANTHROPIC_API_KEY": secretKey}, "claude-haiku-5-5"},
		"model override":                    {map[string]string{"ANTHROPIC_API_KEY": secretKey, "ANTHROPIC_MODEL": "claude-sonnet-5-5"}, "claude-sonnet-5-5"},
		"model with surrounding whitespace": {map[string]string{"ANTHROPIC_API_KEY": secretKey, "ANTHROPIC_MODEL": " \tclaude-sonnet-5-5 \n"}, "claude-sonnet-5-5"},
		"blank model falls back to default": {map[string]string{"ANTHROPIC_API_KEY": secretKey, "ANTHROPIC_MODEL": " \n\t "}, "claude-haiku-5-5"},
	} {
		repo := &smallRepo{}
		w := postRefined(buildHandler(repo, getenvFrom(tc.env), option.WithBaseURL(srv.URL)), `{"title":"下書き"}`)
		var card kanban.Item
		_ = json.Unmarshal(w.Body.Bytes(), &card)
		if w.Code != 201 || card.Title != "整えた題名" || repo.created.Load() != 1 || model.Load() != tc.want {
			t.Fatalf("%s: status=%d card=%+v created=%d model=%v body=%s", name, w.Code, card, repo.created.Load(), model.Load(), w.Body)
		}
	}
}

func TestRateLimitEnvViaBuildHandler(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, answer("題名", "説明"))
	}))
	defer srv.Close()
	repo := &smallRepo{}
	env := map[string]string{"ANTHROPIC_API_KEY": secretKey, "AI_RATE_LIMIT_PER_MINUTE": "1"}
	h := buildHandler(repo, getenvFrom(env), option.WithBaseURL(srv.URL))
	if w := postRefined(h, `{"title":"下書きタイトルです"}`); w.Code != 201 {
		t.Fatalf("first: %d %s", w.Code, w.Body)
	}
	w := postRefined(h, `{"title":"下書きタイトルです"}`)
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 429 || body["code"] != "ai_rate_limit" {
		t.Fatalf("second: status=%d body=%s", w.Code, w.Body)
	}
}

func TestRealFormatterFailuresNeverCreateACardOrLeak(t *testing.T) {
	isolate(t)
	logs := captureLogs(t)
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"unauthorized": {401, `{"type":"error","error":{"type":"authentication_error","message":"` + secretReply + secretKey + `"}}`},
		"forbidden":    {403, secretReply},
		"rate limited": {429, secretReply},
		"server error": {500, secretReply + secretKey},
		"overloaded":   {529, secretReply},
		"garbled":      {200, `<html>` + secretReply},
		"not json":     {200, strings.Replace(answer("a", "b"), `\"title\"`, secretReply, 1)},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		}))
		repo := &smallRepo{}
		w := postRefined(buildHandler(repo, getenvFrom(map[string]string{"ANTHROPIC_API_KEY": secretKey}), option.WithBaseURL(srv.URL)), `{"title":"下書き"}`)
		srv.Close()
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != 502 || body["code"] != "ai_failed" || repo.created.Load() != 0 {
			t.Fatalf("%s: status=%d created=%d body=%s", name, w.Code, repo.created.Load(), w.Body)
		}
		for _, secret := range []string{secretKey, secretReply} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatalf("%s: response leaked %q", name, secret)
			}
		}
	}
	if !strings.Contains(logs.String(), "kind=") {
		t.Fatalf("failures must be logged with their kind:\n%s", logs.String())
	}
	for _, secret := range []string{secretKey, secretReply} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("log leaked %q:\n%s", secret, logs.String())
		}
	}
}

func TestRequestsAreLimitedToTheOverallTimeout(t *testing.T) {
	isolate(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, answer("題名", "説明"))
	}))
	defer srv.Close()
	repo := &smallRepo{}
	h := buildHandler(repo, getenvFrom(map[string]string{"ANTHROPIC_API_KEY": secretKey}), option.WithBaseURL(srv.URL))
	before := time.Now()
	if w := postRefined(h, `{"title":"x"}`); w.Code != 201 {
		t.Fatalf("status=%d", w.Code)
	}
	deadline, ok := repo.deadline.Load().(time.Time)
	if !ok || deadline.Sub(before) > kanban.RequestTimeout+time.Second || deadline.Sub(before) < kanban.RequestTimeout-time.Second {
		t.Fatalf("the repository must see a request deadline of about %v, got %v (set=%v)", kanban.RequestTimeout, deadline.Sub(before), ok)
	}
}

func TestAKeyWithSurroundingWhitespaceIsTrimmedAndABlankKeyMeansNotConfigured(t *testing.T) {
	isolate(t)
	var auth atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization") + r.Header.Get("X-Api-Key"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, answer("題名", "説明"))
	}))
	defer srv.Close()
	repo := &smallRepo{}
	h := buildHandler(repo, getenvFrom(map[string]string{"ANTHROPIC_API_KEY": "  " + secretKey + "\n"}), option.WithBaseURL(srv.URL))
	if w := postRefined(h, `{"title":"x"}`); w.Code != 201 {
		t.Fatalf("a key with a trailing newline must work: status=%d body=%s", w.Code, w.Body)
	}
	if got, _ := auth.Load().(string); got != "Bearer "+secretKey && got != secretKey {
		t.Fatalf("the key must be sent trimmed, got %q", got)
	}
	for _, blank := range []string{" ", "\n", " \t\n "} {
		if newFormatter(getenvFrom(map[string]string{"ANTHROPIC_API_KEY": blank})) != nil {
			t.Fatalf("a blank key %q must mean not configured", blank)
		}
	}
}

func TestOnlyTheProjectChatPostGetsTheLongTimeout(t *testing.T) {
	isolate(t)
	cases := []struct {
		name, method, target, body string
		status                     int
		want                       time.Duration
	}{
		// 存在しないプロジェクト（404）でも、期限はハンドラーに入る前に決まっている。
		{"project chat POST", http.MethodPost, "/api/projects/999/ai-chat", `{"message":"q"}`, 404, kanban.ProjectChatRequestTimeout},
		{"project chat GET", http.MethodGet, "/api/projects/1/ai-chat", "", 200, kanban.RequestTimeout},
		{"project chat DELETE", http.MethodDelete, "/api/projects/999/ai-chat", "", 404, kanban.RequestTimeout},
		{"project list", http.MethodGet, "/api/projects", "", 200, kanban.RequestTimeout},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &smallRepo{}
			h := buildHandler(repo, getenvFrom(map[string]string{}))
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: kanban.SessionCookieName, Value: kanban.HandlerTestSessionID})
			before := time.Now()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			deadline, ok := repo.deadline.Load().(time.Time)
			if got := deadline.Sub(before); !ok || got > tc.want+time.Second || got < tc.want-time.Second {
				t.Fatalf("request deadline must be about %v, got %v (set=%v)", tc.want, got, ok)
			}
		})
	}
	if kanban.ProjectChatRequestTimeout != 50*time.Second || kanban.RequestTimeout != 15*time.Second {
		t.Fatalf("timeouts=%v %v", kanban.ProjectChatRequestTimeout, kanban.RequestTimeout)
	}
}

func TestIsProjectAIChatPost(t *testing.T) {
	cases := []struct {
		method, target string
		want           bool
	}{
		{http.MethodPost, "/api/projects/1/ai-chat", true},
		{http.MethodPost, "/api/projects/abc/ai-chat", true}, // the handler answers 400; still this route
		{http.MethodGet, "/api/projects/1/ai-chat", false},
		{http.MethodDelete, "/api/projects/1/ai-chat", false},
		{http.MethodPost, "/api/projects/1", false},
		{http.MethodPost, "/api/projects//ai-chat", false},
		{http.MethodPost, "/api/projects/1/x/ai-chat", false},
		{http.MethodPost, "/api/items/by-number/1/ai-chat", false},
		{http.MethodPost, "/api/items/refined", false},
	}
	for _, tc := range cases {
		if got := isProjectAIChatPost(httptest.NewRequest(tc.method, tc.target, nil)); got != tc.want {
			t.Fatalf("%s %s => %v", tc.method, tc.target, got)
		}
	}
}

func TestWithAKeyTheProjectChatUsesToolsThroughTheRealChatter(t *testing.T) {
	isolate(t)
	var bodies []map[string]any
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		reply, _ := json.Marshal(map[string]any{
			"id": "msg_test", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
			"content":     []map[string]any{{"type": "text", "text": "プロジェクトの回答"}},
			"stop_reason": "end_turn", "stop_sequence": nil,
			"usage": map[string]any{"input_tokens": 3, "output_tokens": 4},
		})
		_, _ = w.Write(reply)
	}))
	defer srv.Close()
	repo := &projectChatRepo{}
	h := buildHandler(repo, getenvFrom(map[string]string{"ANTHROPIC_API_KEY": secretKey}), option.WithBaseURL(srv.URL))
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat", strings.NewReader(`{"message":"期限が近いものは？"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: kanban.SessionCookieName, Value: kanban.HandlerTestSessionID})
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "プロジェクトの回答") || !strings.Contains(w.Body.String(), `"conversation":{"id":1,`) {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 1 {
		t.Fatalf("model calls=%d", len(bodies))
	}
	tools, _ := bodies[0]["tools"].([]any)
	wantTools := []string{
		"search_items", "get_item",
		"propose_status_change", "propose_description_edit", "propose_item_create",
		"propose_column_create",
		"list_recurring_rules", "propose_recurring_create", "propose_recurring_set_enabled", "propose_recurring_delete",
	}
	gotNames := make([]string, 0, len(tools))
	for _, raw := range tools {
		gotNames = append(gotNames, raw.(map[string]any)["name"].(string))
	}
	if len(gotNames) != len(wantTools) {
		t.Fatalf("the real chatter must be given all project chat tools: got %v", gotNames)
	}
	for i, name := range wantTools {
		if gotNames[i] != name {
			t.Fatalf("tool[%d]=%q want %q (all=%v)", i, gotNames[i], name, gotNames)
		}
	}
	if repo.appended.Load() != 1 {
		t.Fatalf("stored turns=%d", repo.appended.Load())
	}
}

// projectChatRepo implements what a POST /api/projects/{id}/ai-chat without tool calls touches.
type projectChatRepo struct {
	smallRepo
	appended atomic.Int32
}

func (r *projectChatRepo) Columns(context.Context) ([]kanban.Column, error) {
	return []kanban.Column{{ID: 1, Name: "Todo"}}, nil
}

func (r *projectChatRepo) ListLabels(context.Context, int64) ([]kanban.Label, error) {
	return []kanban.Label{}, nil
}

func (r *projectChatRepo) ListUsableLabels(context.Context) ([]kanban.Label, error) {
	return []kanban.Label{}, nil
}

func (r *projectChatRepo) AppendProjectAITurn(_ context.Context, projectID, _ int64, _ *int64, turn kanban.ProjectAITurn) (kanban.ProjectAIConversation, error) {
	r.appended.Add(1)
	return kanban.ProjectAIConversation{ID: 1, ProjectID: projectID, Title: turn.Title}, nil
}

func (r *projectChatRepo) ListProjectAIMessages(_ context.Context, _, _, conversationID int64) ([]kanban.ProjectAIMessage, error) {
	if r.appended.Load() == 0 {
		return []kanban.ProjectAIMessage{}, nil
	}
	return []kanban.ProjectAIMessage{
		{ID: 1, ProjectID: 1, ConversationID: conversationID, Role: kanban.AIRoleUser, Body: "期限が近いものは？"},
		{ID: 2, ProjectID: 1, ConversationID: conversationID, Role: kanban.AIRoleAssistant, Body: "プロジェクトの回答"},
	}, nil
}

type usageRecord struct{ requests, in, out int64 }

// toolChatRepo adds what a tool call and the usage record touch.
type toolChatRepo struct {
	projectChatRepo
	searches atomic.Int32
	usage    atomic.Value // usageRecord
}

func (r *toolChatRepo) SearchProjectItems(context.Context, int64, kanban.ItemSearch) ([]kanban.Item, error) {
	r.searches.Add(1)
	return []kanban.Item{}, nil
}

func (r *toolChatRepo) AddAIUsage(_ context.Context, requests, inTok, outTok int64) error {
	r.usage.Store(usageRecord{requests, inTok, outTok})
	return nil
}

// 実物のチャットとハンドラーをつないで: 1 回目はツール、2 回目で上流が失敗。
// 502 を返し、履歴には足さず、1 回目の実数と 2 回目の見積もりを利用量に記録する。上流の文言は出さない。
func TestProjectChatFailingAfterAToolCallStillRecordsUsage(t *testing.T) {
	isolate(t)
	logs := captureLogs(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			body, _ := json.Marshal(map[string]any{
				"id": "msg_test", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
				"content": []map[string]any{{"type": "tool_use", "id": "toolu_1", "name": "search_items",
					"input": map[string]any{"query": "SENTINEL-TOOL-QUERY"}}},
				"stop_reason": "tool_use", "stop_sequence": nil,
				"usage": map[string]any{"input_tokens": 100, "output_tokens": 7},
			})
			_, _ = w.Write(body)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"`+secretReply+`"}}`)
	}))
	defer srv.Close()
	repo := &toolChatRepo{}
	h := buildHandler(repo, getenvFrom(map[string]string{"ANTHROPIC_API_KEY": secretKey}), option.WithBaseURL(srv.URL))
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat", strings.NewReader(`{"message":"認証は？"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: kanban.SessionCookieName, Value: kanban.HandlerTestSessionID})
	h.ServeHTTP(w, r)
	if w.Code != 502 || !strings.Contains(w.Body.String(), `"code":"ai_failed"`) {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if calls.Load() != 2 || repo.searches.Load() != 1 || repo.appended.Load() != 0 {
		t.Fatalf("model calls=%d searches=%d appended=%d", calls.Load(), repo.searches.Load(), repo.appended.Load())
	}
	usage, ok := repo.usage.Load().(usageRecord)
	if !ok || usage.requests != 1 || usage.in <= 100 || usage.out != 7 {
		t.Fatalf("usage must be the first call plus an estimate of the failed one: %+v (recorded=%v)", usage, ok)
	}
	for _, secret := range []string{secretKey, secretReply, "SENTINEL-TOOL-QUERY"} {
		if strings.Contains(w.Body.String(), secret) || strings.Contains(logs.String(), secret) {
			t.Fatalf("leaked %q: body=%s logs=%s", secret, w.Body.String(), logs.String())
		}
	}
}

// 期限の切り替えは、中のハンドラーが何であっても、経路だけで決まる。
func TestWithRouteTimeoutsPicksTheLimitByRoute(t *testing.T) {
	var got time.Duration
	var hadDeadline bool
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deadline, ok := r.Context().Deadline()
		hadDeadline = ok
		if ok {
			got = time.Until(deadline)
		} else {
			got = 0
		}
		w.WriteHeader(http.StatusNoContent)
	})
	h := withRouteTimeouts(inner)
	cases := []struct {
		method, target string
		want           time.Duration
	}{
		{http.MethodPost, "/api/projects/1/ai-chat", kanban.ProjectChatRequestTimeout},
		{http.MethodGet, "/api/projects/1/ai-chat", kanban.RequestTimeout},
		{http.MethodPost, "/api/items/by-number/1/ai-chat", kanban.RequestTimeout},
		// L-1009: POST multipart stays under TimeoutHandler (copied Request cleanup path).
		{http.MethodPost, "/api/items/1/attachments", 150 * time.Second},
		{http.MethodGet, "/api/items/by-number/1/attachments", 150 * time.Second}, // list
		{http.MethodDelete, "/api/items/1/attachments/2", 150 * time.Second},
		{http.MethodPost, "/api/projects/1/ai-chat-images", 150 * time.Second},
		{http.MethodGet, "/api/board", kanban.RequestTimeout},
		// #340: ここで見るのは期限だけ（ストリームが TimeoutHandler を通らないことは
		// TestWithRouteTimeoutsDoesNotBufferTheProjectChatStream）。他の経路の stream=1 は何も変えない。
		{http.MethodPost, "/api/projects/1/ai-chat?stream=1", kanban.ProjectChatRequestTimeout},
		{http.MethodPost, "/api/projects/1/ai-chat-images?stream=1", 150 * time.Second},
		{http.MethodPost, "/api/items/by-number/1/ai-chat?stream=1", kanban.RequestTimeout},
		{http.MethodGet, "/api/projects/1/ai-chat?stream=1", kanban.RequestTimeout},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.target, nil))
		if w.Code != http.StatusNoContent {
			t.Fatalf("%s %s: status=%d", tc.method, tc.target, w.Code)
		}
		if !hadDeadline {
			t.Fatalf("%s %s: expected TimeoutHandler deadline", tc.method, tc.target)
		}
		if got > tc.want || got < tc.want-time.Second {
			t.Fatalf("%s %s: deadline in %v, want about %v", tc.method, tc.target, got, tc.want)
		}
	}
	// Content GET skips TimeoutHandler so the body is not buffered. L-1492: slot limits stay in the handler.
	for _, target := range []string{
		"/api/items/by-number/1/attachments/2/content",
		"/api/projects/1/ai-chat-images/2/content",
	} {
		hadDeadline = false
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		if w.Code != http.StatusNoContent {
			t.Fatalf("content GET %s: status=%d", target, w.Code)
		}
		if hadDeadline {
			t.Fatalf("content GET %s must not get a TimeoutHandler context deadline", target)
		}
	}
}

// deadlineRecorder is a ResponseWriter that the ResponseController can set deadlines on.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	read, write time.Time
}

func (d *deadlineRecorder) SetReadDeadline(t time.Time) error  { d.read = t; return nil }
func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error { d.write = t; return nil }

// 添付・AI チャット画像のアップロード POST だけ、元の w の読み書き期限を 150 秒に延ばす
// （http.Server の 60 秒は TimeoutHandler の内側からは延ばせない）。他の経路は触らない。
func TestWithRouteTimeoutsExtendsTheServerDeadlinesOnlyForUploads(t *testing.T) {
	h := withRouteTimeouts(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	cases := []struct {
		method, target string
		extended       bool
	}{
		{http.MethodPost, "/api/items/by-number/1/attachments", true},
		{http.MethodPost, "/api/items/by-number/1/attachments/from-ai-chat-images", true},
		{http.MethodPost, "/api/projects/1/ai-chat-images", true},
		{http.MethodGet, "/api/items/by-number/1/attachments", false},
		{http.MethodDelete, "/api/items/by-number/1/attachments/2", false},
		{http.MethodGet, "/api/items/by-number/1/attachments/2/content", false},
		{http.MethodGet, "/api/projects/1/ai-chat-images/2/content", false},
		{http.MethodPost, "/api/projects/1/ai-chat", false},
		{http.MethodGet, "/api/board", false},
	}
	for _, tc := range cases {
		w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		before := time.Now()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.target, nil))
		if w.Code != http.StatusNoContent {
			t.Fatalf("%s %s: status=%d", tc.method, tc.target, w.Code)
		}
		if !tc.extended {
			if !w.read.IsZero() || !w.write.IsZero() {
				t.Fatalf("%s %s: deadlines must not be touched (read=%v write=%v)", tc.method, tc.target, w.read, w.write)
			}
			continue
		}
		for name, d := range map[string]time.Time{"read": w.read, "write": w.write} {
			if got := d.Sub(before); got < 149*time.Second || got > 151*time.Second {
				t.Fatalf("%s %s: %s deadline in %v, want about 150s", tc.method, tc.target, name, got)
			}
		}
	}
}

// The production handler is NewHandler inside http.TimeoutHandler, which buffers the response.
// The revision must still move for a write that went through it, and a failing counter must
// never turn a successful write into an error.
func TestAWriteThroughTheProductionHandlerMovesTheBoardRevision(t *testing.T) {
	isolate(t)
	captureLogs(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, answer("題名", "説明"))
	}))
	defer srv.Close()
	repo := &smallRepo{}
	h := buildHandler(repo, getenvFrom(map[string]string{"ANTHROPIC_API_KEY": secretKey}), option.WithBaseURL(srv.URL))

	if w := postRefined(h, `{"title":"x"}`); w.Code != 201 {
		t.Fatalf("status=%d", w.Code)
	}
	if got := repo.revision.Load(); got < 1 {
		t.Fatalf("a created card must move the board revision, got %d", got)
	}

	repo.bumpFail.Store(true)
	before := repo.created.Load()
	if w := postRefined(h, `{"title":"y"}`); w.Code != 201 {
		t.Fatalf("a failing revision counter must not fail the write: status=%d", w.Code)
	}
	if repo.created.Load() != before+1 {
		t.Fatal("the card was not created")
	}
}

func TestCheckSchedulerJobToken(t *testing.T) {
	tok31 := strings.Repeat("a", 31)
	tok32 := strings.Repeat("a", 32)
	cases := []struct {
		name    string
		env     map[string]string
		wantErr bool
	}{
		{"unset means token auth is off", map[string]string{}, false},
		{"empty", map[string]string{"SCHEDULER_JOB_TOKEN": ""}, false},
		{"only spaces", map[string]string{"SCHEDULER_JOB_TOKEN": "   \n"}, false},
		{"31 bytes", map[string]string{"SCHEDULER_JOB_TOKEN": tok31}, true},
		{"32 bytes", map[string]string{"SCHEDULER_JOB_TOKEN": tok32}, false},
		{"32 bytes with surrounding whitespace", map[string]string{"SCHEDULER_JOB_TOKEN": " " + tok32 + "\n"}, false},
		{"31 bytes with surrounding whitespace", map[string]string{"SCHEDULER_JOB_TOKEN": "  " + tok31 + "\n"}, true},
		// 11 runes but 33 bytes: the limit counts bytes, like the scripts do.
		{"multibyte: fewer than 32 characters, at least 32 bytes", map[string]string{"SCHEDULER_JOB_TOKEN": strings.Repeat("あ", 11)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSchedulerJobToken(getenvFrom(tc.env))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestCheckSchedulerJobTokenErrorNeverIncludesTheToken(t *testing.T) {
	tok := "short-secret-value"
	err := checkSchedulerJobToken(getenvFrom(map[string]string{"SCHEDULER_JOB_TOKEN": tok}))
	if err == nil {
		t.Fatal("a short token must be rejected")
	}
	if strings.Contains(err.Error(), tok) || strings.Contains(err.Error(), strconv.Itoa(len(tok))) {
		t.Fatalf("the error must not carry the value or its length: %v", err)
	}
}

// The check has to run before anything touches the database, so a weak token stops the process at once.
// run() needs a live DB and cannot be called here, so the order is pinned by position in the source.
func TestRunChecksTheSchedulerTokenFirst(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	start := strings.Index(body, "func run() error {")
	if start < 0 {
		t.Fatal("main.go: run() not found")
	}
	body = body[start:]
	check := strings.Index(body, "checkSchedulerJobToken(os.Getenv)")
	open := strings.Index(body, "sql.Open(")
	if check < 0 || open < 0 || check > open {
		t.Fatalf("main.go: run() must call checkSchedulerJobToken before sql.Open (check=%d open=%d)", check, open)
	}
}

// The items beyond the limit of Done move before the revision does: a board remembered from before the start would keep showing them.
func TestRunTrimsDoneBetweenTheMigrationsAndTheRevision(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	migrate := strings.Index(body, "runMigrations(migrationCtx")
	trim := strings.Index(body, "kanban.ArchiveDoneOverflowBestEffort(")
	bump := strings.Index(body, "kanban.BumpBoardRevisionBestEffort(")
	if migrate < 0 || trim < migrate || bump < trim {
		t.Fatalf("main.go: want migrations, ArchiveDoneOverflowBestEffort, BumpBoardRevisionBestEffort in this order (%d %d %d)", migrate, trim, bump)
	}
}

func TestIsProjectAIChatStreamPost(t *testing.T) {
	accept := func(r *http.Request) *http.Request { r.Header.Set("Accept", "text/event-stream"); return r }
	for _, tc := range []struct {
		name string
		r    *http.Request
		want bool
	}{
		{"stream=1", httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat?stream=1", nil), true},
		{"Accept", accept(httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat", nil)), true},
		{"Accept with several values", func() *http.Request {
			r := httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat", nil)
			r.Header.Set("Accept", "application/json, text/event-stream")
			return r
		}(), true},
		{"plain POST", httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat", nil), false},
		{"GET with stream=1", httptest.NewRequest(http.MethodGet, "/api/projects/1/ai-chat?stream=1", nil), false},
		{"item chat with stream=1", httptest.NewRequest(http.MethodPost, "/api/items/by-number/1/ai-chat?stream=1", nil), false},
		{"images with Accept", accept(httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat-images", nil)), false},
	} {
		if got := isProjectAIChatStreamPost(tc.r); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

// flushCounter is a client-side writer that can flush. TimeoutHandler hands the handler its own
// buffering writer instead, so which writer reaches the handler tells the two apart.
type flushCounter struct {
	*httptest.ResponseRecorder
	flushes int
}

func (f *flushCounter) FlushError() error { f.flushes++; return nil }

// The stream gets the very writer the server gave (so Flush reaches the client); a plain POST
// still goes through TimeoutHandler's buffering writer.
func TestWithRouteTimeoutsDoesNotBufferTheProjectChatStream(t *testing.T) {
	var got http.ResponseWriter
	h := withRouteTimeouts(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		got = w
		_ = http.NewResponseController(w).Flush()
	}))
	for _, tc := range []struct {
		name, target, accept string
		direct               bool
	}{
		{"stream=1", "/api/projects/1/ai-chat?stream=1", "", true},
		{"Accept", "/api/projects/1/ai-chat", "text/event-stream", true},
		{"plain POST", "/api/projects/1/ai-chat", "", false},
	} {
		w := &flushCounter{ResponseRecorder: httptest.NewRecorder()}
		r := httptest.NewRequest(http.MethodPost, tc.target, nil)
		if tc.accept != "" {
			r.Header.Set("Accept", tc.accept)
		}
		got = nil
		h.ServeHTTP(w, r)
		if direct := got == http.ResponseWriter(w); direct != tc.direct {
			t.Errorf("%s: handler got the server's own writer = %v, want %v", tc.name, direct, tc.direct)
		}
		if (w.flushes > 0) != tc.direct {
			t.Errorf("%s: flushes=%d, a stream flushes through to the client and a buffered POST does not", tc.name, w.flushes)
		}
	}
}

func (*smallRepo) GoogleLinked(context.Context, int64) (bool, error) {
	return false, kanban.ErrNotFound
}
func (*smallRepo) LinkGoogle(context.Context, int64, string) error { return kanban.ErrNotFound }
func (*smallRepo) UserByGoogleSubject(context.Context, string) (kanban.User, error) {
	return kanban.User{}, kanban.ErrNotFound
}

// An upload may take longer than the server's default read/write deadlines; the upload routes
// extend them (extendUploadDeadlines), so the extended budget must be the larger one.
func TestUploadTimeoutExceedsServerDefaultDeadlines(t *testing.T) {
	if uploadTimeout <= serverReadTimeout || uploadTimeout <= serverWriteTimeout {
		t.Fatalf("uploadTimeout %v must exceed ReadTimeout %v and WriteTimeout %v", uploadTimeout, serverReadTimeout, serverWriteTimeout)
	}
}

func (*smallRepo) OAuthLinked(context.Context, string, int64) (bool, error) {
	panic("not used")
}
func (*smallRepo) LinkOAuth(context.Context, string, int64, string) error { panic("not used") }
func (*smallRepo) UserByOAuthSubject(context.Context, string, string) (kanban.User, error) {
	panic("not used")
}
func (*smallRepo) GitHubLinked(context.Context, int64) (bool, error) {
	return false, kanban.ErrNotFound
}
func (*smallRepo) LinkGitHub(context.Context, int64, int64) error { return kanban.ErrNotFound }
func (*smallRepo) UserByGitHubID(context.Context, int64) (kanban.User, error) {
	return kanban.User{}, kanban.ErrNotFound
}

func TestBuildHandlerGitHubLogin(t *testing.T) {
	env := map[string]string{
		"GITHUB_OAUTH_CLIENT_ID": "cid", "GITHUB_OAUTH_CLIENT_SECRET": "sec", "PUBLIC_ORIGIN": "https://board.example",
	}
	w := httptest.NewRecorder()
	buildHandler(&smallRepo{}, func(k string) string { return env[k] }).
		ServeHTTP(w, httptest.NewRequest("GET", "/api/public-config", nil))
	if !strings.Contains(w.Body.String(), `"githubLogin":true`) {
		t.Fatal(w.Body)
	}
}

func TestBuildHandlerAppleLogin(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"APPLE_LOGIN_CLIENT_ID": "services.id", "APPLE_LOGIN_TEAM_ID": "TEAM123456", "APPLE_LOGIN_KEY_ID": "KEY1234567",
		"APPLE_LOGIN_PRIVATE_KEY": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	}
	for origin, on := range map[string]bool{"https://board.example": true, "http://board.example": false} {
		env["PUBLIC_ORIGIN"] = origin
		w := httptest.NewRecorder()
		buildHandler(&smallRepo{}, func(k string) string { return env[k] }).
			ServeHTTP(w, httptest.NewRequest("GET", "/api/public-config", nil))
		if strings.Contains(w.Body.String(), `"appleLogin":true`) != on {
			t.Fatal(origin, w.Body)
		}
	}
}

func TestBuildHandlerXLogin(t *testing.T) {
	for _, tc := range []struct {
		id, secret string
		on         bool
	}{{"the-id", "the-secret", true}, {"the-id", "", false}, {"", "the-secret", false}} {
		env := map[string]string{
			"X_LOGIN_CLIENT_ID": tc.id, "X_LOGIN_CLIENT_SECRET": tc.secret, "PUBLIC_ORIGIN": "https://board.example",
		}
		h := buildHandler(&smallRepo{}, func(k string) string { return env[k] })
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/public-config", nil))
		if strings.Contains(w.Body.String(), `"xLogin":true`) != tc.on {
			t.Fatal(tc, w.Body)
		}
		if !tc.on {
			continue
		}
		// The browser gets the ID, never the secret.
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/auth/x/start", nil))
		to := w.Header().Get("Location")
		if !strings.Contains(to, "client_id=the-id&") || strings.Contains(to, "the-secret") {
			t.Fatal(to)
		}
	}
}

func TestBuildHandlerSignUp(t *testing.T) {
	firebase := map[string]string{"FIREBASE_API_KEY": "k", "FIREBASE_AUTH_DOMAIN": "d", "FIREBASE_PROJECT_ID": "p"}
	for name, tc := range map[string]struct {
		enabled  string
		firebase bool
		open     bool
	}{
		"off by default": {},
		"on":             {enabled: "true", open: true},
		"with Firebase":  {enabled: "true", firebase: true},
	} {
		t.Run(name, func(t *testing.T) {
			env := map[string]string{"SIGNUP_ENABLED": tc.enabled}
			if tc.firebase {
				maps.Copy(env, firebase)
			}
			var log bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })
			h := buildHandler(&smallRepo{}, func(k string) string { return env[k] })
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/public-config", nil))
			if got := strings.Contains(w.Body.String(), `"signup":true`); got != tc.open {
				t.Errorf("public config: %s", w.Body)
			}
			w = httptest.NewRecorder()
			r := httptest.NewRequest("POST", "/api/auth/signup", strings.NewReader(`{}`))
			r.Header.Set("Content-Type", "application/json")
			h.ServeHTTP(w, r)
			want := http.StatusForbidden
			if tc.open {
				want = http.StatusBadRequest
			}
			if w.Code != want {
				t.Errorf("sign-up answers %d, want %d", w.Code, want)
			}
			if got := strings.Contains(log.String(), "SIGNUP_ENABLED ignored"); got != tc.firebase {
				t.Errorf("warned: %v, log %s", got, &log)
			}
		})
	}
}

func TestBuildHandlerTrial(t *testing.T) {
	for name, tc := range map[string]struct {
		env  map[string]string
		open bool
	}{
		"off by default": {},
		"on":             {map[string]string{"TRIAL_ENABLED": "true"}, true},
		"with Firebase":  {map[string]string{"TRIAL_ENABLED": "true", "FIREBASE_API_KEY": "k", "FIREBASE_AUTH_DOMAIN": "d", "FIREBASE_PROJECT_ID": "p"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			h := buildHandler(&smallRepo{}, func(k string) string { return tc.env[k] })
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/public-config", nil))
			if got := strings.Contains(w.Body.String(), `"trial":true`); got != tc.open {
				t.Errorf("public config: %s", w.Body)
			}
			w = httptest.NewRecorder()
			r := httptest.NewRequest("POST", "/api/auth/trial", strings.NewReader(`{"x":1}`))
			r.Header.Set("Content-Type", "application/json")
			h.ServeHTTP(w, r)
			want := http.StatusForbidden
			if tc.open {
				want = http.StatusBadRequest
			}
			if w.Code != want {
				t.Errorf("starting a trial answers %d, want %d", w.Code, want)
			}
		})
	}
}
