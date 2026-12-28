// Package openaichat talks to OpenAI for the project chat (POST /api/projects/{id}/ai-chat):
// it implements kanban.ProjectChatter and kanban.ProjectChatStreamer on the Responses API.
//
//   - chatter.go: the loop of model calls and tool runs.
//   - request.go: what is sent.
//   - image.go: images as OpenAI takes them.
//   - stream.go: reading the server-sent events of one call.
//   - output.go: what the output items of one call mean.
//   - failure.go: turning every failure into an *aicall.Failure without upstream text.
//
// There is no SDK here: one endpoint is used, and net/http is enough for it.
package openaichat

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"scrumboard/internal/aicall"
	"scrumboard/internal/kanban"
)

const defaultURL = "https://api.openai.com/v1/responses"

// Chatter answers project questions with one OpenAI model. maxTokens applies to each model call
// and includes the model's reasoning.
type Chatter struct {
	apiKey, model, url string
	maxTokens          int64
	client             *http.Client
}

// Option changes a Chatter.
type Option func(*Chatter)

// WithURL replaces the endpoint. For tests only: the key is sent there.
func WithURL(url string) Option { return func(c *Chatter) { c.url = url } }

// New builds a Chatter. Nothing is retried: a retry would outlast the request's own time limit.
// maxTokens < 1 uses kanban.DefaultAIChatMaxOutputTokens.
func New(apiKey, model string, maxTokens int64, opts ...Option) *Chatter {
	if maxTokens < 1 {
		maxTokens = int64(kanban.DefaultAIChatMaxOutputTokens)
	}
	c := &Chatter{apiKey: apiKey, model: model, url: defaultURL, maxTokens: maxTokens, client: &http.Client{
		// A redirect is answered as a failure: the question must not go anywhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// ChatWithTools is the non-streaming entry point (kanban.ProjectChatter).
func (c *Chatter) ChatWithTools(ctx context.Context, system string, messages []kanban.ChatTurn, tools []kanban.ChatTool, run kanban.ToolRunner, maxModelCalls int) (string, int64, int64, error) {
	return c.chat(ctx, system, messages, tools, run, maxModelCalls, nil)
}

// ChatWithToolsStreaming forwards each answer text fragment to delta (kanban.ProjectChatStreamer).
func (c *Chatter) ChatWithToolsStreaming(ctx context.Context, system string, messages []kanban.ChatTurn, tools []kanban.ChatTool, run kanban.ToolRunner, maxModelCalls int, delta kanban.ProjectChatDeltaFn) (string, int64, int64, error) {
	return c.chat(ctx, system, messages, tools, run, maxModelCalls, delta)
}

// chat calls the model at most maxModelCalls times and runs the tools it asks for in between. The
// last call may not use tools. Token counts are the totals over all calls; a call that reported
// none is estimated. An error from run or delta is returned as it is.
func (c *Chatter) chat(ctx context.Context, system string, messages []kanban.ChatTurn, tools []kanban.ChatTool, run kanban.ToolRunner, maxModelCalls int, delta kanban.ProjectChatDeltaFn) (string, int64, int64, error) {
	if len(messages) == 0 || maxModelCalls < 1 || (len(tools) > 0 && run == nil) {
		return "", 0, 0, &aicall.Failure{Kind: aicall.KindInvalidRequest}
	}
	input, ok := inputItems(messages)
	if !ok {
		return "", 0, 0, &aicall.Failure{Kind: aicall.KindInvalidRequest}
	}
	var total aicall.Usage
	total.SentTurns(system, messages)
	for call := 1; call <= maxModelCalls; call++ {
		last := call == maxModelCalls
		var callDelta kanban.ProjectChatDeltaFn
		if aicall.StreamsCall(call, maxModelCalls, len(tools) > 0) {
			callDelta = delta
		}
		res, err := c.call(ctx, c.request(system, input, tools, last), callDelta)
		if res.usage != nil {
			total.In += res.usage.InputTokens
			total.Out += res.usage.OutputTokens
		} else {
			total.EstimateFailedCall()
		}
		if err != nil {
			return "", total.In, total.Out, err
		}
		out, err := readOutput(res.items)
		if err != nil {
			return "", total.In, total.Out, err
		}
		if len(out.calls) == 0 {
			text, err := out.answer()
			return text, total.In, total.Out, err
		}
		if last { // it was told not to use tools
			break
		}
		results, err := aicall.RunTools(ctx, out.calls, run, &total)
		if err != nil {
			return "", total.In, total.Out, err
		}
		input = appendToolRound(input, res.items, results)
	}
	return "", total.In, total.Out, &aicall.Failure{Kind: aicall.KindInvalidOutput}
}

// call makes one model call. The result carries the reported usage also when the call failed.
func (c *Chatter) call(ctx context.Context, body request, delta kanban.ProjectChatDeltaFn) (response, error) {
	var raw bytes.Buffer
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false) // items of earlier calls go back as they came
	if err := encoder.Encode(body); err != nil {
		return response{}, &aicall.Failure{Kind: aicall.KindInvalidRequest}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, &raw)
	if err != nil {
		return response{}, &aicall.Failure{Kind: aicall.KindInvalidRequest}
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	if body.Stream {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	res, err := c.client.Do(req)
	if err != nil {
		return response{}, aicall.FromTransport(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return response{}, statusFailure(res)
	}
	if !body.Stream {
		return readJSONResponse(ctx, res.Body)
	}
	return readStream(ctx, res.Body, delta)
}
