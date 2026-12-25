package kanban

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestValidateLinkPreviewURLRejects(t *testing.T) {
	t.Parallel()
	lookup := ipLookupFunc(func(ctx context.Context, network, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("8.8.8.8")}, nil
	})

	cases := []string{
		"http://example.com/",
		"https://user:pass@example.com/",
		"https://127.0.0.1/",
		"https://10.0.0.1/",
		"https://[::1]/",
		"https://100.64.0.1/",
		"https://169.254.1.1/",
		"https://224.0.0.1/",
		"https://localhost/",
		"https://Metadata.Google.Internal/",
		"https://example.com/path(1)",
		"https://example.com/\x01",
		strings.Repeat("https://example.com/", 200), // overlong when concatenated oddly — use long path
	}
	long := "https://example.com/" + strings.Repeat("a", linkPreviewMaxURLLen)
	cases = append(cases, long)

	for _, raw := range cases {
		if _, err := validateLinkPreviewURL(lookup, raw); err == nil {
			t.Fatalf("expected reject for %q", raw)
		}
	}
}

func TestValidateLinkPreviewURLAcceptsPublic(t *testing.T) {
	t.Parallel()
	lookup := ipLookupFunc(func(ctx context.Context, network, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	})
	u, err := validateLinkPreviewURL(lookup, "https://example.com/path")
	if err != nil || u.Host != "example.com" {
		t.Fatalf("got %v %v", u, err)
	}
}

func TestValidateLinkPreviewURLRejectsMixedDNS(t *testing.T) {
	t.Parallel()
	lookup := ipLookupFunc(func(ctx context.Context, network, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("8.8.8.8"), net.ParseIP("10.0.0.2")}, nil
	})
	if _, err := validateLinkPreviewURL(lookup, "https://evil.example/"); err == nil {
		t.Fatal("expected reject when any A/AAAA is private")
	}
}

