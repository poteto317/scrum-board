package aichat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"scrumboard/internal/kanban"
)

func noTool(context.Context, kanban.ToolCall) (string, error) { return "{}", nil }

func TestChatWithToolsClassifiesEveryStatus(t *testing.T) {
	for status, want := range map[int]string{
		400: "invalid_request", 401: "auth", 403: "auth", 404: "invalid_request", 413: "invalid_request",
		429: "rate_limit", 500: "server", 529: "server",
	} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			_, _, _, err := chatWithTools(newScripted(t, reply(status, errorJSON("some_error"))).chatter(), noTool, 4)
			if err == nil {
				t.Fatal("accepted")
			}
			if kind, got := kindOf(t, err); kind != want || got != status {
				t.Fatalf("kind=%s status=%d, want %s", kind, got, want)
			}
			assertNoLeak(t, "status", err)
		})
	}
}

func TestChatWithToolsClassifiesTransportFailures(t *testing.T) {
	isolate(t)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	_, _, _, err := chatWithTools(New(secretKey, "m", 0, option.WithBaseURL(closed.URL)), noTool, 4)
	if err == nil {
		t.Fatal("accepted")
	}
	if kind, status := kindOf(t, err); kind != "connect" || status != 0 {
		t.Fatalf("closed server: kind=%s status=%d", kind, status)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _, err = newScripted(t, reply(200, messageJSON("end_turn", "x"))).chatter().
		ChatWithTools(ctx, "s", []kanban.ChatTurn{{Role: kanban.AIRoleUser, Body: "q"}}, nil, nil, 1)
	if err == nil {
		t.Fatal("accepted")
	}
	if kind, _ := kindOf(t, err); kind != "timeout" {
		t.Fatalf("cancelled: kind=%s", kind)
	}
}

// 画像は base64 にした長さと種類の名前で見積もり、動画は送らないので数えない。
func TestFailedCallEstimateCountsImagesButNotVideos(t *testing.T) {
	s := newScripted(t, reply(500, errorJSON("api_error")))
	turns := []kanban.ChatTurn{{Role: kanban.AIRoleUser, Body: "本文", Images: []kanban.ChatImage{
		{MediaType: "image/png", Data: make([]byte, 100)}, {MediaType: "video/mp4", Data: make([]byte, 5000)},
	}}}
	_, inTok, _, err := s.chatter().ChatWithTools(context.Background(), "SYS", turns, nil, nil, 1)
	if err == nil {
		t.Fatal("accepted")
	}
	runes := 3 + 2 + len("image/png") + (100*4+2)/3
	if want := int64((runes + 3) / 4); inTok != want {
		t.Fatalf("in=%d want %d", inTok, want)
	}
}

// 6 件目からの断りの文も、次の呼び出しで送るので見積もりに入る。
func TestFailedCallEstimateCountsRefusedToolResults(t *testing.T) {
	var uses []toolUse
	for i := range kanban.MaxToolCallsPerResponse + 2 {
		uses = append(uses, toolUse{fmt.Sprint("toolu_", i), "search_items", `{}`})
	}
	s := newScripted(t, reply(200, toolUseJSON(uses...)), reply(500, errorJSON("api_error")))
	_, inTok, _, err := chatWithTools(s.chatter(), func(context.Context, kanban.ToolCall) (string, error) { return "RESULT", nil }, 4)
	if err == nil {
		t.Fatal("accepted")
	}
	sent := "SYSTEM" + "期限が近いものは？"
	for range kanban.MaxToolCallsPerResponse {
		sent += "RESULT"
	}
	sent += kanban.ToolResultTooManyCalls() + kanban.ToolResultTooManyCalls()
	estimate, _ := kanban.EstimateAIUsageTokens(sent)
	var first struct {
		Usage struct {
			In int64 `json:"input_tokens"`
		} `json:"usage"`
	}
	_ = json.Unmarshal([]byte(toolUseJSON(uses...)), &first)
	if inTok != first.Usage.In+estimate {
		t.Fatalf("in=%d want %d", inTok, first.Usage.In+estimate)
	}
}
