package kanban

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func titleAnswer(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

const privateTitleBody = `{"title":"Secret plan","base":{"repo":{"private":true}}}`

func TestPRTitleResolverNeverShowsAPrivateTitle(t *testing.T) {
	rt := newSlowTransport(func(int32) *http.Response { return titleAnswer(200, privateTitleBody) })
	close(rt.release)
	if got := newResolverAt(rt, newFakeClock()).Resolve(context.Background(), "https://github.com/o/r/pull/9", unlimitedFetches); got != "o/r#9" {
		t.Fatalf("got %q", got)
	}
}

func TestPRTitleResolverRefreshKeepsOrDropsTheLastTitle(t *testing.T) {
	const url = "https://github.com/o/r/pull/9"
	for _, tc := range []struct {
		name, body string
		status     int
		want       string
	}{
		{"turned private", privateTitleBody, 200, "o/r#9"},
		{"gone", `{}`, 404, "o/r#9"},
		{"forbidden", `{}`, 403, "Old"},
		{"rate limited", `{}`, 429, "Old"},
		{"GitHub is down", `{}`, 503, "Old"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := newFakeClock()
			rt := newSlowTransport(func(n int32) *http.Response {
				if n == 1 {
					return titleAnswer(200, `{"title":"Old","base":{"repo":{"private":false}}}`)
				}
				return titleAnswer(tc.status, tc.body)
			})
			close(rt.release)
			r := newResolverAt(rt, clock)
			if got := r.Resolve(context.Background(), url, unlimitedFetches); got != "Old" {
				t.Fatalf("first answer: %q", got)
			}
			clock.advance(titleFreshFor + time.Second)
			r.Resolve(context.Background(), url, unlimitedFetches)
			eventually(t, "the refresh", func() bool { return rt.calls.Load() == 2 && r.idle() })
			if got := r.Resolve(context.Background(), url, unlimitedFetches); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
