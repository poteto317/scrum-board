package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"scrumboard/internal/kanban"
	"scrumboard/internal/openaichat"
)

// Every offered model can tidy a Todo draft, with the output limit of proofreading, not of the chat.
func TestEveryChatModelHasAFormatterWithTheFormatLimit(t *testing.T) {
	isolate(t)
	sent := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		model, _ := body["model"].(string)
		sent[model] = body
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{}`)
	}))
	defer srv.Close()
	getenv := getenvFrom(map[string]string{
		"ANTHROPIC_API_KEY": secretKey, "ANTHROPIC_MODEL": "a", "ANTHROPIC_CHAT_MODELS": "a2",
		"OPENAI_API_KEY": secretKey, "OPENAI_MODEL": "o", "OPENAI_CHAT_MODELS": "o2",
	})
	claude := []option.RequestOption{option.WithBaseURL(srv.URL)}
	models := projectChatModels(getenv, newChatter(getenv, 100, claude...), 100, claude, openaichat.WithURL(srv.URL))
	if len(models) != 4 {
		t.Fatalf("%+v", models)
	}
	for _, m := range models {
		if m.Formatter == nil {
			t.Fatalf("%s has no formatter", m.Model)
		}
		_, _, _, err := m.Formatter.Format(context.Background(), kanban.Draft{Title: "t"})
		limit := "max_tokens"
		if m.Provider == kanban.AIProviderOpenAI {
			limit = "max_output_tokens"
		}
		if err == nil || sent[m.Model][limit] != 8192.0 {
			t.Errorf("%s: err=%v sent=%v", m.Model, err, sent[m.Model][limit])
		}
		// Only the configured Claude model asks for low effort and the output schema.
		if m.Provider == kanban.AIProviderClaude {
			if _, schema := sent[m.Model]["output_config"]; schema != (m.Model == "a") {
				t.Errorf("%s: output_config=%v", m.Model, sent[m.Model]["output_config"])
			}
		}
	}
}
