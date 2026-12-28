package openaichat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"scrumboard/internal/aicall"
	"scrumboard/internal/kanban"
)

const (
	testKey    = "SENTINEL-NOT-A-REAL-API-KEY"
	testModel  = "gpt-6-luna"
	testSecret = "SENTINEL-UPSTREAM-body"
	question   = "期限が近いものは？"
)

var (
	_ kanban.ProjectChatter      = (*Chatter)(nil)
	_ kanban.ProjectChatStreamer = (*Chatter)(nil)
)

var testTools = []kanban.ChatTool{{Name: "search_items", Description: "探す", InputSchema: map[string]any{
	"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}, "additionalProperties": false,
}}}

// fakeOpenAI answers each request with the next step (the last one repeats) and keeps the requests.
type fakeOpenAI struct {
	srv     *httptest.Server
	mu      sync.Mutex
	bodies  [][]byte
	headers []http.Header
}

type step = func(http.ResponseWriter, *http.Request)

func newFake(t *testing.T, steps ...step) *fakeOpenAI {
	t.Helper()
	f := &fakeOpenAI{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		i := min(len(f.bodies), len(steps)-1)
		f.bodies = append(f.bodies, raw)
		f.headers = append(f.headers, r.Header.Clone())
		f.mu.Unlock()
		steps[i](w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func TestProResponseModes(t *testing.T) {
	for _, name := range []string{"gpt-5.2-pro", "gpt-5.4-pro", "gpt-5.5-pro"} {
		r := New(testKey, name, 0).request("", nil, nil, false)
		if r.Reasoning.Effort != "medium" || r.Stream != (name != "gpt-5.5-pro") {
			t.Errorf("unsupported request for %s", name)
		}
	}
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}],"usage":{"input_tokens":3,"output_tokens":5}}`, true},
		{`{"status":"failed","error":{"message":"SENTINEL-UPSTREAM-body"}}`, false},
		{`{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}`, false},
		{`null`, false},
	} {
		f := newFake(t, status(200, tc.body))
		c := New(testKey, "gpt-5.5-pro", 0, WithURL(f.srv.URL))
		result, err := c.call(context.Background(), c.request("", nil, nil, false), nil)
		if (err == nil) != tc.ok || strings.Contains(fmt.Sprint(err), testSecret) {
			t.Fatalf("unexpected response error: %v", err)
		}
		if tc.ok && (len(result.items) != 1 || result.usage == nil || result.usage.OutputTokens != 5 || f.headers[0].Get("Accept") != "application/json") {
			t.Fatal("unexpected JSON response or usage")
		}
	}
}

func (f *fakeOpenAI) chatter() *Chatter { return New(testKey, testModel, 0, WithURL(f.srv.URL)) }

func (f *fakeOpenAI) body(t *testing.T, i int) map[string]any {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var body map[string]any
	if err := json.Unmarshal(f.bodies[i], &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func (f *fakeOpenAI) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.bodies) }

// sse answers 200 with the events; the event line is there as OpenAI sends it.
func sse(events ...string) step {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range events {
			_, _ = io.WriteString(w, "event: x\ndata: "+e+"\n\n")
		}
	}
}

func status(code int, body string) step {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code); _, _ = io.WriteString(w, body) }
}

func done(index int, item string) string {
	return fmt.Sprintf(`{"type":"response.output_item.done","output_index":%d,"item":%s}`, index, item)
}

func added(index int, item string) string {
	return fmt.Sprintf(`{"type":"response.output_item.added","output_index":%d,"item":%s}`, index, item)
}

func textDelta(index int, text string) string {
	return fmt.Sprintf(`{"type":"response.output_text.delta","output_index":%d,"delta":%q}`, index, text)
}

func message(phase, text string) string {
	if phase != "" {
		phase = fmt.Sprintf(`"phase":%q,`, phase)
	}
	return fmt.Sprintf(`{"type":"message","id":"msg_1","role":"assistant",%s"content":[{"type":"output_text","text":%q}]}`, phase, text)
}

func toolCall(n int, args string) string {
	return fmt.Sprintf(`{"type":"function_call","id":"fc_%d","call_id":"call_%d","name":"search_items","arguments":%q}`, n, n, args)
}

const (
	completed     = `{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":11,"input_tokens_details":{"cached_tokens":6},"output_tokens":22,"output_tokens_details":{"reasoning_tokens":9}}}}`
	completedBare = `{"type":"response.completed","response":{"status":"completed"}}`
)

func answer(text string) step { return sse(done(0, message("", text)), completed) }

func toolResult(text string) kanban.ToolRunner {
	return func(context.Context, kanban.ToolCall) (string, error) { return text, nil }
}

func userTurns(body string) []kanban.ChatTurn {
	return []kanban.ChatTurn{{Role: kanban.AIRoleUser, Body: body}}
}

func ask(c *Chatter, run kanban.ToolRunner, maxCalls int, delta kanban.ProjectChatDeltaFn) (string, int64, int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return c.ChatWithToolsStreaming(ctx, "SYSTEM", userTurns(question), testTools, run, maxCalls, delta)
}

func failureOf(t *testing.T, err error) aicall.Failure {
	t.Helper()
	var f *aicall.Failure
	if !errors.As(err, &f) {
		t.Fatalf("not an *aicall.Failure: %T %v", err, err)
	}
	for _, text := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err)} {
		if strings.Contains(text, testKey) || strings.Contains(text, testSecret) {
			t.Fatalf("leaked: %s", text)
		}
	}
	if errors.Unwrap(err) != nil {
		t.Fatal("the upstream error must not be wrapped")
	}
	return *f
}

