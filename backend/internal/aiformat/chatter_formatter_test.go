package aiformat_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"scrumboard/internal/aiformat"
	"scrumboard/internal/kanban"
)

type stubChatter struct {
	answer string
	err    error

	system string
	turns  []kanban.ChatTurn
	tools  int
	calls  int
}

func (s *stubChatter) ChatWithTools(_ context.Context, system string, messages []kanban.ChatTurn, tools []kanban.ChatTool, _ kanban.ToolRunner, maxModelCalls int) (string, int64, int64, error) {
	s.system, s.turns, s.tools, s.calls = system, messages, len(tools), maxModelCalls
	return s.answer, 7, 3, s.err
}

func TestFromChatterAsksOnceWithoutTools(t *testing.T) {
	const answer = `{"title":"T","description":"D"}`
	for _, text := range []string{answer, "```json\n" + answer + "\n```", "```\n" + answer + "\n```"} {
		c := &stubChatter{answer: text}
		item, in, out, err := aiformat.FromChatter(c).Format(context.Background(), kanban.Draft{Title: "t", Description: "d"})
		if err != nil || item.Title != "T" || item.Description != "D" || in != 7 || out != 3 {
			t.Fatalf("%q: %+v %d %d %v", text, item, in, out, err)
		}
		if c.system == "" || c.tools != 0 || c.calls != 1 || len(c.turns) != 1 ||
			c.turns[0].Role != kanban.AIRoleUser || !strings.Contains(c.turns[0].Body, `"title":"t"`) {
			t.Fatalf("request: %q %+v tools=%d calls=%d", c.system, c.turns, c.tools, c.calls)
		}
	}
}

func TestFromChatterKeepsTokensOnFailure(t *testing.T) {
	_, in, out, err := aiformat.FromChatter(&stubChatter{answer: "はい、整えました。"}).Format(context.Background(), kanban.Draft{Title: "t"})
	var failure kanban.FormatFailure
	if !errors.As(err, &failure) || failure.FailureKind() != "invalid_output" || in != 7 || out != 3 {
		t.Fatalf("invalid output: %d %d %v", in, out, err)
	}
	upstream := &aiformat.Failure{Kind: "refusal"}
	_, in, out, err = aiformat.FromChatter(&stubChatter{err: upstream}).Format(context.Background(), kanban.Draft{Title: "t"})
	if !errors.Is(err, upstream) || in != 7 || out != 3 {
		t.Fatalf("chatter failure: %d %d %v", in, out, err)
	}
}
