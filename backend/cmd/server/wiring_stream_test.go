package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"scrumboard/internal/kanban"
)

func anthropicSSE(w http.ResponseWriter, event, data string) {
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	_ = http.NewResponseController(w).Flush()
}

// 本番と同じ配線（buildHandler）を通して、最初の delta がモデルの応答の終わりより前に届く。
// TimeoutHandler を通ると全部バッファされ、delta は done と一緒にしか届かない（#340）。
// 実チャッターは、ツールがあるとき 1 回目の呼び出しをストリームせず（JSON）、2 回目以降だけ
// delta を出す。そこで 1 回目はツール呼び出し（JSON）、2 回目をゲートで止めた SSE にする。
func TestProjectChatStreamReachesTheClientBeforeTheModelFinishes(t *testing.T) {
	isolate(t)
	gate := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(gate) }) }
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if streaming, _ := body["stream"].(bool); !streaming {
			w.Header().Set("Content-Type", "application/json")
			reply, _ := json.Marshal(map[string]any{
				"id": "msg_tool", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
				"content": []map[string]any{{"type": "tool_use", "id": "toolu_1", "name": "search_items",
					"input": map[string]any{"query": "期限"}}},
				"stop_reason": "tool_use", "stop_sequence": nil,
				"usage": map[string]any{"input_tokens": 5, "output_tokens": 2},
			})
			_, _ = w.Write(reply)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		anthropicSSE(w, "message_start", `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":3,"output_tokens":0}}}`)
		anthropicSSE(w, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		anthropicSSE(w, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"FIRST"}}`)
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
		anthropicSSE(w, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"SECOND"}}`)
		anthropicSSE(w, "content_block_stop", `{"type":"content_block_stop","index":0}`)
		anthropicSSE(w, "message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":4}}`)
		anthropicSSE(w, "message_stop", `{"type":"message_stop"}`)
	}))
	defer fake.Close()
	repo := &toolChatRepo{}
	api := httptest.NewServer(buildHandler(repo, getenvFrom(map[string]string{"ANTHROPIC_API_KEY": secretKey}), option.WithBaseURL(fake.URL)))
	defer api.Close()
	defer release() // declared after both Close defers, so it runs first and a failing test never waits on the gate

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, api.URL+"/api/projects/1/ai-chat?stream=1", strings.NewReader(`{"message":"期限は？"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: kanban.SessionCookieName, Value: kanban.HandlerTestSessionID})
	// A buffered response has no headers until the model is done, so the wait for them is capped too.
	client := &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 5 * time.Second}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("no response headers within 5s (buffered?): %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	lines := make(chan string, 64) // buffered so the reader never blocks after a failed test
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	next := func(what string) string {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Fatalf("stream ended before %s", what)
			}
			return l
		case <-time.After(5 * time.Second):
			t.Fatalf("nothing arrived within 5s: %s did not reach the client (buffered?)", what)
		}
		return ""
	}
	// The model is still waiting on the gate: only a flushed stream can show the first delta.
	for line := next("the first delta"); line != "event: delta"; line = next("the first delta") {
		if line == "event: done" {
			t.Fatal("done arrived before the first delta")
		}
	}
	if data := next("the first delta data"); !strings.Contains(data, "FIRST") {
		t.Fatalf("data=%q", data)
	}
	release()
	for line := next("done"); line != "event: done"; line = next("done") {
	}
	if repo.appended.Load() != 1 {
		t.Fatalf("stored turns=%d", repo.appended.Load())
	}
}

// 最初の書き込みの前の失敗は、SSE を求めても従来どおり JSON の状態コードで返る。
func TestProjectChatStreamFailureBeforeTheFirstWriteIsJSON(t *testing.T) {
	isolate(t)
	h := buildHandler(&projectChatRepo{}, getenvFrom(map[string]string{"ANTHROPIC_API_KEY": secretKey}))
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/projects/999/ai-chat?stream=1", strings.NewReader(`{"message":"q"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: kanban.SessionCookieName, Value: kanban.HandlerTestSessionID})
	h.ServeHTTP(w, r)
	if w.Code != 404 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status=%d content-type=%q body=%s", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
}