func estimate(sent string) int64 { n, _ := kanban.EstimateAIUsageTokens(sent); return n }

func TestNewUsesTheOpenAIEndpoint(t *testing.T) {
	if c := New("k", "m", 0); c.url != "https://api.openai.com/v1/responses" || c.maxTokens != kanban.DefaultAIChatMaxOutputTokens {
		t.Fatalf("url=%s max=%d", c.url, c.maxTokens)
	}
}

func TestRequestBody(t *testing.T) {
	f := newFake(t, answer("回答"))
	c := New(testKey, testModel, 777, WithURL(f.srv.URL))
	turns := []kanban.ChatTurn{
		{Role: kanban.AIRoleUser, Body: "前の質問"}, {Role: kanban.AIRoleAssistant, Body: "前の回答"},
		{Role: kanban.AIRoleUser, Body: "見て", Images: []kanban.ChatImage{
			{MediaType: "image/png", Data: []byte{1, 2, 3}}, {MediaType: "video/mp4"}, {MediaType: "image/gif"},
		}},
		{Role: kanban.AIRoleUser, Images: []kanban.ChatImage{{MediaType: "image/webp", Data: []byte{4}}}},
	}
	text, in, out, err := c.ChatWithTools(t.Context(), "SYSTEM", turns, testTools, toolResult(""), 4)
	if err != nil || text != "回答" || in != 11 || out != 22 {
		t.Fatalf("%q %d %d %v", text, in, out, err)
	}
	want := map[string]any{
		"model": testModel, "instructions": "SYSTEM", "max_output_tokens": 777.0, "store": false, "stream": true,
		"reasoning": map[string]any{"effort": "low"}, "include": []any{"reasoning.encrypted_content"},
		"tools": []any{map[string]any{"type": "function", "name": "search_items", "description": "探す", "strict": false,
			"parameters": map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}, "additionalProperties": false}}},
		"input": []any{
			map[string]any{"role": "user", "content": "前の質問"},
			map[string]any{"role": "assistant", "content": "前の回答"},
			map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "input_text", "text": "見て"},
				map[string]any{"type": "input_text", "text": "動画を添付しました（1本。動画の中身は見えません）。"},
				map[string]any{"type": "input_image", "image_url": "data:image/png;base64,AQID", "detail": "auto"},
			}},
			map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "input_image", "image_url": "data:image/webp;base64,BA==", "detail": "auto"},
			}},
		},
	}
	if got := f.body(t, 0); !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	if h := f.headers[0]; h.Get("Authorization") != "Bearer "+testKey || h.Get("Content-Type") != "application/json" {
		t.Fatalf("headers: %v", h)
	}
}

