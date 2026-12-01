package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProjectChatWantsStream(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat", nil)
	if projectChatWantsStream(req) {
		t.Fatal("default wants no stream")
	}
	req = httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat?stream=1", nil)
	if !projectChatWantsStream(req) {
		t.Fatal("stream=1")
	}
	req = httptest.NewRequest(http.MethodPost, "/api/projects/1/ai-chat", nil)
	req.Header.Set("Accept", "text/event-stream")
	if !projectChatWantsStream(req) {
		t.Fatal("accept event-stream")
	}
}

func TestPostProjectAIChatSSESuccess(t *testing.T) {
	chatter := &fakeProjectChatter{fn: answers("Hel lo", 3, 4)}
	h := NewHandler(fresh(), WithAIChat(chatter))
	w := request(h, http.MethodPost, projectChatPath(1)+"?stream=1", `{"message":"q"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type=%q", ct)
	}
	body := w.Body.String()
	if !strings.Contains(body, `event: delta`) || !strings.Contains(body, `"text":"H"`) {
		t.Fatalf("missing deltas: %s", body)
	}
	if !strings.Contains(body, `event: done`) {
		t.Fatalf("missing done: %s", body)
	}
	done := lastSSEData(t, body, "done")
	var payload map[string]any
	if err := json.Unmarshal([]byte(done), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["conversation"] == nil || payload["assistant"] == nil || payload["messages"] == nil {
		t.Fatalf("payload=%v", payload)
	}
}

func TestPostProjectAIChatSSEModelFailure(t *testing.T) {
	chatter := &fakeProjectChatter{fn: func(context.Context, string, []ChatTurn, ToolRunner) (string, int64, int64, error) {
		return "", 1, 0, errors.New("model down")
	}}
	h := NewHandler(fresh(), WithAIChat(chatter))
	w := request(h, http.MethodPost, projectChatPath(1)+"?stream=1", `{"message":"q"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `event: error`) || !strings.Contains(body, `"code":"ai_failed"`) || !strings.Contains(body, msgAIChatFailed) {
		t.Fatalf("body=%s", body)
	}
	if strings.Contains(body, msgProjectChatToolTimeout) {
		t.Fatalf("model failure must keep the old message: %s", body)
	}
}

func TestPostProjectAIChatSSEToolTimeout(t *testing.T) {
	repo := &failingToolRepo{memoryRepo: fresh(), searchErr: context.DeadlineExceeded}
	chatter := &fakeProjectChatter{fn: func(ctx context.Context, _ string, _ []ChatTurn, run ToolRunner) (string, int64, int64, error) {
		_, err := run(ctx, ToolCall{Name: toolSearchItems, Input: json.RawMessage(`{}`)})
		return "", 1, 0, err
	}}
	h := NewHandler(repo, WithAIChat(chatter))
	w := request(h, http.MethodPost, projectChatPath(1)+"?stream=1", `{"message":"q"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `event: error`) || !strings.Contains(body, `"code":"ai_failed"`) || !strings.Contains(body, msgProjectChatToolTimeout) {
		t.Fatalf("body=%s", body)
	}
}

func lastSSEData(t *testing.T, body, event string) string {
	t.Helper()
	var last string
	for _, block := range strings.Split(body, "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		var ev, data string
		for _, line := range strings.Split(block, "\n") {
			if strings.HasPrefix(line, "event: ") {
				ev = strings.TrimPrefix(line, "event: ")
			}
			if strings.HasPrefix(line, "data: ") {
				data = strings.TrimPrefix(line, "data: ")
			}
		}
		if ev == event {
			last = data
		}
	}
	if last == "" {
		t.Fatalf("no %s event in %q", event, body)
	}
	return last
}