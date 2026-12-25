package kanban

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	msgNoProjectChatKey = "AIチャットが設定されていません。サーバーにANTHROPIC_API_KEYかOPENAI_API_KEYを設定してください。"
	msgNoItemChatKey    = "AIチャットが設定されていません。サーバーにANTHROPIC_API_KEYを設定してください。"
	msgNoSuchProvider   = "選んだAIは設定されていません。"
)

func claudeModel(c ProjectChatter) ProjectChatModel {
	return ProjectChatModel{Provider: AIProviderClaude, Model: "claude-test", Chatter: c}
}

func openAIModel(c ProjectChatter) ProjectChatModel {
	return ProjectChatModel{Provider: AIProviderOpenAI, Model: "gpt-test", Chatter: c}
}

func TestProjectChatModelsKeepTheirOrder(t *testing.T) {
	named, unnamed, openAI := &fakeProjectChatter{}, &fakeProjectChatter{}, &fakeProjectChatter{}
	both := []Option{WithAIChat(unnamed), WithProjectChatModels(openAIModel(openAI), claudeModel(named))}
	for name, tc := range map[string]struct {
		opts []Option
		want []ProjectChatModel
	}{
		"none":              {nil, nil},
		"WithAIChat alone":  {[]Option{WithAIChat(unnamed)}, []ProjectChatModel{{Provider: AIProviderClaude, Chatter: unnamed}}},
		"an item chat only": {[]Option{WithAIChat(&fakeChatter{})}, nil},
		"both":              {both, []ProjectChatModel{claudeModel(named), openAIModel(openAI)}},
		"both, reversed":    {[]Option{both[1], both[0]}, []ProjectChatModel{claudeModel(named), openAIModel(openAI)}},
		"OpenAI alone":      {[]Option{WithProjectChatModels(openAIModel(openAI))}, []ProjectChatModel{openAIModel(openAI)}},
	} {
		var h handler
		for _, opt := range tc.opts {
			opt(&h)
		}
		if !slices.Equal([]ProjectChatModel(h.projectModels), tc.want) {
			t.Errorf("%s: %+v, want %+v", name, h.projectModels, tc.want)
		}
	}
}

// 選んだ方だけが答える。JSON と SSE の両方で同じ。
func TestProjectChatAsksTheChosenProvider(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, tc := range []struct {
			field, models, want string // the answer, or the refusal
			status              int
		}{
			{"", "both", "claude", 200},
			{`,"provider":null`, "both", "claude", 200},
			{`,"provider":"claude"`, "both", "claude", 200},
			{`,"provider":"openai"`, "both", "openai", 200},
			{"", "openai", "openai", 200},
			{`,"provider":"openai"`, "openai", "openai", 200},
			{`,"provider":"claude"`, "openai", msgNoSuchProvider, 503},
			{`,"provider":"openai"`, "claude", msgNoSuchProvider, 503},
			{"", "none", msgNoProjectChatKey, 503},
			{`,"provider":"openai"`, "none", msgNoProjectChatKey, 503},
			{`,"provider":""`, "both", msgProjectChatProviderInvalid, 400},
			{`,"provider":"OpenAI"`, "both", msgProjectChatProviderInvalid, 400},
			{`,"provider":"gemini"`, "none", msgProjectChatProviderInvalid, 400},
		} {
			t.Run(fmt.Sprint(tc.models, tc.field, stream), func(t *testing.T) {
				chatters := map[string]*fakeProjectChatter{"claude": {fn: answers("claude", 1, 1)}, "openai": {fn: answers("openai", 1, 1)}}
				var models []ProjectChatModel
				if tc.models == "both" || tc.models == "claude" {
					models = append(models, claudeModel(chatters["claude"]))
				}
				if tc.models == "both" || tc.models == "openai" {
					models = append(models, openAIModel(chatters["openai"]))
				}
				limiter := &countingAIRateLimiter{allow: true}
				path := projectChatPath(1)
				if stream {
					path += "?stream=1"
				}
				w := request(NewHandler(fresh(), WithProjectChatModels(models...), WithAIRateLimiter(limiter)), "POST", path, `{"message":"q"`+tc.field+`}`)
				if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
					t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
				}
				for name, c := range chatters {
					if want := tc.status == 200 && name == tc.want; (c.callCount() == 1) != want || c.callCount() > 1 {
						t.Errorf("%s was called %d times", name, c.callCount())
					}
				}
				if tries, _ := limiter.counts(); tc.status != 200 && tries != 0 {
					t.Errorf("a refused chat must not use up a reservation: %d", tries)
				}
				if tc.status == 503 && decodeError(t, w).Code != "ai_not_configured" {
					t.Errorf("code: %s", w.Body.String())
				}
			})
		}
	}
}