func TestLinkPreviewClientOmitsAuthHeaders(t *testing.T) {
	t.Parallel()
	var sawAuth, sawCookie bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			sawAuth = true
		}
		if r.Header.Get("Cookie") != "" {
			sawCookie = true
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<title>ok</title>`))
	}))
	t.Cleanup(srv.Close)

	// Bypass DNS/public IP for loopback test server by using custom transport only —
	// auth omission is what we assert here.
	c := newLinkPreviewHTTPClientWithTransport(publicLookup, srv.Client().Transport)
	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", "scrum-board-link-preview")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if sawAuth || sawCookie {
		t.Fatalf("auth=%v cookie=%v", sawAuth, sawCookie)
	}
}

func TestLinkPreviewRedirectToPrivateRejected(t *testing.T) {
	t.Parallel()
	lookup := ipLookupFunc(func(ctx context.Context, network, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("8.8.8.8")}, nil
	})

	public := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://127.0.0.1/secret", http.StatusFound)
	}))
	t.Cleanup(public.Close)

	c := newLinkPreviewHTTPClientWithTransport(lookup, public.Client().Transport)
	req, _ := http.NewRequest(http.MethodGet, public.URL, nil)
	_, err := c.Do(req)
	if err == nil {
		t.Fatal("expected redirect to private https IP to be rejected")
	}
}

func TestLinkPreviewRedirectHTTPRejected(t *testing.T) {
	t.Parallel()
	public := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/", http.StatusFound)
	}))
	t.Cleanup(public.Close)
	c := newLinkPreviewHTTPClientWithTransport(publicLookup, public.Client().Transport)
	req, _ := http.NewRequest(http.MethodGet, public.URL, nil)
	if _, err := c.Do(req); err == nil {
		t.Fatal("expected http redirect reject")
	}
}

func TestFEBERejectParity(t *testing.T) {
	t.Parallel()
	lookup := ipLookupFunc(func(ctx context.Context, network, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("1.1.1.1")}, nil
	})
	// Mirror frontend normalizeDescriptionLinkUrl rejection cases.
	for _, raw := range []string{
		"http://example.com",
		"ftp://example.com",
		"https://example.com/a(b)",
		"https://example.com/a\nb",
		"",
	} {
		if _, err := validateLinkPreviewURL(lookup, raw); err == nil {
			t.Fatalf("FE/BE parity: want reject %q", raw)
		}
	}
}

// privateLookup counts its calls and resolves every host to a private address.
func privateLookup(calls *atomic.Int32) ipLookupFunc {
	return func(ctx context.Context, network, host string) ([]net.IP, error) {
		calls.Add(1)
		return []net.IP{net.ParseIP("10.0.0.7")}, nil
	}
}

// Each path that resolves a host must use the lookup it was given, not the process resolver.
func TestLinkPreviewPathsUseInjectedLookup(t *testing.T) {
	t.Parallel()
	t.Run("validate", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		if _, err := validateLinkPreviewURL(privateLookup(&calls), "https://named.example/"); err == nil {
			t.Fatal("want reject for a private answer")
		}
		if calls.Load() != 1 {
			t.Fatalf("lookup calls=%d", calls.Load())
		}
	})
	t.Run("redirect", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://redirected.example/", http.StatusFound)
		}))
		t.Cleanup(first.Close)
		c := newLinkPreviewHTTPClientWithTransport(privateLookup(&calls), first.Client().Transport)
		req, _ := http.NewRequest(http.MethodGet, first.URL, nil)
		if _, err := c.Do(req); err == nil {
			t.Fatal("want reject for a redirect to a host resolving privately")
		}
		if calls.Load() != 1 {
			t.Fatalf("lookup calls=%d", calls.Load())
		}
	})
	t.Run("dial", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		if _, err := dialLinkPreview(privateLookup(&calls))(t.Context(), "tcp", "named.example:443"); err == nil {
			t.Fatal("want reject for a private answer")
		}
		if calls.Load() != 1 {
			t.Fatalf("lookup calls=%d", calls.Load())
		}
	})
}

func TestLinkPreviewResolveUsesInjectedLookup(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	rt := linkPreviewRoundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("a host resolving privately must not be fetched")
		return nil, nil
	})
	r := newLinkPreviewResolverWithClient(&http.Client{Transport: rt}, privateLookup(&calls))
	if _, ok := r.Resolve(t.Context(), "https://named.example/", unlimitedFetches); ok {
		t.Fatal("want no title for a private answer")
	}
	if calls.Load() != 1 {
		t.Fatalf("lookup calls=%d", calls.Load())
	}
}

// The production assembly hands the same lookup to validation and to the client's dial, so a fake
// reaches both: a private answer is refused before any request leaves.
func TestNewLinkPreviewResolverSharesOneLookup(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	r := newLinkPreviewResolver(privateLookup(&calls))
	if _, ok := r.Resolve(t.Context(), "https://named.example/", unlimitedFetches); ok {
		t.Fatal("want no title for a private answer")
	}
	if calls.Load() != 1 {
		t.Fatalf("validation lookup calls=%d", calls.Load())
	}
	if _, err := r.client.Transport.(*http.Transport).DialContext(t.Context(), "tcp", "named.example:443"); err == nil {
		t.Fatal("want the dial to refuse a private answer")
	}
	if calls.Load() != 2 {
		t.Fatalf("dial did not use the same lookup: calls=%d", calls.Load())
	}
}

// A refresh checks the address again, and a refused address counts like a fetch.
func TestLinkPreviewRefreshChecksTheAddress(t *testing.T) {
	var lookups, requests atomic.Int32
	lookup := func(context.Context, string, string) ([]net.IP, error) {
		if lookups.Add(1) == 1 {
			return []net.IP{net.ParseIP("93.184.216.34")}, nil
		}
		return []net.IP{net.ParseIP("10.0.0.1")}, nil
	}
	r := newLinkPreviewResolverWithClient(&http.Client{Transport: linkPreviewRoundTripFunc(func(*http.Request) (*http.Response, error) {
		requests.Add(1)
		return htmlResponse(`<title>T</title>`, ""), nil
	})}, lookup)
	clock, l := newFakeClock(), newTitleFetchLimit("link")
	r.now = clock.now
	idle := func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.inflight) == 0 }
	allow := l.allowFor(withUser(t.Context(), member(1)), clock.now)
	r.Resolve(t.Context(), "https://example.com/", allow)
	clock.advance(titleFreshFor)
	r.Resolve(t.Context(), "https://example.com/", allow)
	eventually(t, "the refresh", idle)
	if lookups.Load() != 2 || requests.Load() != 1 || len(l.person.hits[1]) != 2 {
		t.Errorf("%d lookups, %d requests, counted %d", lookups.Load(), requests.Load(), len(l.person.hits[1]))
	}
	r.mu.Lock()
	r.cache["https://localhost/"] = titleCacheEntry{label: "L", ok: true, okAt: clock.now(), expiry: clock.now()}
	r.mu.Unlock()
	r.Resolve(t.Context(), "https://localhost/", allow)
	eventually(t, "the refresh of localhost", idle)
	if requests.Load() != 1 {
		t.Error("localhost was requested")
	}
	before := lookups.Load()
	if _, ok := r.Resolve(t.Context(), "https://other.example/", refuse); ok || lookups.Load() != before {
		t.Error("a refused caller caused a DNS request")
	}
}
