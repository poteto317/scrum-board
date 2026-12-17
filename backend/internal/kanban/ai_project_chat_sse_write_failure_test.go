package kanban

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// failingWriter is a client that went away: every Write fails once failFrom writes have gone through.
type failingWriter struct {
	*httptest.ResponseRecorder
	failFrom int
	writes   int
}

func (f *failingWriter) Write(p []byte) (int, error) {
	f.writes++
	if f.writes > f.failFrom {
		return 0, errors.New("client gone")
	}
	return f.ResponseRecorder.Write(p)
}

// A write that fails because the client is gone must not stop the chat: the question is kept
// and the answer is stored, as projectChatContext intends (WithoutCancel).
func TestProjectChatSSEWriteFailureStillStoresTheTurn(t *testing.T) {
	chatter := &fakeProjectChatter{fn: answers("Hello", 3, 4)}
	repo := fresh()
	h := NewHandler(repo, WithAIChat(chatter))
	w := &failingWriter{ResponseRecorder: httptest.NewRecorder(), failFrom: 0}
	r := httptest.NewRequest(http.MethodPost, projectChatPath(1)+"?stream=1", strings.NewReader(`{"message":"q"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	h.ServeHTTP(w, r)

	history := request(h, http.MethodGet, projectChatPath(1), "")
	if history.Code != http.StatusOK || !strings.Contains(history.Body.String(), "Hello") {
		t.Fatalf("the answer must be stored: status=%d body=%s", history.Code, history.Body.String())
	}
}

// After the first failed write the stream writes nothing more (delta, done or error), returns
// nil to the model loop, and warns once.
func TestProjectChatSSEStopsWritingAfterTheFirstFailure(t *testing.T) {
	logs := captureLogs(t)
	w := &failingWriter{ResponseRecorder: httptest.NewRecorder(), failFrom: 1}
	s := newProjectChatSSE(w)
	if err := s.writeDelta("a"); err != nil {
		t.Fatalf("first write goes through: %v", err)
	}
	for name, write := range map[string]func() error{
		"delta": func() error { return s.writeDelta("b") },
		"done":  func() error { return s.writeDone(map[string]any{"ok": true}) },
		"error": func() error { return s.writeFailure(projectChatModelFailed) },
	} {
		if err := write(); err != nil {
			t.Errorf("%s after a failure returns nil, got %v", name, err)
		}
	}
	// The write that failed is the only one counted after the first success; later events are not attempted.
	if w.writes != 2 {
		t.Fatalf("writes=%d, want 2 (one ok, one failed)", w.writes)
	}
	if got := strings.Count(logs.String(), "project chat stream write failed"); got != 1 {
		t.Fatalf("warnings=%d, want 1: %s", got, logs.String())
	}
}

type flushErrorWriter struct {
	*httptest.ResponseRecorder
	err error
}

func (f flushErrorWriter) FlushError() error { return f.err }

// A Flush that reports an error (through ResponseController) breaks the stream the same way.
func TestProjectChatSSEFlushErrorBreaksTheStream(t *testing.T) {
	captureLogs(t)
	w := flushErrorWriter{ResponseRecorder: httptest.NewRecorder(), err: errors.New("flush failed")}
	s := newProjectChatSSE(w)
	if err := s.writeDelta("a"); err != nil {
		t.Fatalf("a failed flush is not an error for the model loop: %v", err)
	}
	before := w.Body.Len()
	_ = s.writeDelta("b")
	if w.Body.Len() != before {
		t.Fatal("nothing is written after a failed flush")
	}
}

// A replace that went stale while the model was answering, after deltas were sent, ends the
// stream with an error event: a JSON body must not be appended to an event stream.
func TestPostProjectAIChatSSEReplaceStaleAfterDeltaIsAnErrorEvent(t *testing.T) {
	repo := &replaceCallRepo{memoryRepo: fresh(), replaceErr: ErrProjectAIReplaceStale}
	ctx := context.Background()
	c, err := repo.AppendProjectAITurn(ctx, 1, 1, nil, ProjectAITurn{Title: "t", UserBody: "q1", AssistantBody: "a1", InputTokens: 1, OutputTokens: 1})
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := repo.ListProjectAIMessages(ctx, 1, 1, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo, WithAIChat(&fakeProjectChatter{fn: answers("paid answer", 1, 1)}))
	body := fmt.Sprintf(`{"message":"edited","conversationId":%d,"replaceFromMessageId":%d}`, c.ID, msgs[0].ID)
	w := request(h, http.MethodPost, projectChatPath(1)+"?stream=1", body)
	out := w.Body.String()
	if !strings.Contains(out, "event: delta") || !strings.Contains(out, "event: error") || !strings.Contains(out, msgProjectChatReplaceInvalid) {
		t.Fatalf("want deltas then an error event: %s", out)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line != "" && !strings.HasPrefix(line, "event: ") && !strings.HasPrefix(line, "data: ") {
			t.Fatalf("stray line in the event stream: %q", line)
		}
	}
}

// A payload that cannot be encoded becomes a fixed error event instead of an empty stream.
func TestProjectChatSSEUnencodablePayloadIsAnErrorEvent(t *testing.T) {
	captureLogs(t)
	w := httptest.NewRecorder()
	s := newProjectChatSSE(w)
	if err := s.writeDone(map[string]any{"bad": make(chan int)}); err != nil {
		t.Fatalf("err=%v", err)
	}
	if out := w.Body.String(); !strings.Contains(out, "event: error") || !strings.Contains(out, `"code":"server_error"`) {
		t.Fatalf("body=%q", out)
	}
}
