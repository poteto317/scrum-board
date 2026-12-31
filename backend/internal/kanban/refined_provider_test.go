package kanban

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

const proofreadPath = "/api/items/proofread"

type chosenFormatters struct{ configured, claude, sonnet, openAI *fakeFormatter }

func newChosenFormatters() chosenFormatters {
	return chosenFormatters{
		configured: &fakeFormatter{fn: ok("configured", "d")},
		claude:     &fakeFormatter{fn: ok("claude", "d")},
		sonnet:     &fakeFormatter{fn: ok("sonnet", "d")},
		openAI:     &fakeFormatter{fn: ok("openai", "d")},
	}
}

func (f chosenFormatters) models() []ProjectChatModel {
	c := &fakeProjectChatter{fn: answers("r", 1, 1)}
	return []ProjectChatModel{
		{Provider: AIProviderClaude, Model: "haiku", Chatter: c, Formatter: f.claude},
		{Provider: AIProviderClaude, Model: "sonnet", Chatter: c, Formatter: f.sonnet},
		{Provider: AIProviderOpenAI, Model: "gpt", Chatter: c, Formatter: f.openAI},
	}
}

func (f chosenFormatters) calls() int {
	return f.configured.callCount() + f.claude.callCount() + f.sonnet.callCount() + f.openAI.callCount()
}

func TestProofreadUsesTheChosenModel(t *testing.T) {
	for fields, want := range map[string]string{
		``:                                      "configured",
		`,"provider":"claude"`:                  "claude",
		`,"provider":"openai"`:                  "openai",
		`,"provider":"claude","model":"sonnet"`: "sonnet",
	} {
		f := newChosenFormatters()
		h := NewHandler(fresh(), WithItemFormatter(f.configured), WithProjectChatModels(f.models()...))
		w := request(h, "POST", proofreadPath, `{"title":"t"`+fields+`}`)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"`+want+`"`) || f.calls() != 1 {
			t.Errorf("%s: %d %s calls=%d", fields, w.Code, w.Body, f.calls())
		}
		// The draft the AI gets holds only the title and the description.
		for _, used := range []*fakeFormatter{f.configured, f.claude, f.sonnet, f.openAI} {
			if used.callCount() == 1 && used.drafts[0] != (Draft{Title: "t"}) {
				t.Errorf("%s: draft %+v", fields, used.drafts[0])
			}
		}
	}
}

func TestProofreadRejectsAWrongChoice(t *testing.T) {
	for _, fields := range []string{
		`"model":"sonnet"`, `"provider":"gemini"`, `"provider":""`,
		`"provider":"claude","model":""`, `"provider":"openai","model":"removed"`,
	} {
		f := newChosenFormatters()
		h := NewHandler(fresh(), WithItemFormatter(f.configured), WithProjectChatModels(f.models()...))
		if w := request(h, "POST", proofreadPath, `{"title":"t",`+fields+`}`); w.Code != 400 || f.calls() != 0 {
			t.Errorf("%s: %d %s", fields, w.Code, w.Body)
		}
	}
	f := newChosenFormatters()
	h := NewHandler(fresh(), WithItemFormatter(f.configured), WithProjectChatModels(f.models()...))
	if w := request(h, "POST", "/api/items/refined", `{"title":"t","provider":"openai"}`); w.Code != 400 || f.calls() != 0 {
		t.Errorf("refined: %d %s", w.Code, w.Body)
	}
}

// A hidden model or a provider without one is never replaced by another provider.
func TestProofreadNeverSendsTheDraftElsewhere(t *testing.T) {
	f := newChosenFormatters()
	repo := fresh()
	if err := repo.SetHiddenChatModels(t.Context(), 1, []ChatModelID{{Provider: AIProviderOpenAI, Model: "gpt"}}); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo, WithItemFormatter(f.configured), WithProjectChatModels(f.models()...))
	for fields, status := range map[string]int{
		`"provider":"openai"`:               http.StatusServiceUnavailable,
		`"provider":"openai","model":"gpt"`: http.StatusBadRequest,
	} {
		if w := request(h, "POST", proofreadPath, `{"title":"t",`+fields+`}`); w.Code != status || f.calls() != 0 {
			t.Errorf("%s: %d %s calls=%d", fields, w.Code, w.Body, f.calls())
		}
	}
}

func TestProofreadWithOnlyAStoredOpenAIKey(t *testing.T) {
	f := newChosenFormatters()
	h := NewHandler(fresh(), WithOpenAIKeyStore(&testKeyStore{value: "sk-sample-only"}, func(string) []ProjectChatModel {
		return f.models()[2:]
	}))
	if w := request(h, "GET", "/api/ai/credits", ""); !strings.Contains(w.Body.String(), `"formatConfigured":true`) {
		t.Fatalf("credits: %s", w.Body)
	}
	if w := request(h, "POST", proofreadPath, `{"title":"t","provider":"openai","model":"gpt"}`); w.Code != 200 || f.openAI.callCount() != 1 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := request(h, "POST", proofreadPath, `{"title":"t"}`); w.Code != 503 {
		t.Fatalf("no choice: %d %s", w.Code, w.Body)
	}
}

func TestProofreadRecordsTheUsageOfAFailedChoice(t *testing.T) {
	chosen := newChosenFormatters()
	chosen.openAI.fn = func(context.Context, Draft) (RefinedItem, int64, int64, error) {
		return RefinedItem{}, 11, 5, statusFailure{kind: "refusal", status: 200}
	}
	f := dailyMemory(t, WithProjectChatModels(chosen.models()...))
	route := dailyRoute{path: proofreadPath, body: `{"title":"t","provider":"openai"}`}
	if w := f.post(route); w.Code != 502 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	usage, err := f.repo.GetAIUsage(t.Context())
	if err != nil || usage.InputTokens != 11 || usage.OutputTokens != 5 {
		t.Fatalf("usage %+v %v", usage, err)
	}
	// The failed call counts towards the day.
	wantCode(t, f.post(route), 429, "ai_daily_limit")
	if f.used(AIDailyFormat) != 1 || chosen.openAI.callCount() != 1 {
		t.Fatalf("used=%d calls=%d", f.used(AIDailyFormat), chosen.openAI.callCount())
	}
}