// 応答の項目は、届いた順ではなく output_index の順に、1 バイトも変えずに送り返す。
func TestToolRoundSendsTheItemsBackUnchanged(t *testing.T) {
	reasoningItem := `{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"a+/=<&>","unknown":{"b":1,"a":2.50}}`
	first, second := toolCall(1, `{"q":"A"}`), toolCall(2, `{"q":"B"}`)
	f := newFake(t, sse(done(2, second), done(0, reasoningItem), done(1, first), completed), answer("見つかりました"))
	var asked []kanban.ToolCall
	text, in, out, err := ask(f.chatter(), func(_ context.Context, call kanban.ToolCall) (string, error) {
		asked = append(asked, call)
		return "結果 " + call.ID, nil
	}, 4, nil)
	if err != nil || text != "見つかりました" || in != 22 || out != 44 {
		t.Fatalf("%q %d %d %v", text, in, out, err)
	}
	if len(asked) != 2 || asked[0].ID != "call_1" || asked[0].Name != "search_items" || string(asked[0].Input) != `{"q":"A"}` || asked[1].ID != "call_2" {
		t.Fatalf("asked: %+v", asked)
	}
	var body struct {
		Input      []json.RawMessage `json:"input"`
		ToolChoice string            `json:"tool_choice"`
	}
	if err := json.Unmarshal(f.bodies[1], &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Input) != 6 || body.ToolChoice != "" {
		t.Fatalf("input=%d choice=%q", len(body.Input), body.ToolChoice)
	}
	for i, want := range []string{reasoningItem, first, second} {
		if string(body.Input[i+1]) != want {
			t.Errorf("item %d: %s, want %s", i, body.Input[i+1], want)
		}
	}
	for i, want := range []string{
		`{"type":"function_call_output","call_id":"call_1","output":"結果 call_1"}`,
		`{"type":"function_call_output","call_id":"call_2","output":"結果 call_2"}`,
	} {
		if string(body.Input[i+4]) != want {
			t.Errorf("result %d: %s", i, body.Input[i+4])
		}
	}
}

func TestToolsBeyondTheLimitAreRefused(t *testing.T) {
	var events []string
	for i := range kanban.MaxToolCallsPerResponse + 1 {
		events = append(events, done(i, toolCall(i, `{}`)))
	}
	f := newFake(t, sse(append(events, completed)...), answer("ok"))
	ran := 0
	if _, _, _, err := ask(f.chatter(), func(context.Context, kanban.ToolCall) (string, error) { ran++; return "r", nil }, 4, nil); err != nil {
		t.Fatal(err)
	}
	input := f.body(t, 1)["input"].([]any)
	if last := input[len(input)-1].(map[string]any); ran != kanban.MaxToolCallsPerResponse || last["output"] != kanban.ToolResultTooManyCalls() {
		t.Fatalf("ran=%d last=%v", ran, last)
	}
}

func TestTheLastCallMayNotUseTools(t *testing.T) {
	f := newFake(t, sse(done(0, toolCall(1, `{}`)), completed))
	_, in, out, err := ask(f.chatter(), toolResult("r"), 3, nil)
	if got := failureOf(t, err); got.Kind != aicall.KindInvalidOutput || in != 33 || out != 66 || f.count() != 3 {
		t.Fatalf("%+v in=%d out=%d calls=%d", got, in, out, f.count())
	}
	for i, want := range []any{nil, nil, "none"} {
		if body := f.body(t, i); body["tool_choice"] != want || len(body["tools"].([]any)) != 1 {
			t.Errorf("call %d: choice=%v tools=%v", i, body["tool_choice"], body["tools"])
		}
	}
}

