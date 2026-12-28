package kanban

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func (r *memoryRepo) lockAIKey(context.Context, string) (func(), error) {
	r.keyMu.Lock()
	return r.keyMu.Unlock, nil
}
func testKeyProbe(h *handler) {
	h.probeKey = func(_ context.Context, provider, key string) keyState {
		if strings.HasSuffix(key, "expired") {
			return keyInvalid
		}
		if strings.HasSuffix(key, "unknown") {
			return keyUnknown
		}
		return keyActive
	}
}
func TestClaudeKeySettings(t *testing.T) {
	const path = "/api/ai/claude-key"
	const sample = "sk-ant-sample-only"
	store := &testKeyStore{}
	repo := newToolFixture(t).repo
	h := NewHandler(repo, testKeyProbe, func(h *handler) { h.claudeStore = store })
	status := func(want string) {
		t.Helper()
		w := request(h, "GET", path, "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"`+want+`"`) || strings.Contains(w.Body.String(), "sk-") {
			t.Fatalf("status expected %s got %d", want, w.Code)
		}
	}
	put := func(k string, want int) {
		t.Helper()
		r := httptest.NewRequest("PUT", path, strings.NewReader(`{"key":"`+k+`"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://example.com")
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "sk-") {
			t.Fatalf("status %d want %d or leaked key", w.Code, want)
		}
	}
	status("missing")
	put("sk-example-only", 400)
	put(sample+"expired", 400)
	put(sample+"unknown", 503)
	store.value = sample + "unknown"
	status("unknown")
	put(sample, 503)
	store.value = sample + "expired"
	status("invalid")
	put(sample, 204)
	status("active")
	put(sample, 409)
	if store.writes != 1 || store.value != sample {
		t.Fatal("unexpected write")
	}
}

func TestAIKeyHeadIsReadOnly(t *testing.T) {
	for _, provider := range []string{"claude", "openai"} {
		store := &testKeyStore{}
		h := NewHandler(fresh(), testKeyProbe, func(h *handler) { h.claudeStore = store; h.openAIStore = store })
		key := "sk-sample-only"
		if provider == "claude" {
			key = "sk-ant-example"
		}
		r := httptest.NewRequest("HEAD", "/api/ai/"+provider+"-key", strings.NewReader(`{"key":"`+key+`"}`))
		r.Header.Set("Origin", "http://example.com")
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		h.ServeHTTP(httptest.NewRecorder(), r)
		if store.writes != 0 {
			t.Fatal("HEAD mutated store")
		}
	}
}

func TestAIKeyConcurrentSave(t *testing.T) {
	h := handler{repo: fresh()}
	testKeyProbe(&h)
	store := &testKeyStore{}
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); h.replaceKey(context.Background(), "openai", store, "sk-sample-only") }()
	}
	wg.Wait()
	if store.writes != 1 {
		t.Fatal("overwritten")
	}
}
