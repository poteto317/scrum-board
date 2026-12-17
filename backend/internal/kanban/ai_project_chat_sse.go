package kanban

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
)

// ProjectChatWantsStream is true when the client asked for SSE on POST /ai-chat. It is the one
// rule for "this request is a stream": the handler answers with SSE by it, and the server wiring
// keeps such a request out of http.TimeoutHandler (which buffers and cannot flush) by it.
func ProjectChatWantsStream(r *http.Request) bool {
	if r.URL.Query().Get("stream") == "1" {
		return true
	}
	return strings.Contains(r.Header.Get("Accept"), "text/event-stream")
}

// projectChatSSE writes the events of one chat. Once a write or flush fails (the client is gone),
// it is broken: nothing more is written and every write reports success, so the model loop and
// the storing of the turn go on (the question is kept even when the panel was closed).
// The server_error event: what the stream says when its own work failed.
const (
	sseServerErrorCode    = "server_error"
	sseServerErrorMessage = "処理に失敗しました。時間をおいて再試行してください。"
)

type projectChatSSE struct {
	w       http.ResponseWriter
	rc      *http.ResponseController
	started bool
	broken  bool
}

func newProjectChatSSE(w http.ResponseWriter) *projectChatSSE {
	return &projectChatSSE{w: w, rc: http.NewResponseController(w)}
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

// writeEvent writes one event and flushes it. A client that is gone is not an error for the
// caller (see projectChatSSE: the stream breaks and later events are dropped). A payload that
// cannot be encoded is found before anything is sent and becomes a fixed error event, so the
// stream never ends silently; it is reported as an error only if even that cannot be encoded.
func (s *projectChatSSE) writeEvent(event string, data any) error {
	if s.broken {
		return nil
	}
	payload, err := json.Marshal(data)
	if err != nil {
		slog.Error("project chat stream payload not encodable", "event", event, "error", err)
		event = "error"
		payload, err = json.Marshal(map[string]string{"code": sseServerErrorCode, "message": sseServerErrorMessage})
		if err != nil {
			return err
		}
	}
	s.ensureStarted()
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
		s.breakStream(err)
		return nil
	}
	// Flush through the ResponseController so a wrapper that reports the error (FlushError) is heard;
	// a writer that cannot flush at all (ErrNotSupported) is not a failure.
	if err := s.rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.breakStream(err)
	}
	return nil
}

// breakStream stops the stream for good and warns once (nothing is written after it).
func (s *projectChatSSE) breakStream(err error) {
	s.broken = true
	slog.Warn("project chat stream write failed", "error", err)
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
		return sseServerErrorCode, sseServerErrorMessage
	default:
		return "ai_failed", msgAIChatFailed
	}
}
