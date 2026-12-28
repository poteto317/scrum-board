package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"scrumboard/internal/kanban"
)

func TestExtraClaudeUsesConfiguredEndpoint(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Model string `json:"model"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "second" {
			t.Error("wrong model")
		}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	env := getenvFrom(map[string]string{"ANTHROPIC_API_KEY": "fake", "ANTHROPIC_CHAT_MODELS": "second"})
	opts := []option.RequestOption{option.WithBaseURL(srv.URL)}
	models := projectChatModels(env, newChatter(env, 200, opts...), 200, opts)
	_, _, _, err := models[1].Chatter.ChatWithTools(t.Context(), "s", []kanban.ChatTurn{{Role: kanban.AIRoleUser, Body: "q"}}, nil, nil, 1)
	if err == nil || calls.Load() != 1 {
		t.Fatal("expected one request to the configured endpoint")
	}
}

func TestStoredKeyDisablesStaticOpenAIFallback(t *testing.T) {
	env := getenvFrom(map[string]string{
		"ANTHROPIC_API_KEY":  "fake-claude",
		"OPENAI_API_KEY":     "fake-static",
		"OPENAI_CHAT_SECRET": "projects/test/secrets/chat",
		"OPENAI_CHAT_MODELS": "second",
	})
	models := projectChatModels(env, newChatter(env, 200), 200, nil)
	if len(models) != 1 || models[0].Provider != kanban.AIProviderClaude {
		t.Fatal("only Claude should be available without reading the shared key")
	}
}

func TestAdditionalChatModels(t *testing.T) {
	env := getenvFrom(map[string]string{"ANTHROPIC_API_KEY": "a", "OPENAI_API_KEY": "b", "ANTHROPIC_MODEL": "c1", "OPENAI_MODEL": "o1", "ANTHROPIC_CHAT_MODELS": "c2,c1,, c2", "OPENAI_CHAT_MODELS": " o2, o3, o1"})
	var names []string
	for _, m := range projectChatModels(env, newChatter(env, 200), 200, nil) {
		names = append(names, m.Provider+"/"+m.Model)
	}
	if !reflect.DeepEqual(names, []string{"claude/c1", "claude/c2", "openai/o1", "openai/o2", "openai/o3"}) {
		t.Fatal(names)
	}
	if len(projectChatModels(getenvFrom(map[string]string{"OPENAI_CHAT_MODELS": "x"}), nil, 200, nil)) != 0 {
		t.Fatal("key missing")
	}
}