// 1 日の件数は、どちらを選んでも同じ 1 つの枠から減る。
func TestTheDailyLimitIsSharedByTheProviders(t *testing.T) {
	limits := DefaultAILimits()
	limits.ChatPerDay = 2
	openAI := &fakeProjectChatter{fn: answers("openai", 1, 1)}
	f := dailyMemory(t, WithAILimits(limits), WithProjectChatModels(openAIModel(openAI)))
	post := func(provider string) *http.Response {
		return requestWithCookie(f.h, "POST", projectChatPath(1), `{"message":"q","provider":"`+provider+`"}`, f.session).Result()
	}
	if a, b := post("claude"), post("openai"); a.StatusCode != 200 || b.StatusCode != 200 {
		t.Fatalf("%d %d", a.StatusCode, b.StatusCode)
	}
	for _, provider := range []string{"claude", "openai"} {
		if res := post(provider); res.StatusCode != 429 {
			t.Errorf("%s: %d", provider, res.StatusCode)
		}
	}
	if f.project.callCount() != 1 || openAI.callCount() != 1 || f.used(AIDailyChat) != 2 {
		t.Fatalf("claude=%d openai=%d used=%d", f.project.callCount(), openAI.callCount(), f.used(AIDailyChat))
	}
}

func TestAICreditsTellWhatCanBeUsed(t *testing.T) {
	chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
	formatter := WithItemFormatter(&fakeFormatter{fn: ok("t", "d")})
	for name, tc := range map[string]struct {
		opts       []Option
		configured bool
		want       string
	}{
		"nothing": {nil, false, `[] false`},
		"Claude":  {[]Option{WithAIChat(chatter), WithProjectChatModels(claudeModel(chatter)), formatter}, true, `[{"provider":"claude","model":"claude-test"}] true`},
		"OpenAI":  {[]Option{WithProjectChatModels(openAIModel(chatter))}, true, `[{"provider":"openai","model":"gpt-test"}] false`},
		"both": {[]Option{WithAIChat(chatter), WithProjectChatModels(openAIModel(chatter), claudeModel(chatter)), formatter}, true,
			`[{"provider":"claude","model":"claude-test"},{"provider":"openai","model":"gpt-test"}] true`},
	} {
		h := NewHandler(fresh(), tc.opts...)
		var credits struct {
			Configured       bool            `json:"configured"`
			ChatModels       json.RawMessage `json:"chatModels"`
			FormatConfigured *bool           `json:"formatConfigured"`
		}
		if err := json.Unmarshal(request(h, "GET", "/api/ai/credits", "").Body.Bytes(), &credits); err != nil {
			t.Fatal(err)
		}
		if credits.FormatConfigured == nil {
			t.Fatalf("%s: formatConfigured is missing", name)
		}
		if got := fmt.Sprintf("%s %v", credits.ChatModels, *credits.FormatConfigured); got != tc.want || credits.Configured != tc.configured {
			t.Errorf("%s: %s configured=%v", name, got, credits.Configured)
		}
		if usage := request(h, "GET", "/api/ai/usage", "").Body.String(); !strings.Contains(usage, fmt.Sprintf(`"configured":%v`, tc.configured)) {
			t.Errorf("%s: usage %s", name, usage)
		}
	}
}

func TestTheItemChatStaysClaudeOnly(t *testing.T) {
	repo := fresh()
	card, err := repo.CreateItem(context.Background(), ItemInput{ColumnID: 1, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	openAI := &fakeProjectChatter{fn: answers("ok", 1, 1)}
	w := request(NewHandler(repo, WithProjectChatModels(openAIModel(openAI))), "POST", fmt.Sprintf("/api/items/by-number/%d/ai-chat?projectId=1", card.Number), `{"message":"q"}`)
	if e := decodeError(t, w); w.Code != 503 || e.Code != "ai_not_configured" || e.Message != msgNoItemChatKey {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

type codedFailure struct{ code string }

func (codedFailure) Error() string          { return "SENTINEL-UPSTREAM" }
func (codedFailure) FailureKind() string    { return "auth" }
func (codedFailure) UpstreamStatus() int    { return 401 }
func (f codedFailure) UpstreamCode() string { return f.code }

func TestAFailedProjectChatLogsTheProvider(t *testing.T) {
	for _, stream := range []string{"", "?stream=1"} {
		for _, code := range []string{"invalid_api_key", ""} {
			logs := captureLogs(t)
			openAI := &fakeProjectChatter{fn: func(context.Context, string, []ChatTurn, ToolRunner) (string, int64, int64, error) {
				return "", 1, 0, codedFailure{code}
			}}
			w := request(NewHandler(fresh(), WithProjectChatModels(openAIModel(openAI))), "POST", projectChatPath(1)+stream, `{"message":"q"}`)
			got := logs.String()
			for _, want := range []string{"ai chat failed", "auth", "401", "openai", "gpt-test"} {
				if !strings.Contains(got, want) {
					t.Errorf("%q %q: %s is not logged: %s", stream, code, want, got)
				}
			}
			if strings.Contains(got, "upstream_code") != (code != "") || !strings.Contains(got, code) {
				t.Errorf("%q %q: %s", stream, code, got)
			}
			if all := got + w.Body.String(); strings.Contains(all, "SENTINEL") || strings.Contains(w.Body.String(), "invalid_api_key") {
				t.Errorf("leaked: %s", all)
			}
		}
	}
}
