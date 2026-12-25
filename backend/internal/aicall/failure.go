// Package aicall holds what every chat provider (aichat for Claude, openaichat for OpenAI) does the
// same way: how a failed call is described, how its tokens are counted and how tools are run.
package aicall

import (
	"context"
	"errors"
	"net"
	"net/http"
)

// Failure kinds, also what the server logs. Upstream text never becomes part of a Failure.
const (
	KindAuth           = "auth"
	KindRateLimit      = "rate_limit"
	KindTimeout        = "timeout"
	KindConnect        = "connect"
	KindServer         = "server"
	KindInvalidRequest = "invalid_request"
	KindRefusal        = "refusal"
	KindTruncated      = "truncated"
	KindInvalidOutput  = "invalid_output"
)

// Failure reports why a chat failed without carrying any upstream text.
type Failure struct {
	Kind   string
	Status int
	// Code is the provider's error code. The provider's package sets it only from its own list of
	// known codes, never from upstream text as it came.
	Code string
}

func (f *Failure) Error() string        { return "ai chat failed: " + f.Kind }
func (f *Failure) FailureKind() string  { return f.Kind }
func (f *Failure) UpstreamStatus() int  { return f.Status }
func (f *Failure) UpstreamCode() string { return f.Code }

// KindOfStatus is the kind of an HTTP error status.
func KindOfStatus(status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return KindAuth
	case status == http.StatusTooManyRequests:
		return KindRateLimit
	case status >= http.StatusInternalServerError:
		return KindServer
	default:
		return KindInvalidRequest
	}
}

// FromTransport maps an error that came without an HTTP status. The original error is dropped on
// purpose: its text can hold the request URL.
func FromTransport(err error) *Failure {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return &Failure{Kind: KindTimeout}
	}
	var network net.Error
	if errors.As(err, &network) {
		return &Failure{Kind: KindConnect}
	}
	return &Failure{Kind: KindInvalidOutput}
}
