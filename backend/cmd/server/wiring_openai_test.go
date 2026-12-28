package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"scrumboard/internal/kanban"
	"scrumboard/internal/openaichat"
)

func TestProjectChatModelsFollowTheKeys(t *testing.T) {
	isolate(t)
	const claude, openAI = "claude=claude-haiku-5-5", "openai=gpt-6-luna"
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"no key":      {nil, ""},
		"blank keys":  {map[string]string{"ANTHROPIC_API_KEY": " ", "OPENAI_API_KEY": "\n"}, ""},
		"Claude":      {map[string]string{"ANTHROPIC_API_KEY": secretKey, "OPENAI_MODEL": "m"}, claude},
		"OpenAI":      {map[string]string{"OPENAI_API_KEY": secretKey, "ANTHROPIC_MODEL": "m"}, openAI},
		"both":        {map[string]string{"ANTHROPIC_API_KEY": secretKey, "OPENAI_API_KEY": secretKey}, claude + " " + openAI},
		"both, named": {map[string]string{"ANTHROPIC_API_KEY": secretKey, "ANTHROPIC_MODEL": " a\n", "OPENAI_API_KEY": secretKey, "OPENAI_MODEL": " b\n"}, "claude=a openai=b"},
	} {
		getenv := getenvFrom(tc.env)
		var got []string
		for _, m := range projectChatModels(getenv, newChatter(getenv, 0), 0, nil) {
			if m.Chatter == nil {
				t.Errorf("%s: %s has no chatter", name, m.Provider)
			}
			got = append(got, m.Provider+"="+m.Model)
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
		// The same list through the real handler.
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/ai/credits", nil)
		r.AddCookie(&http.Cookie{Name: kanban.SessionCookieName, Value: kanban.HandlerTestSessionID})
		buildHandler(&projectChatRepo{}, getenv).ServeHTTP(w, r)
		var credits struct {
			ChatModels []struct{ Provider, Model string } `json:"chatModels"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &credits); err != nil || w.Code != 200 {
			t.Fatalf("%s: status=%d body=%s", name, w.Code, w.Body)
		}
		got = nil
		for _, m := range credits.ChatModels {
			got = append(got, m.Provider+"="+m.Model)
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%s: credits say %q, want %q", name, got, tc.want)
		}
	}
}

func TestTheOpenAIModelGetsTheKeyTheModelAndTheLimit(t *testing.T) {
	var auth string
	var sent map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&sent)
		_, _ = io.WriteString(w, `data: {"type":"response.output_item.done","output_index":0,"item":{"type":"message","content":[{"type":"output_text","text":"回答"}]}}

data: {"type":"response.completed","response":{"usage":{"input_tokens":1,"output_tokens":1}}}

`)
	}))
	defer srv.Close()
	models := projectChatModels(getenvFrom(map[string]string{"OPENAI_API_KEY": " " + secretKey + "\n", "OPENAI_MODEL": "gpt-x"}), nil, 1234, nil, openaichat.WithURL(srv.URL))
	if len(models) != 1 {
		t.Fatalf("%+v", models)
	}
	text, _, _, err := models[0].Chatter.ChatWithTools(context.Background(), "s", []kanban.ChatTurn{{Role: kanban.AIRoleUser, Body: "q"}}, nil, nil, 1)
	if err != nil || text != "回答" || auth != "Bearer "+secretKey || sent["model"] != "gpt-x" || sent["max_output_tokens"] != 1234.0 {
		t.Fatalf("%q %v auth ok=%v sent=%v", text, err, auth == "Bearer "+secretKey, sent)
	}
}
