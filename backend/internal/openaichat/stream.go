package openaichat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"

	"scrumboard/internal/aicall"
	"scrumboard/internal/kanban"
)

const (
	maxEventBytes  = 8 << 20
	maxStreamBytes = 32 << 20
)

// response is what one model call gave.
type response struct {
	items []json.RawMessage // the output items as they came, in output order
	usage *usage            // nil when the call reported none
}

// usage: cached input is part of InputTokens, and reasoning is part of OutputTokens.
type usage struct {
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
}

// event holds the fields used of any server-sent event.
type event struct {
	Type        string          `json:"type"`
	OutputIndex int             `json:"output_index"`
	Delta       json.RawMessage `json:"delta"`
	Item        json.RawMessage `json:"item"`
	Response    struct {
		Error      *apiError `json:"error"`
		Usage      *usage    `json:"usage"`
		Incomplete struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
	} `json:"response"`
	// The "error" event has its code at the top; an error object is accepted as well.
	Code  string    `json:"code"`
	Error *apiError `json:"error"`
}

// readJSONResponse handles a complete response from a model without streaming.
func readJSONResponse(ctx context.Context, body io.Reader) (response, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxStreamBytes+1))
	if err != nil || len(data) > maxStreamBytes {
		return response{}, brokenStream(ctx, err, len(data) > maxStreamBytes)
	}
	var payload struct {
		Status     string            `json:"status"`
		Output     []json.RawMessage `json:"output"`
		Error      *apiError         `json:"error"`
		Usage      *usage            `json:"usage"`
		Incomplete struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
	}
	if json.Unmarshal(data, &payload) != nil {
		return response{}, &aicall.Failure{Kind: aicall.KindInvalidOutput}
	}
	res := response{usage: payload.Usage}
	switch payload.Status {
	case "completed":
		res.items = payload.Output
		return res, nil
	case "incomplete":
		return res, incompleteFailure(payload.Incomplete.Reason)
	case "failed":
		return res, eventFailure(payload.Error)
	default:
		return res, &aicall.Failure{Kind: aicall.KindInvalidOutput}
	}
}

// readStream reads the events of one call up to its final event and forwards the answer's text
// fragments to delta (when set). An error of delta is returned as it is.
func readStream(ctx context.Context, body io.Reader, delta kanban.ProjectChatDeltaFn) (response, error) {
	var res response
	items := map[int]json.RawMessage{}
	commentary := map[int]bool{} // output items that are not part of the answer
	limited := &io.LimitedReader{R: body, N: maxStreamBytes + 1}
	events := newEventScanner(limited)
	for events.Scan() {
		if limited.N <= 0 {
			break
		}
		data := eventData(events.Bytes())
		if len(data) == 0 || bytes.Equal(data, []byte("[DONE]")) {
			continue
		}
		var e event
		if err := json.Unmarshal(data, &e); err != nil {
			if events.Err() != nil { // the connection broke in the middle of this event
				return res, brokenStream(ctx, events.Err(), false)
			}
			return res, &aicall.Failure{Kind: aicall.KindInvalidOutput}
		}
		switch e.Type {
		case "response.output_item.added":
			var item outputItem
			if err := json.Unmarshal(e.Item, &item); err == nil && item.Phase == phaseCommentary {
				commentary[e.OutputIndex] = true
			}
		case "response.output_text.delta":
			var text string
			if err := json.Unmarshal(e.Delta, &text); err != nil {
				return res, &aicall.Failure{Kind: aicall.KindInvalidOutput}
			}
			if delta != nil && text != "" && !commentary[e.OutputIndex] {
				if err := delta(text); err != nil {
					return res, err
				}
			}
		case "response.output_item.done":
			items[e.OutputIndex] = e.Item
		case "response.completed":
			res.usage = e.Response.Usage
			for _, index := range slices.Sorted(maps.Keys(items)) {
				res.items = append(res.items, items[index])
			}
			return res, nil
		case "response.incomplete":
			res.usage = e.Response.Usage
			return res, incompleteFailure(e.Response.Incomplete.Reason)
		case "response.failed":
			res.usage = e.Response.Usage
			return res, eventFailure(e.Response.Error)
		case "error":
			if e.Error == nil {
				e.Error = &apiError{Code: e.Code}
			}
			return res, eventFailure(e.Error)
		}
	}
	return res, brokenStream(ctx, events.Err(), limited.N <= 0)
}

// brokenStream is the failure of a stream that ended before its final event.
func brokenStream(ctx context.Context, err error, tooLong bool) *aicall.Failure {
	switch {
	case ctx.Err() != nil:
		return &aicall.Failure{Kind: aicall.KindTimeout}
	case tooLong || errors.Is(err, bufio.ErrTooLong):
		return &aicall.Failure{Kind: aicall.KindInvalidOutput}
	default:
		return &aicall.Failure{Kind: aicall.KindConnect}
	}
}

// newEventScanner splits a body into server-sent events (blocks that end with an empty line).
func newEventScanner(r io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, 64<<10), maxEventBytes)
	s.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		end, next := -1, 0
		for _, sep := range []string{"\n\n", "\r\n\r\n"} {
			if i := bytes.Index(data, []byte(sep)); i >= 0 && (end < 0 || i < end) {
				end, next = i, i+len(sep)
			}
		}
		if end >= 0 {
			return next, data[:end], nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	return s
}

// eventData joins the data lines of one event. The event's type is also in the JSON, so the
// other lines are not needed.
func eventData(block []byte) []byte {
	var data [][]byte
	for line := range bytes.Lines(block) {
		if value, ok := bytes.CutPrefix(bytes.TrimRight(line, "\r\n"), []byte("data:")); ok {
			data = append(data, bytes.TrimPrefix(value, []byte(" ")))
		}
	}
	return bytes.Join(data, []byte("\n"))
}
