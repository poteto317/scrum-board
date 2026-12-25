package openaichat

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"scrumboard/internal/aicall"
)

func collect(into *[]string) func(string) error {
	return func(text string) error { *into = append(*into, text); return nil }
}

// 最初の呼び出しの文はツールの前置きなので流さない。2 回目からの回答だけを流す。
func TestOnlyTheAnswerIsStreamed(t *testing.T) {
	f := newFake(t,
		sse(textDelta(0, "調べます"), done(0, message("", "調べます")), done(1, toolCall(1, `{}`)), completed),
		sse(textDelta(0, "回"), textDelta(0, ""), textDelta(0, "答"), done(0, message("", "回答")), completed),
	)
	var got []string
	text, _, _, err := ask(f.chatter(), toolResult("r"), 4, collect(&got))
	if err != nil || text != "回答" || strings.Join(got, "|") != "回|答" {
		t.Fatalf("%q %q %v", text, got, err)
	}
}

func TestTheOnlyCallIsStreamed(t *testing.T) {
	f := newFake(t, sse(textDelta(0, "回答"), done(0, message("", "回答")), completed))
	var one, noTools []string
	if _, _, _, err := ask(f.chatter(), toolResult("r"), 1, collect(&one)); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.chatter().ChatWithToolsStreaming(t.Context(), "s", userTurns("q"), nil, nil, 4, collect(&noTools)); err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 || len(noTools) != 1 {
		t.Fatalf("last call: %q, no tools: %q", one, noTools)
	}
}

func TestCommentaryIsNotTheAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		events       []string
		text, stream string
	}{
		"commentary and answer": {[]string{
			added(0, message(phaseCommentary, "")), textDelta(0, "考え中"), done(0, message(phaseCommentary, "考え中")),
			added(1, message("final_answer", "")), textDelta(1, "回答"), done(1, message("final_answer", "回答")),
		}, "回答", "回答"},
		"commentary only": {[]string{
			added(0, message(phaseCommentary, "")), textDelta(0, "説明"), done(0, message(phaseCommentary, "説明")),
		}, "説明", ""},
		"two messages": {[]string{
			added(0, message("", "")), textDelta(0, "前"), done(0, message("", "前")), textDelta(1, "後"), done(1, message("", "後")),
		}, "前後", "前後"},
	} {
		var got []string
		text, _, _, err := ask(newFake(t, sse(append(tc.events, completed)...)).chatter(), toolResult("r"), 1, collect(&got))
		if err != nil || text != tc.text || strings.Join(got, "") != tc.stream {
			t.Errorf("%s: %q %q %v", name, text, got, err)
		}
	}
}

func TestADeltaErrorComesBackAsItIs(t *testing.T) {
	gone := errors.New("client gone")
	f := newFake(t, sse(textDelta(0, "a"), done(0, message("", "a")), completed))
	_, in, _, err := ask(f.chatter(), toolResult("r"), 1, func(string) error { return gone })
	if err != gone || in != estimate("SYSTEM"+question) {
		t.Fatalf("err=%v in=%d", err, in)
	}
}

func TestEventFormats(t *testing.T) {
	raw := func(body string) step {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
	}
	item, end := done(0, message("", "ok")), completed
	for name, body := range map[string]string{
		"CRLF":               "event: a\r\ndata: " + item + "\r\n\r\ndata: " + end + "\r\n\r\n",
		"no space":           "data:" + item + "\n\ndata:" + end + "\n\n",
		"comment and [DONE]": ": ping\n\ndata: [DONE]\n\ndata: {\"type\":\"response.new_kind\",\"delta\":{\"a\":1}}\n\ndata: " + item + "\n\ndata: " + end + "\n\n",
		"split data":         "data: " + strings.Replace(item, `,"output_index"`, "\ndata: ,\"output_index\"", 1) + "\n\ndata: " + end + "\n\n",
		"no last blank line": "data: " + item + "\n\ndata: " + end,
	} {
		if text, _, _, err := ask(newFake(t, raw(body)).chatter(), toolResult("r"), 1, nil); err != nil || text != "ok" {
			t.Errorf("%s: %q %v", name, text, err)
		}
	}
}

func TestTooLargeAnswersStop(t *testing.T) {
	big := strings.Repeat("a", 1<<20)
	many := func(w http.ResponseWriter, _ *http.Request) {
		for range 40 {
			if _, err := io.WriteString(w, "data: "+textDelta(0, big)+"\n\n"); err != nil {
				return
			}
		}
		_, _ = io.WriteString(w, "data: "+done(0, message("", "ok"))+"\n\ndata: "+completed+"\n\n")
	}
	for name, step := range map[string]step{
		"one event": sse(done(0, message("", strings.Repeat("a", maxEventBytes))), completed),
		"in total":  many,
	} {
		_, _, _, err := ask(newFake(t, step).chatter(), toolResult("r"), 1, nil)
		if got := failureOf(t, err); got != (aicall.Failure{Kind: "invalid_output"}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// Just under the limit of one event is fine.
	text, _, _, err := ask(newFake(t, sse(done(0, message("", strings.Repeat("a", maxEventBytes-1000))), completed)).chatter(), toolResult("r"), 1, nil)
	if err != nil || len(text) != maxEventBytes-1000 {
		t.Fatalf("len=%d err=%v", len(text), err)
	}
}
