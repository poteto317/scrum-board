package kanban

import (
	"fmt"
	"strings"
	"testing"
)

func TestProjectChatExactModel(t *testing.T) {
	var models []ProjectChatModel
	for _, provider := range []string{"claude", "openai"} {
		for _, name := range []string{"first", "second"} {
			c := &fakeProjectChatter{fn: answers(provider+"-"+name, 1, 1)}
			models = append(models, ProjectChatModel{Provider: provider, Model: name, Chatter: c})
		}
	}
	for _, m := range models {
		w := request(NewHandler(fresh(), WithProjectChatModels(models...)), "POST", projectChatPath(1), fmt.Sprintf(`{"message":"q","provider":%q,"model":%q}`, m.Provider, m.Model))
		if w.Code != 200 || !strings.Contains(w.Body.String(), m.Provider+"-"+m.Model) {
			t.Errorf("%s", w.Body)
		}
	}
	for _, body := range []string{`{"message":"q","model":"first"}`, `{"message":"q","provider":"claude","model":""}`, `{"message":"q","provider":"openai","model":"removed"}`} {
		limiter := &countingAIRateLimiter{allow: true}
		w := request(NewHandler(fresh(), WithProjectChatModels(models...), WithAIRateLimiter(limiter)), "POST", projectChatPath(1), body)
		if n, _ := limiter.counts(); w.Code != 400 || n != 0 || !strings.Contains(w.Body.String(), "選び直") {
			t.Errorf("%d %s", w.Code, w.Body)
		}
	}
	for _, m := range models {
		if m.Chatter.(*fakeProjectChatter).callCount() != 1 {
			t.Error("unexpected provider call")
		}
	}
}
