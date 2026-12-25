package aicall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"

	"scrumboard/internal/kanban"
)

func TestKindOfStatus(t *testing.T) {
	for status, want := range map[int]string{400: KindInvalidRequest, 401: KindAuth, 403: KindAuth, 404: KindInvalidRequest,
		429: KindRateLimit, 499: KindInvalidRequest, 500: KindServer, 529: KindServer} {
		if got := KindOfStatus(status); got != want {
			t.Errorf("%d: %s, want %s", status, got, want)
		}
	}
}

func TestFromTransport(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"deadline":  {fmt.Errorf("x: %w", context.DeadlineExceeded), KindTimeout},
		"cancelled": {fmt.Errorf("x: %w", context.Canceled), KindTimeout},
		"network":   {&net.OpError{Op: "dial", Err: errors.New("refused")}, KindConnect},
		"other":     {io.ErrUnexpectedEOF, KindInvalidOutput},
	} {
		got := FromTransport(tc.err)
		if got.Kind != tc.want || got.Status != 0 || errors.Unwrap(got) != nil {
			t.Errorf("%s: %+v, want %s", name, got, tc.want)
		}
	}
}

func TestUsageEstimatesAFailedCall(t *testing.T) {
	var empty Usage
	empty.EstimateFailedCall()
	if empty.In != 1 {
		t.Fatalf("a call with nothing sent counts as 1, got %d", empty.In)
	}
	u := Usage{In: 10, Out: 3}
	u.SentTurns("指示", []kanban.ChatTurn{{Role: kanban.AIRoleUser, Body: "本文", Images: []kanban.ChatImage{
		{MediaType: "image/png", Data: make([]byte, 30)}, {MediaType: "video/mp4", Data: make([]byte, 999)},
	}}})
	u.Sent("結果")
	u.EstimateFailedCall()
	if want := int64(10 + (2+2+9+40+2+3)/4); u.In != want || u.Out != 3 {
		t.Fatalf("in=%d want %d out=%d", u.In, want, u.Out)
	}
}

func TestRunTools(t *testing.T) {
	calls := make([]kanban.ToolCall, kanban.MaxToolCallsPerResponse+1)
	for i := range calls {
		calls[i] = kanban.ToolCall{ID: fmt.Sprint("c", i), Name: "n", Input: json.RawMessage(`{}`)}
	}
	var usage Usage
	ran := 0
	results, err := RunTools(t.Context(), calls, func(_ context.Context, c kanban.ToolCall) (string, error) { ran++; return "r-" + c.ID, nil }, &usage)
	if err != nil || ran != kanban.MaxToolCallsPerResponse || len(results) != len(calls) {
		t.Fatalf("ran=%d results=%d err=%v", ran, len(results), err)
	}
	if results[0] != (ToolResult{ID: "c0", Text: "r-c0"}) {
		t.Fatalf("first: %+v", results[0])
	}
	if last := results[len(results)-1]; !last.Refused || last.ID != calls[len(calls)-1].ID || last.Text != kanban.ToolResultTooManyCalls() {
		t.Fatalf("last: %+v", last)
	}
	boom := errors.New("db")
	if _, err := RunTools(t.Context(), calls, func(context.Context, kanban.ToolCall) (string, error) { return "", boom }, &usage); err != boom {
		t.Fatalf("the runner's error must come back as it is: %v", err)
	}
	var failure *Failure
	if _, err := RunTools(t.Context(), calls, nil, &usage); !errors.As(err, &failure) || failure.Kind != KindInvalidOutput {
		t.Fatalf("no runner: %v", err)
	}
}

func TestStreamsCall(t *testing.T) {
	for _, tc := range []struct {
		call, max int
		tools     bool
		want      bool
	}{{1, 4, true, false}, {1, 4, false, true}, {1, 1, true, true}, {2, 4, true, true}, {4, 4, true, true}} {
		if got := StreamsCall(tc.call, tc.max, tc.tools); got != tc.want {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}
