package kanban

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testKeyStore struct {
	value  string
	writes int
	reads  int
	err    error
}

func (s *testKeyStore) Read(context.Context) (string, error) {
	s.reads++
	return s.value, s.err
}

func TestStoredKeyReadOnlyWhenNeeded(t *testing.T) {
	for _, withClaude := range []bool{true, false} {
		store := &testKeyStore{value: "sk-test-for-settings-only"}
		c := &fakeProjectChatter{fn: answers("ok", 1, 1)}
		opts := []Option{WithOpenAIKeyStore(store, func(string) []ProjectChatModel { return []ProjectChatModel{openAIModel(c)} })}
		want := 1
		if withClaude {
			opts = append(opts, WithProjectChatModels(claudeModel(c)))
			want = 0
		}
		h := NewHandler(fresh(), opts...)
		if w := request(h, "GET", "/api/ai/usage", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"configured":true`) || store.reads != want {
			t.Errorf("usage with Claude=%v: status %d, reads %d, want %d", withClaude, w.Code, store.reads, want)
		}
		store.reads = 0
		if w := request(h, "POST", projectChatPath(1), `{"message":"q"}`); w.Code != 200 || store.reads != want {
			t.Errorf("default chat with Claude=%v: status %d, reads %d, want %d", withClaude, w.Code, store.reads, want)
		}
	}
}

func (s *testKeyStore) ReadForUpdate(ctx context.Context) (string, error) { return s.Read(ctx) }
func (s *testKeyStore) Save(_ context.Context, key string) error {
	s.writes++
	s.value = key
	return s.err
}

func TestOpenAIKeySettings(t *testing.T) {
	const path = "/api/ai/openai-key"
	const key = "sk-test-for-settings-only"
	const body = `{"key":"` + key + `"}`
	store := &testKeyStore{}
	repo := newToolFixture(t).repo
	c := &fakeProjectChatter{fn: answers("ok", 1, 1)}
	h := NewHandler(repo, testKeyProbe, WithProjectChatModels(claudeModel(c)), WithOpenAIKeyStore(store, func(k string) []ProjectChatModel {
		if k != key {
			t.Fatal("unexpected key")
		}
		return []ProjectChatModel{openAIModel(c)}
	}))
	put := func(session, origin, data string, status int) {
		t.Helper()
		r := httptest.NewRequest("PUT", path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: session})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || strings.Contains(w.Body.String(), key) {
			t.Fatalf("status %d, want %d, or leaked key", w.Code, status)
		}
	}
	plain, _ := seedAPIKey(t, repo, 1, "test")
	if w := requestWithAPIKey(h, "PUT", path, body, plain); w.Code != 401 {
		t.Fatalf("api key %d", w.Code)
	}
	const origin = "http://example.com"
	put("member-session", origin, body, 403)
	put(HandlerTestSessionID, "https://elsewhere.example", body, 403)
	put(HandlerTestSessionID, origin, `{"key":" "}`, 400)
	if store.writes != 0 {
		t.Fatal("unexpected save")
	}
	check := func(open bool) {
		w := request(h, "GET", "/api/ai/credits", "")
		s := w.Body.String()
		if w.Code != 200 || !strings.Contains(s, "claude-test") || !strings.Contains(s, "canSaveOpenAIKey") || strings.Contains(s, "gpt-test") != open || strings.Contains(s, key) {
			t.Fatal("invalid credits or leaked key")
		}
	}
	check(false)
	put(HandlerTestSessionID, origin, body, 204)
	if store.writes != 1 || store.value != key {
		t.Fatal("missing save")
	}
	check(true)
	put(HandlerTestSessionID, origin, body, 409)
	if store.writes != 1 {
		t.Fatal("overwritten")
	}
	store.err = errors.New(key)
	put(HandlerTestSessionID, origin, body, 503)
	check(false)
	if w := requestWithCookie(h, "GET", "/api/ai/credits", "", "member-session"); strings.Contains(w.Body.String(), "canSaveOpenAIKey") {
		t.Error("member sees key setting")
	}
}
