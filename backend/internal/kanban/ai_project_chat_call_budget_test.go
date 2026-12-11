package kanban

import (
	"net/http"
	"strings"
	"testing"
)

func TestProjectChatModelCallBudget(t *testing.T) {
	const c = int64(1000)
	limited := func(used, limit int64) AIUsage {
		return AIUsage{InputTokens: used, LimitTokens: &limit}
	}
	cases := []struct {
		name    string
		usage   AIUsage
		perCall int64
		want    int
	}{
		{"no limit", AIUsage{InputTokens: 1 << 40}, c, maxProjectChatModelCalls},
		{"exactly one call left", limited(0, 1*c), c, 1},
		{"exactly two calls left", limited(0, 2*c), c, 2},
		{"exactly four calls left", limited(0, 4*c), c, 4},
		{"exactly five calls left", limited(0, 5*c), c, 4},
		{"just under one call", limited(0, 1*c-1), c, 1},
		{"just under two calls", limited(0, 2*c-1), c, 1},
		{"just under four calls", limited(0, 4*c-1), c, 3},
		{"just under five calls", limited(0, 5*c-1), c, 4},
		{"one token left", limited(0, 1), c, 1},
		{"nothing left (used = limit)", limited(c, c), c, 1},
		{"over the limit (used > limit)", limited(2*c, c), c, 1},
		{"no estimate", limited(0, 10*c), 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := projectChatModelCallBudget(tc.usage, tc.perCall); got != tc.want {
				t.Fatalf("budget = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestProjectChatCallEstimate(t *testing.T) {
	// 8 runes -> (8+3)/4 = 2 input tokens, plus 100 of output.
	if got := projectChatCallEstimate("sys", []ChatTurn{{Body: "hello"}}, 100); got != 102 {
		t.Fatalf("estimate = %d, want 102", got)
	}
}

func TestProjectAIChatCallsOnceWhenCreditNearlyUsed(t *testing.T) {
	post := func(t *testing.T, h http.Handler, stream bool) {
		t.Helper()
		path := projectChatPath(1)
		if stream {
			path += "?stream=1"
		}
		w := request(h, http.MethodPost, path, `{"message":"q"}`)
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		if stream && !strings.Contains(w.Body.String(), "event: done") {
			t.Fatalf("missing done: %s", w.Body.String())
		}
	}
	t.Run("json", func(t *testing.T) {
		repo := fresh()
		setCreditLeft(t, repo, 500, 100) // less than one call
		chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
		post(t, NewHandler(repo, WithAIChat(chatter)), false)
		if chatter.maxCalls[0] != 1 {
			t.Fatalf("maxModelCalls = %d, want 1", chatter.maxCalls[0])
		}
	})
	t.Run("sse with a streamer", func(t *testing.T) {
		repo := fresh()
		setCreditLeft(t, repo, 500, 100)
		chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
		post(t, NewHandler(repo, WithAIChat(chatter)), true)
		if chatter.maxCalls[0] != 1 {
			t.Fatalf("maxModelCalls = %d, want 1", chatter.maxCalls[0])
		}
	})
	t.Run("sse without a streamer", func(t *testing.T) {
		repo := fresh()
		setCreditLeft(t, repo, 500, 100)
		inner := &fakeProjectChatter{fn: answers("ok", 1, 1)}
		post(t, NewHandler(repo, WithAIChat(nonStreamingProjectChatter{inner: inner})), true)
		if inner.maxCalls[0] != 1 {
			t.Fatalf("maxModelCalls = %d, want 1", inner.maxCalls[0])
		}
	})
	t.Run("no limit", func(t *testing.T) {
		chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
		post(t, NewHandler(fresh(), WithAIChat(chatter)), false)
		if chatter.maxCalls[0] != maxProjectChatModelCalls {
			t.Fatalf("maxModelCalls = %d, want %d", chatter.maxCalls[0], maxProjectChatModelCalls)
		}
	})
}

func TestProjectAIChatBudgetUsesConfiguredMaxOutput(t *testing.T) {
	const left = 10000
	cases := []struct {
		name string
		opts []Option
		want int
	}{
		{"default output", nil, 2},
		{"configured larger output", []Option{WithAILimits(AILimits{ChatMaxOutputTokens: 16000})}, 1},
		{"zero does not override", []Option{WithAILimits(AILimits{})}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := fresh()
			setCreditLeft(t, repo, 500, left)
			chatter := &fakeProjectChatter{fn: answers("ok", 1, 1)}
			h := NewHandler(repo, append([]Option{WithAIChat(chatter)}, tc.opts...)...)
			if w := postProjectChat(h, 1, `{"message":"q"}`); w.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			perCall := projectChatCallEstimate(chatter.systems[0], chatter.turns[0], DefaultAIChatMaxOutputTokens)
			if !(2*perCall <= left && left < 3*perCall) {
				t.Fatalf("test premise: one call with the default output is %d tokens", perCall)
			}
			if chatter.maxCalls[0] != tc.want {
				t.Fatalf("maxModelCalls = %d, want %d", chatter.maxCalls[0], tc.want)
			}
		})
	}
}