func TestHowACallEnds(t *testing.T) {
	event := func(kind, code string) string {
		return fmt.Sprintf(`{"type":"response.failed","response":{"error":{"code":%q,"message":%q},"usage":{"input_tokens":11,"output_tokens":22}}}`, code, kind+testSecret)
	}
	incomplete := func(reason string) string {
		return fmt.Sprintf(`{"type":"response.incomplete","response":{"incomplete_details":{"reason":%q},"usage":{"input_tokens":11,"output_tokens":22}}}`, reason)
	}
	est := estimate("SYSTEM" + question)
	for name, tc := range map[string]struct {
		step    step
		want    aicall.Failure
		in, out int64
	}{
		"refusal":         {sse(done(0, `{"type":"message","content":[{"type":"refusal","refusal":"no"}]}`), completed), aicall.Failure{Kind: "refusal"}, 11, 22},
		"nothing":         {sse(done(0, `{"type":"reasoning"}`), completed), aicall.Failure{Kind: "invalid_output"}, 11, 22},
		"blank":           {sse(done(0, message("", "  \n")), completed), aicall.Failure{Kind: "invalid_output"}, 11, 22},
		"too long":        {sse(done(0, message("", "途中")), incomplete("max_output_tokens")), aicall.Failure{Kind: "truncated"}, 11, 22},
		"filtered":        {sse(incomplete("content_filter")), aicall.Failure{Kind: "refusal"}, 11, 22},
		"other reason":    {sse(incomplete("steered")), aicall.Failure{Kind: "invalid_output"}, 11, 22},
		"failed":          {sse(event("x", "server_error")), aicall.Failure{Kind: "server", Code: "server_error"}, 11, 22},
		"failed: busy":    {sse(event("x", "rate_limit_exceeded")), aicall.Failure{Kind: "rate_limit", Code: "rate_limit_exceeded"}, 11, 22},
		"failed: unknown": {sse(event("x", testSecret)), aicall.Failure{Kind: "server", Code: "other"}, 11, 22},
		"error event":     {sse(`{"type":"error","code":"insufficient_quota","message":"` + testSecret + `","param":null}`), aicall.Failure{Kind: "rate_limit", Code: "insufficient_quota"}, est, 0},
		"error object":    {sse(`{"type":"error","error":{"type":"server_error","code":null}}`), aicall.Failure{Kind: "server", Code: "server_error"}, est, 0},
		"error, no code":  {sse(`{"type":"error","code":null,"message":"x"}`), aicall.Failure{Kind: "server"}, est, 0},
		"cut off":         {sse(textDelta(0, "途中"), done(0, message("", "途中"))), aicall.Failure{Kind: "connect"}, est, 0},
		"cut after an event": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "999")
			_, _ = io.WriteString(w, "data: "+textDelta(0, "a")+"\n\n")
		}, aicall.Failure{Kind: "connect"}, est, 0},
		"cut in an event": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "999")
			_, _ = io.WriteString(w, `data: {"type":"response.comp`)
		}, aicall.Failure{Kind: "connect"}, est, 0},
		"not JSON":     {sse(`{"type":`), aicall.Failure{Kind: "invalid_output"}, est, 0},
		"bad request":  {status(400, `{"error":{"code":"unsupported_parameter","message":"`+testSecret+`"}}`), aicall.Failure{Kind: "invalid_request", Status: 400, Code: "unsupported_parameter"}, est, 0},
		"wrong key":    {status(401, `{"error":{"code":"invalid_api_key","type":"invalid_request_error"}}`), aicall.Failure{Kind: "auth", Status: 401, Code: "invalid_api_key"}, est, 0},
		"forbidden":    {status(403, `{}`), aicall.Failure{Kind: "auth", Status: 403}, est, 0},
		"wrong model":  {status(404, `{"error":{"code":"model_not_found"}}`), aicall.Failure{Kind: "invalid_request", Status: 404, Code: "model_not_found"}, est, 0},
		"by type":      {status(429, `{"error":{"code":"new_code","type":"insufficient_quota"}}`), aicall.Failure{Kind: "rate_limit", Status: 429, Code: "insufficient_quota"}, est, 0},
		"unknown code": {status(429, `{"error":{"code":"`+testSecret+`"}}`), aicall.Failure{Kind: "rate_limit", Status: 429, Code: "other"}, est, 0},
		"HTML error":   {status(503, `<html>`+testSecret), aicall.Failure{Kind: "server", Status: 503}, est, 0},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, tc.step)
			text, in, out, err := ask(f.chatter(), toolResult("r"), 4, nil)
			if err == nil || text != "" {
				t.Fatalf("accepted: %q", text)
			}
			if got := failureOf(t, err); got != tc.want || in != tc.in || out != tc.out {
				t.Fatalf("%+v in=%d out=%d, want %+v in=%d out=%d", got, in, out, tc.want, tc.in, tc.out)
			}
			if f.count() != 1 {
				t.Fatalf("a failed call must not be repeated: %d", f.count())
			}
		})
	}
}

