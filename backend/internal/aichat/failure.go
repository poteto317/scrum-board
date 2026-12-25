package aichat

import (
	"context"
	"errors"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"scrumboard/internal/aicall"
)

// classify maps an SDK error to a Failure. The original error is dropped on purpose.
func classify(err error) *aicall.Failure {
	var api *anthropic.Error
	if errors.As(err, &api) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		return &aicall.Failure{Kind: aicall.KindOfStatus(api.StatusCode), Status: api.StatusCode}
	}
	return aicall.FromTransport(err)
}
