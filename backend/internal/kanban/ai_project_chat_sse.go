package kanban

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// projectChatWantsStream is true when the client asked for SSE on POST /ai-chat.
func projectChatWantsStream(r *http.Request) bool {
	if r.URL.Query().Get("stream") == "1" {
		return true
	}
	return strings.Contains(r.Header.Get("Accept"), "text/event-stream")
}

type projectChatSSE struct {
	w       http.ResponseWriter
	flusher http.Flusher
	started bool
}

func newProjectChatSSE(w http.ResponseWriter) *projectChatSSE {
	fl, _ := w.(http.Flusher)
	return &projectChatSSE{w: w, flusher: fl}
}

func (s *projectChatSSE) ensureStarted() {
	if s.started {
		return
	}
	s.started = true
	s.w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	s.w.Header().Set("Cache-Control", "no-cache")
	s.w.Header().Set("Connection", "keep-alive")
	s.w.Header().Set("X-Accel-Buffering", "no")
	s.w.WriteHeader(http.StatusOK)
}

func (s *projectChatSSE) writeEvent(event string, data any) error {
	s.ensureStarted()
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
		return err
	}
	if s.flusher != nil {
		s.flusher.Flush()
	}
	return nil
}

func (s *projectChatSSE) writeDelta(text string) error {
	return s.writeEvent("delta", map[string]string{"text": text})
}

func (s *projectChatSSE) writeDone(data map[string]any) error {
	return s.writeEvent("done", data)
}

func (s *projectChatSSE) writeFailure(failure projectChatFailure) error {
	code, message := projectChatFailureSSE(failure)
	return s.writeEvent("error", map[string]string{"code": code, "message": message})
}

func projectChatFailureSSE(failure projectChatFailure) (code, message string) {
	switch failure {
	case projectChatToolTimeout:
		return "ai_failed", msgProjectChatToolTimeout
	case projectChatModelFailed:
		return "ai_failed", msgAIChatFailed
	case projectChatToolFailed:
		return "server_error", "処理に失敗しました。時間をおいて再試行してください。"
	default:
		return "ai_failed", msgAIChatFailed
	}
}