func TestEveryKnownCodeIsKept(t *testing.T) {
	if len(knownCodes) < 10 {
		t.Fatal("the list is gone")
	}
	for code, busy := range knownCodes {
		kind := aicall.KindServer
		if busy {
			kind = aicall.KindRateLimit
		}
		body := fmt.Sprintf(`{"error":{"code":%q}}`, code)
		for path, tc := range map[string]struct {
			step step
			want aicall.Failure
		}{
			"HTTP":   {status(400, body), aicall.Failure{Kind: "invalid_request", Status: 400, Code: code}},
			"failed": {sse(`{"type":"response.failed","response":` + body + `}`), aicall.Failure{Kind: kind, Code: code}},
			"error":  {sse(fmt.Sprintf(`{"type":"error","code":%q}`, code)), aicall.Failure{Kind: kind, Code: code}},
		} {
			_, _, _, err := ask(newFake(t, tc.step).chatter(), toolResult("r"), 1, nil)
			if got := failureOf(t, err); got != tc.want {
				t.Errorf("%s %s: %+v, want %+v", code, path, got, tc.want)
			}
		}
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	other := newFake(t, answer("別の場所"))
	f := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.srv.URL, http.StatusTemporaryRedirect)
	})
	_, _, _, err := ask(f.chatter(), toolResult("r"), 4, nil)
	if got := failureOf(t, err); got != (aicall.Failure{Kind: "server", Status: 307}) || other.count() != 0 {
		t.Fatalf("%+v other=%d", got, other.count())
	}
}

func TestLaterFailureKeepsTheUsageAndEstimatesTheFailedCall(t *testing.T) {
	f := newFake(t, sse(done(0, toolCall(1, `{}`)), completed), status(500, `{}`))
	_, in, out, err := ask(f.chatter(), toolResult("RESULT"), 4, nil)
	if got := failureOf(t, err); got.Status != 500 {
		t.Fatalf("%+v", got)
	}
	if want := 11 + estimate("SYSTEM"+question+"RESULT"); in != want || out != 22 {
		t.Fatalf("in=%d want %d out=%d", in, want, out)
	}
}

func TestAnAnswerWithoutUsageIsEstimated(t *testing.T) {
	_, in, out, err := ask(newFake(t, sse(done(0, message("", "ok")), completedBare)).chatter(), toolResult("r"), 4, nil)
	if err != nil || in != estimate("SYSTEM"+question) || out != 0 {
		t.Fatalf("in=%d out=%d err=%v", in, out, err)
	}
}

func TestTheRunnersErrorComesBackAsItIs(t *testing.T) {
	boom := errors.New("db")
	f := newFake(t, sse(done(0, toolCall(1, `{}`)), completed))
	_, in, _, err := ask(f.chatter(), func(context.Context, kanban.ToolCall) (string, error) { return "", boom }, 4, nil)
	if err != boom || in != 11 || f.count() != 1 {
		t.Fatalf("err=%v in=%d calls=%d", err, in, f.count())
	}
}

func TestTimeoutAndNoConnection(t *testing.T) {
	release := make(chan struct{})
	for name, step := range map[string]step{
		"before the answer": func(http.ResponseWriter, *http.Request) { <-release },
		"in the stream": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "data: "+textDelta(0, "a")+"\n\n")
			w.(http.Flusher).Flush()
			<-release
		},
		"in an event": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `data: {"type":"response.comp`)
			w.(http.Flusher).Flush()
			<-release
		},
	} {
		f := newFake(t, step)
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		_, in, _, err := f.chatter().ChatWithTools(ctx, "SYSTEM", userTurns(question), nil, nil, 1)
		cancel()
		if got := failureOf(t, err); got != (aicall.Failure{Kind: "timeout"}) || in != estimate("SYSTEM"+question) {
			t.Errorf("%s: %+v in=%d", name, got, in)
		}
	}
	close(release)
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	_, _, _, err := ask(New(testKey, testModel, 0, WithURL(gone.URL)), toolResult("r"), 4, nil)
	if got := failureOf(t, err); got != (aicall.Failure{Kind: "connect"}) {
		t.Errorf("gone: %+v", got)
	}
}

func TestBadCallsAreRefusedLocally(t *testing.T) {
	f := newFake(t, answer("x"))
	c := f.chatter()
	for name, call := range map[string]func() error{
		"no messages": func() error { _, _, _, err := c.ChatWithTools(t.Context(), "s", nil, nil, nil, 1); return err },
		"no calls": func() error {
			_, _, _, err := c.ChatWithTools(t.Context(), "s", userTurns("q"), nil, nil, 0)
			return err
		},
		"no runner": func() error {
			_, _, _, err := c.ChatWithTools(t.Context(), "s", userTurns("q"), testTools, nil, 1)
			return err
		},
		"role": func() error {
			_, _, _, err := c.ChatWithTools(t.Context(), "s", []kanban.ChatTurn{{Role: "system", Body: "q"}}, nil, nil, 1)
			return err
		},
	} {
		if got := failureOf(t, call()); got.Kind != aicall.KindInvalidRequest {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if f.count() != 0 {
		t.Fatal("nothing may be sent")
	}
}
