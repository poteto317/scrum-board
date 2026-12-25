package kanban

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type linkPreviewRoundTripFunc func(*http.Request) (*http.Response, error)

func (f linkPreviewRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func htmlResponse(body, contentType string) *http.Response {
	if contentType == "" {
		contentType = "text/html; charset=utf-8"
	}
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// publicLookup resolves every host to one public address, so no test touches the real DNS.
func publicLookup(ctx context.Context, network, host string) ([]net.IP, error) {
	return []net.IP{net.ParseIP("93.184.216.34")}, nil
}

func TestLinkPreviewResolveOGTitle(t *testing.T) {
	var hits atomic.Int32
	rt := linkPreviewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		hits.Add(1)
		if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("auth headers must not be set")
		}
		return htmlResponse(`<html><head><meta property="og:title" content="OG &amp; Title"></head></html>`, ""), nil
	})
	r := newLinkPreviewResolverWithClient(&http.Client{Timeout: time.Second, Transport: rt}, publicLookup)
	title, ok := r.Resolve(context.Background(), "https://example.com/a", unlimitedFetches)
	if !ok || title != "OG & Title" {
		t.Fatalf("got %q %v", title, ok)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
	// cache hit
	title, ok = r.Resolve(context.Background(), "https://example.com/a", unlimitedFetches)
	if !ok || title != "OG & Title" || hits.Load() != 1 {
		t.Fatalf("cache: %q %v hits=%d", title, ok, hits.Load())
	}
}

func TestLinkPreviewTitleFallbacksAndLimits(t *testing.T) {
	cases := []struct {
		body, ct, want string
		ok             bool
	}{
		{`<meta name="twitter:title" content="Tw">`, "text/html", "Tw", true},
		{`<title>  Page&#39;s  </title>`, "text/html", "Page's", true},
		{`<title>x</title>`, "application/xhtml+xml", "x", true},
		{`<title>plain</title>`, "application/json", "", false},
		{`<title>` + strings.Repeat("あ", 250) + `</title>`, "text/html", strings.Repeat("あ", 200), true},
		{`<title>   </title>`, "text/html", "", false},
	}
	for i, tc := range cases {
		rt := linkPreviewRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return htmlResponse(tc.body, tc.ct), nil
		})
		r := newLinkPreviewResolverWithClient(&http.Client{Timeout: time.Second, Transport: rt}, publicLookup)
		title, ok := r.Resolve(context.Background(), "https://example.com/f/"+string(rune('a'+i)), unlimitedFetches)
		if ok != tc.ok || title != tc.want {
			t.Fatalf("case %d: got %q %v want %q %v", i, title, ok, tc.want, tc.ok)
		}
	}
}

func TestLinkPreviewInflightShared(t *testing.T) {
	var started sync.WaitGroup
	started.Add(1)
	release := make(chan struct{})
	var hits atomic.Int32
	rt := linkPreviewRoundTripFunc(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		started.Done()
		<-release
		return htmlResponse(`<title>shared</title>`, ""), nil
	})
	r := newLinkPreviewResolverWithClient(&http.Client{Timeout: 2 * time.Second, Transport: rt}, publicLookup)
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			title, ok := r.Resolve(context.Background(), "https://example.com/inflight", unlimitedFetches)
			if !ok || title != "shared" {
				t.Errorf("got %q %v", title, ok)
			}
		}()
	}
	started.Wait()
	close(release)
	wg.Wait()
	if hits.Load() != 1 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestLinkPreviewSWRAndStaleIfError(t *testing.T) {
	var hits atomic.Int32
	fail := atomic.Bool{}
	rt := linkPreviewRoundTripFunc(func(*http.Request) (*http.Response, error) {
		hits.Add(1)
		if fail.Load() {
			return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		}
		return htmlResponse(`<title>live</title>`, ""), nil
	})
	r := newLinkPreviewResolverWithClient(&http.Client{Timeout: time.Second, Transport: rt}, publicLookup)
	now := time.Now()
	r.now = func() time.Time { return now }

	title, ok := r.Resolve(context.Background(), "https://example.com/swr", unlimitedFetches)
	if !ok || title != "live" {
		t.Fatalf("first %q %v", title, ok)
	}
	// Expire success TTL but within stale max age.
	now = now.Add(titleFreshFor + time.Second)
	fail.Store(true)
	title, ok = r.Resolve(context.Background(), "https://example.com/swr", unlimitedFetches)
	if !ok || title != "live" {
		t.Fatalf("swr %q %v", title, ok)
	}
	// Allow background refresh to finish (failure must not wipe success).
	time.Sleep(50 * time.Millisecond)
	title, ok = r.Resolve(context.Background(), "https://example.com/swr", unlimitedFetches)
	if !ok || title != "live" {
		t.Fatalf("stale-if-error %q %v", title, ok)
	}
}

func TestExtractLinkPreviewTitleOrder(t *testing.T) {
	html := `<title>T</title><meta property="og:title" content="OG"><meta name="twitter:title" content="TW">`
	if got := extractLinkPreviewTitle(html); got != "OG" {
		t.Fatalf("got %q", got)
	}
}

// The page is fetched for whoever waits, not for the caller who came first.
func TestLinkPreviewSurvivesTheCallerWhoLeaves(t *testing.T) {
	rt := newSlowTransport(func(int32) *http.Response { return htmlResponse(`<title>T</title>`, "") })
	r := newLinkPreviewResolverWithClient(&http.Client{Transport: rt}, publicLookup)
	ctx, cancel := context.WithCancel(t.Context())
	left := make(chan bool)
	go func() {
		_, ok := r.Resolve(ctx, "https://example.com/", unlimitedFetches)
		left <- ok
	}()
	eventually(t, "the request", func() bool { return rt.calls.Load() == 1 })
	cancel()
	if <-left {
		t.Error("the caller who left got a title")
	}
	close(rt.release)
	if title, ok := r.Resolve(t.Context(), "https://example.com/", refuse); !ok || title != "T" || rt.calls.Load() != 1 {
		t.Errorf("the next caller: %q %v, %d requests", title, ok, rt.calls.Load())
	}
}

func TestLinkPreviewAsksAgainAndWaitsAfterAFailure(t *testing.T) {
	var down atomic.Bool
	down.Store(true)
	r := newLinkPreviewResolverWithClient(&http.Client{Transport: linkPreviewRoundTripFunc(func(*http.Request) (*http.Response, error) {
		if down.Load() {
			return nil, errors.New("down")
		}
		return htmlResponse(`<title>T</title>`, ""), nil
	})}, publicLookup)
	clock := newFakeClock()
	r.now = clock.now
	if _, ok := r.Resolve(t.Context(), "https://example.com/", unlimitedFetches); ok {
		t.Fatal("got a title")
	}
	down.Store(false)
	clock.advance(titleRetryFirst)
	if title, _ := r.Resolve(t.Context(), "https://example.com/", unlimitedFetches); title != "T" {
		t.Errorf("got %q", title)
	}
}
